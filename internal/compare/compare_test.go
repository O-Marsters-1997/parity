package compare_test

import (
	"fmt"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/parity/internal/compare"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

type props = map[compare.Property]string

func snap(p props) compare.Snapshot {
	return compare.Snapshot{Nodes: map[string]compare.Node{"x": {Found: true, Props: p}}}
}

func TestCompare(t *testing.T) {
	mm := func(p compare.Property, a, b string) []compare.Mismatch {
		return []compare.Mismatch{{Element: "x", State: "s", Width: 1440, Property: p, App: a, Prototype: b}}
	}
	known := func(state, a, b string) []manifest.KnownDiff {
		return []manifest.KnownDiff{{Element: "x", Property: "display", State: state, App: a, Prototype: b}}
	}
	tests := []struct {
		name      string
		app, prot props
		known     []manifest.KnownDiff
		want      []compare.Mismatch
		wantStale int
	}{
		{"length within tolerance", props{compare.PropPaddingTop: "10px"}, props{compare.PropPaddingTop: "10.5px"}, nil, nil, 0},
		{"length past tolerance", props{compare.PropPaddingTop: "10px"}, props{compare.PropPaddingTop: "10.6px"}, nil, mm(compare.PropPaddingTop, "10px", "10.6px"), 0},
		{"colour within dE", props{compare.PropColor: "oklch(0.5 0.1 120)"}, props{compare.PropColor: "oklch(0.505 0.1 120)"}, nil, nil, 0},
		{"colour past dE", props{compare.PropColor: "oklch(0.5 0.1 120)"}, props{compare.PropColor: "oklch(0.52 0.1 120)"}, nil, mm(compare.PropColor, "oklch(0.5 0.1 120)", "oklch(0.52 0.1 120)"), 0},
		{"inline skips box", props{compare.PropDisplay: "inline", compare.PropWidth: "10px"}, props{compare.PropDisplay: "inline", compare.PropWidth: "90px"}, nil, nil, 0},
		{"one side inline skips box but not colour", props{compare.PropDisplay: "inline", compare.PropWidth: "10px", compare.PropColor: "red"}, props{compare.PropDisplay: "block", compare.PropWidth: "90px", compare.PropColor: "blue"}, nil,
			[]compare.Mismatch{
				{Element: "x", State: "s", Width: 1440, Property: compare.PropColor, App: "red", Prototype: "blue"},
				{Element: "x", State: "s", Width: 1440, Property: compare.PropDisplay, App: "inline", Prototype: "block"},
			}, 0},
		{"colour at dE 1 fails", props{compare.PropColor: "oklch(0.5 0.1 120)"}, props{compare.PropColor: "oklch(0.51 0.1 120)"}, nil, mm(compare.PropColor, "oklch(0.5 0.1 120)", "oklch(0.51 0.1 120)"), 0},
		{"known wrong element is stale", props{compare.PropDisplay: "flex"}, props{compare.PropDisplay: "grid"},
			[]manifest.KnownDiff{{Element: "y", Property: "display", App: "flex", Prototype: "grid"}}, mm(compare.PropDisplay, "flex", "grid"), 1},
		{"non-length compares exactly", props{compare.PropDisplay: "flex"}, props{compare.PropDisplay: "grid"}, nil, mm(compare.PropDisplay, "flex", "grid"), 0},
		{"known silences", props{compare.PropDisplay: "flex"}, props{compare.PropDisplay: "grid"}, known("", "flex", "grid"), nil, 0},
		{"known other state does not silence", props{compare.PropDisplay: "flex"}, props{compare.PropDisplay: "grid"}, known("other", "flex", "grid"), mm(compare.PropDisplay, "flex", "grid"), 1},
		{"known value changed", props{compare.PropDisplay: "flex"}, props{compare.PropDisplay: "block"}, known("", "flex", "grid"), mm(compare.PropDisplay, "flex", "block"), 1},
		{"stale known", props{compare.PropDisplay: "flex"}, props{compare.PropDisplay: "flex"}, known("", "flex", "grid"), nil, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := compare.Compare("s", 1440, snap(tt.app), snap(tt.prot), tt.known)
			if diff := cmp.Diff(tt.want, got.Mismatches); diff != "" {
				t.Errorf("mismatches (-want +got):\n%s", diff)
			}
			if len(got.Stale) != tt.wantStale {
				t.Errorf("stale = %d, want %d", len(got.Stale), tt.wantStale)
			}
		})
	}
}

