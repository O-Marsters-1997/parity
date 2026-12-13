package baseline_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/parity/internal/baseline"
)

func judgePair(before, after []baseline.Line, clean bool) baseline.Delta {
	old := baseline.Baseline{Pairs: map[string]baseline.PairBaseline{"p": {Lines: before, Causes: len(before)}}}
	now := baseline.Baseline{Pairs: map[string]baseline.PairBaseline{"p": {Lines: after, Causes: len(after)}}}
	return baseline.Judge(old, now, map[string]baseline.PairStatus{"p": {Clean: clean}}).Deltas["p"]
}

func TestJudge(t *testing.T) {
	missing := baseline.Line{Class: baseline.ClassMissing, Element: "row", Context: "default@800"}
	mismatch := baseline.Line{Class: baseline.ClassMismatch, Element: "row", Property: "top", Context: "default@800"}
	other := baseline.Line{Class: baseline.ClassMismatch, Element: "btn", Property: "width", Context: "default@800"}
	extra := baseline.Line{Class: baseline.ClassMismatch, Element: "btn", Property: "height", Context: "default@800"}
	fold := func(instance string) baseline.Line {
		return baseline.Line{Class: baseline.ClassMissing, Element: "fold", Context: "default@800", Instance: instance}
	}
	notice := baseline.Line{Class: baseline.ClassNotice, Element: "tag gap rg"}

	tests := []struct {
		name          string
		before, after []baseline.Line
		clean         bool
		want          baseline.Verdict
		converted     int
	}{
		{"clean", []baseline.Line{other}, nil, true, baseline.VerdictPass, 0},
		{"fewer lines", []baseline.Line{other, extra}, []baseline.Line{other}, false, baseline.VerdictProgress, 0},
		{"same lines", []baseline.Line{other}, []baseline.Line{other}, false, baseline.VerdictStalled, 0},
		{"new line", []baseline.Line{other}, []baseline.Line{other, extra}, false, baseline.VerdictRegressed, 0},
		{"missing becomes mismatch", []baseline.Line{missing, other}, []baseline.Line{mismatch, other}, false, baseline.VerdictStalled, 1},
		{"every converted line counts", []baseline.Line{missing, missing, missing}, []baseline.Line{mismatch, mismatch, mismatch}, false, baseline.VerdictStalled, 3},
		{"conversion alongside a fix", []baseline.Line{missing, extra}, []baseline.Line{mismatch}, false, baseline.VerdictProgress, 1},
		{"instance renamed by a new mapping", []baseline.Line{fold("rail"), other}, []baseline.Line{fold("rg"), other}, false, baseline.VerdictStalled, 0},
		{"notice appears", []baseline.Line{other}, []baseline.Line{other, notice}, false, baseline.VerdictStalled, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := judgePair(tt.before, tt.after, tt.clean)
			if d.Verdict != tt.want || d.Converted != tt.converted {
				t.Errorf("Judge = %s (%s), want %s with %d converted", d.Verdict, d, tt.want, tt.converted)
			}
			if len(d.AddedLines) != d.Added || len(d.ResolvedLines) != d.Resolved {
				t.Errorf("Judge lists %d added and %d resolved lines, counts say %d and %d", len(d.AddedLines), len(d.ResolvedLines), d.Added, d.Resolved)
			}
		})
	}
}

