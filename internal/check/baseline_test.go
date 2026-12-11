package check_test

import (
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/parity/internal/check"
)

func TestCompare(t *testing.T) {
	missing := check.Line{Class: "missing", Element: "row", Context: "default@800"}
	mismatch := check.Line{Class: "mismatch", Element: "row", Property: "top", Context: "default@800"}
	other := check.Line{Class: "mismatch", Element: "btn", Property: "width", Context: "default@800"}
	extra := check.Line{Class: "mismatch", Element: "btn", Property: "height", Context: "default@800"}

	tests := []struct {
		name          string
		before, after []check.Line
		clean         bool
		want          check.Verdict
		converted     int
	}{
		{"clean", []check.Line{other}, nil, true, check.VerdictPass, 0},
		{"fewer lines", []check.Line{other, extra}, []check.Line{other}, false, check.VerdictProgress, 0},
		{"same lines", []check.Line{other}, []check.Line{other}, false, check.VerdictStalled, 0},
		{"new line", []check.Line{other}, []check.Line{other, extra}, false, check.VerdictRegressed, 0},
		{"missing becomes mismatch", []check.Line{missing, other}, []check.Line{mismatch, other}, false, check.VerdictStalled, 1},
		{"every converted line counts", []check.Line{missing, missing, missing}, []check.Line{mismatch, mismatch, mismatch}, false, check.VerdictStalled, 3},
		{"conversion alongside a fix", []check.Line{missing, extra}, []check.Line{mismatch}, false, check.VerdictProgress, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := check.Compare(check.PairBaseline{Lines: tt.before, Causes: len(tt.before)}, check.PairBaseline{Lines: tt.after, Causes: len(tt.after)}, tt.clean)
			if d.Verdict != tt.want || d.Converted != tt.converted {
				t.Errorf("Compare = %s, converted %d, want %s, %d (%s)", d.Verdict, d.Converted, tt.want, tt.converted, d)
			}
		})
	}
}

func TestCompare_perInstanceMiss(t *testing.T) {
	before := check.PairBaseline{Lines: []check.Line{{Class: "missing", Element: "glyph", Context: "default@800", Instance: "tbl", Prototype: 8}}, Causes: 1}
	var after []check.Line
	for range 8 {
		after = append(after, check.Line{Class: "mismatch", Element: "glyph", Property: "width", Context: "default@800"})
	}
	d := check.Compare(before, check.PairBaseline{Lines: after, Causes: 1}, false)
	if d.Converted != 8 || d.Added != 0 {
		t.Errorf("Compare = %s, want converted 8, added 0", d)
	}
}

func TestCompare_newlyMeasuredIsProgress(t *testing.T) {
	before := check.PairBaseline{Lines: []check.Line{{Class: "missing", Element: "glyph", Context: "default@800"}}, Causes: 1}
	var after []check.Line
	for _, p := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		after = append(after, check.Line{Class: "mismatch", Element: "glyph", Property: p, Context: "default@800"})
	}
	d := check.Compare(before, check.PairBaseline{Lines: after, Causes: 1}, false)
	if d.Verdict != check.VerdictProgress {
		t.Errorf("Compare = %s, want progress (%s)", d.Verdict, d)
	}
}

func TestCompare_newPropertyOnCleanElementRegresses(t *testing.T) {
	match := check.Line{Class: "mismatch", Element: "btn", Property: "width", Context: "default@800"}
	added := check.Line{Class: "mismatch", Element: "row", Property: "top", Context: "default@800"}
	before := check.PairBaseline{Lines: []check.Line{match, match, match}, Causes: 3}
	d := check.Compare(before, check.PairBaseline{Lines: []check.Line{match, added}, Causes: 2}, false)
	if d.Verdict != check.VerdictRegressed {
		t.Errorf("Compare = %s, want regressed (%s)", d.Verdict, d)
	}
}

func TestCompare_growthOnMismatchedPropertyRegresses(t *testing.T) {
	m := check.Line{Class: "mismatch", Element: "btn", Property: "width", Context: "default@800"}
	d := check.Compare(check.PairBaseline{Lines: []check.Line{m}, Causes: 1}, check.PairBaseline{Lines: []check.Line{m, m}, Causes: 1}, false)
	if d.Verdict != check.VerdictRegressed {
		t.Errorf("Compare = %s, want regressed (%s)", d.Verdict, d)
	}
}

func TestCompare_partialConversion(t *testing.T) {
	before := check.PairBaseline{Lines: []check.Line{{Class: "missing", Element: "glyph", Context: "default@800", Instance: "tbl", Prototype: 8}}, Causes: 1}
	after := check.PairBaseline{Lines: []check.Line{
		{Class: "mismatch", Element: "glyph", Property: "width", Context: "default@800"},
		{Class: "mismatch", Element: "glyph", Property: "width", Context: "default@800"},
	}, Causes: 1}
	d := check.Compare(before, after, false)
	if d.Converted != 2 || d.Added != 0 || d.Resolved != 6 {
		t.Errorf("Compare = %s, want converted 2, added 0, resolved 6", d)
	}
}

func TestBaseline_roundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "b.json")
	want := check.Baseline{Version: "v1", Pairs: map[string]check.PairBaseline{"home": {Lines: []check.Line{{Class: "missing", Element: "row"}}, Causes: 1}}}
	if err := check.WriteBaseline(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := check.ReadBaseline(path)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ReadBaseline (-want +got):\n%s", diff)
	}
}