func TestCompare_consequenceOfAncestor(t *testing.T) {
	node := func(top, relTop float64) compare.Node {
		return compare.Node{Found: true, Context: "head", Rel: &compare.Offset{Top: relTop}, Props: props{compare.PropTop: fmt.Sprintf("%gpx", top)}}
	}
	left := func(l, relLeft float64) compare.Node {
		return compare.Node{Found: true, Context: "head", Rel: &compare.Offset{Left: relLeft}, Props: props{compare.PropLeft: fmt.Sprintf("%gpx", l)}}
	}
	bare := func(top string) compare.Node {
		return compare.Node{Found: true, Props: props{compare.PropTop: top}}
	}
	tests := []struct {
		name       string
		app, proto compare.Node
		want       string
	}{
		{"offset inside ancestor matches", node(116, 10), node(100, 10), "head"},
		{"offset inside ancestor is wrong", node(116, 26), node(100, 10), ""},
		{"no mapped ancestor", bare("116px"), bare("100px"), ""},
		{"left offset inside ancestor matches", left(116, 10), left(100, 10), "head"},
		{"left offset inside ancestor is wrong", left(116, 26), left(100, 10), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := compare.Snapshot{Nodes: map[string]compare.Node{"x": tt.app}}
			proto := compare.Snapshot{Nodes: map[string]compare.Node{"x": tt.proto}}
			got := compare.Compare("s", 1440, app, proto, nil)
			if len(got.Mismatches) != 1 || got.Mismatches[0].Within != tt.want {
				t.Errorf("Compare mismatches = %+v, want one within %q", got.Mismatches, tt.want)
			}
		})
	}
}

func TestCompare_missingAndWarnings(t *testing.T) {
	app := compare.Snapshot{Nodes: map[string]compare.Node{"a": {Found: true}, "b": {}}, Unmapped: []compare.Candidate{{Selector: "u", Text: "t"}}, Unserved: []string{"/api/x"}}
	prot := compare.Snapshot{Nodes: map[string]compare.Node{"a": {}, "c": {Found: true}}, Unmapped: []compare.Candidate{{Selector: "cls"}}}
	got := compare.Compare("s", 390, app, prot, nil)
	want := compare.Result{Missing: []compare.Miss{{Element: "a"}, {Element: "c"}}, Absent: []string{"b"}, UnmappedApp: []string{"u"}, UnmappedPrototype: []string{"cls"}, Unserved: []string{"/api/x"}, TextShare: 1}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("(-want +got):\n%s", diff)
	}
}

func TestCompare_contextMiss(t *testing.T) {
	nodes := map[string]compare.Node{"glyph": {Found: true}}
	app := compare.Snapshot{Nodes: nodes, Instances: map[string][]compare.Node{"glyph": {{Found: true, Context: "a"}}}}
	prot := compare.Snapshot{Nodes: nodes, Instances: map[string][]compare.Node{"glyph": {{Found: true, Context: "a"}, {Found: true, Context: "tbl"}}}}
	got := compare.Compare("s", 390, app, prot, nil).Missing
	want := []compare.Miss{{Element: "glyph", Context: "tbl", Prototype: 1}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Missing (-want +got):\n%s", diff)
	}
	if s := got[0].String(); s != `glyph in "tbl" (app 0, prototype 1)` {
		t.Errorf("String() = %q", s)
	}
}

func TestCompare_textShare(t *testing.T) {
	tests := []struct {
		name, app, prot string
		want            float64
	}{
		{"both empty", "", "", 1},
		{"same words, case and punctuation aside", "Tickets: 3 open", "tickets 3 OPEN.", 1},
		{"half shared", "home tickets alpha beta", "home tickets gamma delta", 2.0 / 6},
		{"empty app", "", "home tickets", 0},
		{"repeats count once", "a a a b", "a b", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := compare.Compare("s", 1440, compare.Snapshot{Text: tt.app}, compare.Snapshot{Text: tt.prot}, nil).TextShare
			if got != tt.want {
				t.Errorf("TextShare(%q, %q) = %v, want %v", tt.app, tt.prot, got, tt.want)
			}
		})
	}
}