func TestJudge_newlyMeasured(t *testing.T) {
	line := func(element string) baseline.Line {
		return baseline.Line{Class: baseline.ClassMismatch, Element: element, Property: "margin-top", Context: "default@800"}
	}
	other := baseline.Line{Class: baseline.ClassMismatch, Element: "btn", Property: "width", Context: "default@800"}
	site := func(element string) baseline.Site { return baseline.Site{Element: element, Context: "default@800"} }
	judge := func(before baseline.PairBaseline, after []baseline.Line) baseline.Delta {
		old := baseline.Baseline{Pairs: map[string]baseline.PairBaseline{"p": before}}
		now := baseline.Baseline{Pairs: map[string]baseline.PairBaseline{"p": {Lines: after, Causes: len(after)}}}
		return baseline.Judge(old, now, map[string]baseline.PairStatus{"p": {}}).Deltas["p"]
	}
	measured := baseline.PairBaseline{Lines: []baseline.Line{other}, Causes: 1, Measured: []baseline.Site{site("btn")}}

	d := judge(measured, []baseline.Line{other, line("rg"), line("rg")})
	if d.Verdict != baseline.VerdictStalled || d.NewlyMeasured != 2 || d.Added != 0 || len(d.NewlyMeasuredLines) != 2 {
		t.Errorf("unmeasured site = %s (%s), want stalled with 2 newly measured and none added", d.Verdict, d)
	}

	d = judge(measured, []baseline.Line{line("rg"), line("rg")})
	if d.Verdict != baseline.VerdictProgress || d.NewlyMeasured != 2 {
		t.Errorf("unmeasured site beside a fix = %s (%s), want progress", d.Verdict, d)
	}

	measured.Measured = append(measured.Measured, site("rg"))
	if d := judge(measured, []baseline.Line{other, line("rg")}); d.Verdict != baseline.VerdictRegressed || d.NewlyMeasured != 0 {
		t.Errorf("site that measured clean = %s (%s), want regressed", d.Verdict, d)
	}

	measured.Measured = nil
	if d := judge(measured, []baseline.Line{other, line("rg")}); d.Verdict != baseline.VerdictRegressed || d.NewlyMeasured != 0 {
		t.Errorf("baseline without measured = %s (%s), want regressed", d.Verdict, d)
	}
}

func TestJudge_value(t *testing.T) {
	pad := func(value string) baseline.Line {
		return baseline.Line{Class: baseline.ClassMismatch, Element: "btn", Property: "padding-top", Context: "default@800", Value: value}
	}
	box := func(value string) baseline.Line {
		return baseline.Line{Class: baseline.ClassMismatch, Element: "btn", Property: "width", Context: "default@800", Value: value}
	}
	tests := []struct {
		name          string
		before, after []baseline.Line
		want          baseline.Verdict
	}{
		{"style value changes", []baseline.Line{pad("12px")}, []baseline.Line{pad("16px")}, baseline.VerdictRegressed},
		{"style value holds", []baseline.Line{pad("12px")}, []baseline.Line{pad("12px")}, baseline.VerdictStalled},
		{"old line matches any value", []baseline.Line{pad("")}, []baseline.Line{pad("16px")}, baseline.VerdictStalled},
		{"old line does not hide a second line", []baseline.Line{pad("")}, []baseline.Line{pad("16px"), pad("20px")}, baseline.VerdictRegressed},
		{"style value changes beside a missing line", []baseline.Line{{Class: baseline.ClassMissing, Element: "btn", Context: "default@800"}, pad("12px")}, []baseline.Line{pad("16px")}, baseline.VerdictRegressed},
		{"box value is not recorded", []baseline.Line{box("")}, []baseline.Line{box("")}, baseline.VerdictStalled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if d := judgePair(tt.before, tt.after, false); d.Verdict != tt.want {
				t.Errorf("Judge = %s (%s), want %s", d.Verdict, d, tt.want)
			}
		})
	}
}

func TestJudge_missingUnits(t *testing.T) {
	glyph := baseline.Line{Class: baseline.ClassMissing, Element: "glyph", Context: "default@800", Instance: "tbl", MissingUnits: 8}
	wide := func(property string) baseline.Line {
		return baseline.Line{Class: baseline.ClassMismatch, Element: "glyph", Property: property, Context: "default@800"}
	}

	t.Run("a missing line stands for its units", func(t *testing.T) {
		var after []baseline.Line
		for range 8 {
			after = append(after, wide("width"))
		}
		d := judgePair([]baseline.Line{glyph}, after, false)
		if d.Converted != 8 || d.Verdict != baseline.VerdictStalled {
			t.Errorf("Judge = %s (%s), want 8 converted and stalled", d.Verdict, d)
		}
	})
	t.Run("a zero count reads as one unit", func(t *testing.T) {
		bare := baseline.Line{Class: baseline.ClassMissing, Element: "glyph", Context: "default@800"}
		d := judgePair([]baseline.Line{bare}, []baseline.Line{wide("width")}, false)
		if d.Converted != 1 {
			t.Errorf("Judge converted = %d, want 1", d.Converted)
		}
	})
	t.Run("a converted missing line is neither added nor resolved", func(t *testing.T) {
		bare := baseline.Line{Class: baseline.ClassMissing, Element: "glyph", Context: "default@800"}
		d := judgePair([]baseline.Line{bare}, []baseline.Line{wide("width"), wide("height")}, false)
		if diff := cmp.Diff([]baseline.Line{wide("height")}, d.AddedLines); diff != "" {
			t.Errorf("AddedLines (-want +got):\n%s", diff)
		}
		if len(d.ResolvedLines) != 0 || d.Resolved != 0 {
			t.Errorf("ResolvedLines = %v, want none", d.ResolvedLines)
		}
	})
	t.Run("a resolved missing line lists its units", func(t *testing.T) {
		d := judgePair([]baseline.Line{glyph}, nil, true)
		if len(d.ResolvedLines) != 8 || d.Resolved != 8 {
			t.Errorf("ResolvedLines = %d, Resolved = %d, want 8", len(d.ResolvedLines), d.Resolved)
		}
	})
	t.Run("fewer missing units is not a new line", func(t *testing.T) {
		fewer := glyph
		fewer.MissingUnits = 5
		d := judgePair([]baseline.Line{glyph}, []baseline.Line{fewer}, false)
		if d.Verdict != baseline.VerdictProgress || len(d.AddedLines) != 0 || d.Resolved != 3 {
			t.Errorf("Judge = %s, AddedLines = %v, Resolved = %d, want progress, none added, 3 resolved", d.Verdict, d.AddedLines, d.Resolved)
		}
	})
	t.Run("more missing units is a regression", func(t *testing.T) {
		more := glyph
		more.MissingUnits = 9
		if d := judgePair([]baseline.Line{glyph}, []baseline.Line{more}, false); d.Verdict != baseline.VerdictRegressed {
			t.Errorf("Judge = %s, want regressed", d.Verdict)
		}
	})
	t.Run("an every-state line stands in for the element's per-state missing lines", func(t *testing.T) {
		every := baseline.Line{Class: baseline.ClassMissing, Element: "glyph", Context: baseline.EveryState}
		if d := judgePair([]baseline.Line{glyph}, []baseline.Line{every}, false); d.Verdict == baseline.VerdictRegressed || len(d.AddedLines) != 0 {
			t.Errorf("Judge = %s, AddedLines = %v, want no regression and nothing added", d.Verdict, d.AddedLines)
		}
		if d := judgePair(nil, []baseline.Line{every}, false); d.Verdict != baseline.VerdictRegressed {
			t.Errorf("Judge with no earlier missing line = %s, want regressed", d.Verdict)
		}
	})
	t.Run("newly measured mismatches are progress", func(t *testing.T) {
		bare := baseline.Line{Class: baseline.ClassMissing, Element: "glyph", Context: "default@800"}
		d := judgePair([]baseline.Line{bare}, []baseline.Line{wide("width"), wide("height")}, false)
		if d.Verdict != baseline.VerdictProgress {
			t.Errorf("Judge verdict = %s, want progress", d.Verdict)
		}
	})
}