func TestCompare_differentTagsSkipBoxAndDisplay(t *testing.T) {
	node := func(tag string, p props) compare.Snapshot {
		return compare.Snapshot{Nodes: map[string]compare.Node{"x": {Found: true, Tag: tag, Props: p}}}
	}
	app := node("div", props{compare.PropWidth: "10px", compare.PropDisplay: "flex", compare.PropColor: "red"})
	prot := node("table", props{compare.PropWidth: "90px", compare.PropDisplay: "table", compare.PropColor: "blue"})
	got := compare.Compare("s", 1440, app, prot, nil)
	want := []compare.Mismatch{{Element: "x", State: "s", Width: 1440, Property: compare.PropColor, App: "red", Prototype: "blue"}}
	if diff := cmp.Diff(want, got.Mismatches); diff != "" {
		t.Errorf("mismatches (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"x"}, got.TagGaps); diff != "" {
		t.Errorf("TagGaps (-want +got):\n%s", diff)
	}
}

func TestCompare_pairsByPosition(t *testing.T) {
	node := func(top float64, rel bool) compare.Node {
		n := compare.Node{Found: true, Props: props{compare.PropTop: fmt.Sprintf("%gpx", top), compare.PropWidth: fmt.Sprintf("%gpx", top)}}
		if rel {
			n.Rel = &compare.Offset{Top: top}
		}
		return n
	}
	snapOf := func(rel bool, tops ...float64) compare.Snapshot {
		var ns []compare.Node
		for _, top := range tops {
			ns = append(ns, node(top, rel))
		}
		return compare.Snapshot{Nodes: map[string]compare.Node{"x": ns[0]}, Instances: map[string][]compare.Node{"x": ns}}
	}
	tests := []struct {
		name        string
		app, proto  compare.Snapshot
		wantMissing []compare.Miss
	}{
		{"extra app instance leaves the first unpaired", snapOf(true, 0, 40, 80), snapOf(true, 40, 80), []compare.Miss{{Element: "x", App: 1}}},
		{"reordered with offsets", snapOf(true, 80, 0, 40), snapOf(true, 0, 40, 80), nil},
		{"reordered without offsets", snapOf(false, 80, 0, 40), snapOf(false, 0, 40, 80), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := compare.Compare("s", 1440, tt.app, tt.proto, nil)
			if len(got.Mismatches) != 0 {
				t.Errorf("Mismatches = %+v, want none", got.Mismatches)
			}
			if diff := cmp.Diff(tt.wantMissing, got.Missing); diff != "" {
				t.Errorf("Missing (-want +got):\n%s", diff)
			}
		})
	}
}

func TestCompare_pairsByTextBeforePosition(t *testing.T) {
	row := func(text string, top float64, rel bool) compare.Node {
		width := map[string]string{"a": "10px", "b": "20px"}[text]
		n := compare.Node{Found: true, Text: text, Props: props{compare.PropTop: fmt.Sprintf("%gpx", top), compare.PropWidth: width}}
		if rel {
			n.Rel = &compare.Offset{Top: top}
		}
		return n
	}
	snapOf := func(ns ...compare.Node) compare.Snapshot {
		return compare.Snapshot{Nodes: map[string]compare.Node{"x": ns[0]}, Instances: map[string][]compare.Node{"x": ns}}
	}
	for _, rel := range []bool{true, false} {
		t.Run(fmt.Sprintf("same texts in another order, rel=%v", rel), func(t *testing.T) {
			app := snapOf(row("a", 0, rel), row("b", 40, rel))
			proto := snapOf(row("b", 0, rel), row("a", 40, rel))
			got := compare.Compare("s", 1440, app, proto, nil)
			for _, m := range got.Mismatches {
				if m.Property == compare.PropWidth {
					t.Errorf("width mismatch %+v, want rows paired by text", m)
				}
			}
			if len(got.Missing) != 0 {
				t.Errorf("Missing = %+v, want none", got.Missing)
			}
		})
	}
	t.Run("repeated text keeps positional pairing", func(t *testing.T) {
		app := snapOf(row("a", 0, true), row("b", 40, true), row("a", 80, true))
		proto := snapOf(row("b", 40, true), row("a", 80, true))
		got := compare.Compare("s", 1440, app, proto, nil)
		if want := []compare.Miss{{Element: "x", App: 1}}; cmp.Diff(want, got.Missing) != "" || len(got.Mismatches) != 0 {
			t.Errorf("Missing = %+v, Mismatches = %+v, want one app extra and no mismatches", got.Missing, got.Mismatches)
		}
	})
	t.Run("text on one side only pairs by position", func(t *testing.T) {
		got := compare.Compare("s", 1440, snapOf(row("a", 0, false), row("", 40, false)), snapOf(row("z", 0, false), row("", 40, false)), nil)
		if len(got.Mismatches) != 1 || got.Mismatches[0].Property != compare.PropWidth {
			t.Errorf("Mismatches = %+v, want only the width of the positional pair", got.Mismatches)
		}
	})
}

func TestCompare_contextDiffers(t *testing.T) {
	node := func(ctx, width string) compare.Node {
		return compare.Node{Found: true, Context: ctx, Props: props{compare.PropWidth: width}}
	}
	snapOf := func(ns ...compare.Node) compare.Snapshot {
		return compare.Snapshot{Nodes: map[string]compare.Node{"x": ns[0]}, Instances: map[string][]compare.Node{"x": ns}}
	}
	app := snapOf(node("rail", "10px"), node("rail", "20px"))
	prot := snapOf(node("fold", "10px"), node("fold", "50px"))
	got := compare.Compare("s", 1440, app, prot, nil)
	if diff := cmp.Diff([]string{`x app "rail", prototype "fold" (1)`}, got.ContextDiffs); diff != "" {
		t.Errorf("ContextDiffs (-want +got):\n%s", diff)
	}
	want := []compare.Miss{{Element: "x", Context: "fold", Prototype: 1}, {Element: "x", Context: "rail", App: 1}}
	if diff := cmp.Diff(want, got.Missing); diff != "" || len(got.Mismatches) != 0 {
		t.Errorf("Missing (-want +got):\n%s\nMismatches = %v, want none", diff, got.Mismatches)
	}
}

func TestCompare_crossContextPairsOnlyWhenBoxesAgree(t *testing.T) {
	node := func(ctx string, top, left float64) compare.Node {
		return compare.Node{Found: true, Context: ctx, Props: props{
			compare.PropTop: fmt.Sprintf("%gpx", top), compare.PropLeft: fmt.Sprintf("%gpx", left),
			compare.PropColor: "red",
		}}
	}
	snapOf := func(ns ...compare.Node) compare.Snapshot {
		return compare.Snapshot{Nodes: map[string]compare.Node{"ic": ns[0]}, Instances: map[string][]compare.Node{"ic": ns}}
	}
	t.Run("renamed wrapper pairs, other contexts stay missing", func(t *testing.T) {
		var app, proto []compare.Node
		for _, top := range []float64{272, 406, 584, 718} {
			app = append(app, node("fold", top, 235))
			proto = append(proto, node("rail", top, 235))
		}
		proto = append(proto, node("panel", 100, 1197), node("panel", 200, 1199), node("panel", 300, 1401))
		got := compare.Compare("s", 1440, snapOf(app...), snapOf(proto...), nil)
		if len(got.Mismatches) != 0 {
			t.Errorf("Mismatches = %+v, want none", got.Mismatches)
		}
		if diff := cmp.Diff([]string{`ic app "fold", prototype "rail" (4)`}, got.ContextDiffs); diff != "" {
			t.Errorf("ContextDiffs (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]compare.Miss{{Element: "ic", Context: "panel", Prototype: 3}}, got.Missing); diff != "" {
			t.Errorf("Missing (-want +got):\n%s", diff)
		}
	})
	t.Run("different boxes are never compared", func(t *testing.T) {
		got := compare.Compare("s", 1440, snapOf(node("a", 10, 10)), snapOf(node("b", 500, 500)), nil)
		want := []compare.Miss{{Element: "ic", Context: "a", App: 1}, {Element: "ic", Context: "b", Prototype: 1}}
		if diff := cmp.Diff(want, got.Missing); diff != "" {
			t.Errorf("Missing (-want +got):\n%s", diff)
		}
		if len(got.Mismatches) != 0 || len(got.ContextDiffs) != 0 {
			t.Errorf("Mismatches = %+v, ContextDiffs = %v, want none", got.Mismatches, got.ContextDiffs)
		}
	})
}