func TestJudge_repeatedLines(t *testing.T) {
	match := baseline.Line{Class: baseline.ClassMismatch, Element: "btn", Property: "width", Context: "default@800"}
	added := baseline.Line{Class: baseline.ClassMismatch, Element: "row", Property: "top", Context: "default@800"}

	if d := judgePair([]baseline.Line{match, match, match}, []baseline.Line{match, added}, false); d.Verdict != baseline.VerdictRegressed {
		t.Errorf("a new line beside fewer repeats = %s, want regressed", d.Verdict)
	}
	if d := judgePair([]baseline.Line{match}, []baseline.Line{match, match}, false); d.Verdict != baseline.VerdictRegressed {
		t.Errorf("a repeated line = %s, want regressed", d.Verdict)
	}
}

func TestJudge_run(t *testing.T) {
	old := baseline.Baseline{Version: "v1", PrototypeCommit: "aaa", Pairs: map[string]baseline.PairBaseline{"home": {}}}
	now := baseline.Baseline{Version: "v2", PrototypeCommit: "bbb", Pairs: map[string]baseline.PairBaseline{"home": {}}}

	t.Run("drift is data", func(t *testing.T) {
		j := baseline.Judge(old, now, map[string]baseline.PairStatus{"home": {Clean: true}})
		if j.VersionDrift == nil || j.PrototypeDrift == nil || j.Regressed {
			t.Errorf("Judge = %+v, want both drifts and no regression", j)
		}
	})
	t.Run("env drifts only when both are stamped and differ", func(t *testing.T) {
		for _, tt := range []struct {
			old, now string
			want     bool
		}{{"docker:1", "native:2", true}, {"docker:1", "docker:1", false}, {"", "native:2", false}, {"docker:1", "", false}} {
			j := baseline.Judge(baseline.Baseline{Env: tt.old}, baseline.Baseline{Env: tt.now}, nil)
			if got := j.EnvDrift != nil; got != tt.want {
				t.Errorf("EnvDrift for %q -> %q = %v, want %v", tt.old, tt.now, got, tt.want)
			}
		}
	})
	t.Run("a pair with no baseline regresses only if it failed", func(t *testing.T) {
		clean := baseline.Judge(old, now, map[string]baseline.PairStatus{"new": {Clean: true}})
		failed := baseline.Judge(old, now, map[string]baseline.PairStatus{"new": {}})
		if !clean.NoBaseline["new"] || clean.Regressed || !failed.Regressed {
			t.Errorf("clean = %+v, failed = %+v", clean, failed)
		}
	})
	t.Run("a data-mismatch regresses", func(t *testing.T) {
		j := baseline.Judge(old, now, map[string]baseline.PairStatus{"home": {Clean: true, DataMismatch: true}})
		if !j.Regressed {
			t.Error("Judge did not regress a data-mismatch")
		}
	})
}

func TestNewPair(t *testing.T) {
	u := baseline.Line{Class: baseline.ClassUnmapped, Element: "app x"}
	m := baseline.Line{Class: baseline.ClassMismatch, Element: "row"}
	got := baseline.NewPair([]baseline.Line{u, m, u}, 2)
	want := baseline.PairBaseline{Lines: []baseline.Line{m, u}, Causes: 2}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("NewPair (-want +got):\n%s", diff)
	}
}

func TestBaseline_roundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "b.json")
	want := baseline.Baseline{Version: "v1", Pairs: map[string]baseline.PairBaseline{"home": {Lines: []baseline.Line{{Class: baseline.ClassMissing, Element: "row", MissingUnits: 3}}, Causes: 1}}}
	if err := baseline.Write(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := baseline.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Read (-want +got):\n%s", diff)
	}
}

func TestLine_jsonKeys(t *testing.T) {
	var l baseline.Line
	if err := json.Unmarshal([]byte(`{"class":"missing","element":"row","instance":"t","prototype":4}`), &l); err != nil {
		t.Fatal(err)
	}
	if l.MissingUnits != 4 || l.Instance != "t" {
		t.Errorf("Unmarshal = %+v, want prototype key read into MissingUnits", l)
	}
}
