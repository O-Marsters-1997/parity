package compare_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/parity/internal/compare"
)

func TestGroup_consequencesAreNotCauses(t *testing.T) {
	ms := []compare.Mismatch{
		{Element: "head", State: "default", Width: 1440, Property: compare.PropTop, App: "116px", Prototype: "100px"},
		{Element: "title", State: "default", Width: 1440, Property: compare.PropTop, App: "130px", Prototype: "100px", Within: "head"},
		{Element: "sub", State: "default", Width: 1440, Property: compare.PropTop, App: "150px", Prototype: "132px", Within: "head"},
	}
	want := []compare.Cause{
		{Element: "head", Property: compare.PropTop, Delta: "+16px", State: "default", Width: 1440, Earliest: "head", Members: []int{0}},
	}
	if diff := cmp.Diff(want, compare.Group(ms, nil)); diff != "" {
		t.Errorf("Group (-want +got):\n%s", diff)
	}
}

func TestGroup_shallowestCauseFirst(t *testing.T) {
	ms := []compare.Mismatch{
		{Element: "ic", State: "default", Width: 1440, Property: compare.PropFontSize, App: "10px", Prototype: "12px", Source: "a", Depth: 2},
		{Element: "ic", State: "default", Width: 1440, Property: compare.PropFontSize, App: "10px", Prototype: "12px", Source: "a", Depth: 2},
		{Element: "panel", State: "default", Width: 1440, Property: compare.PropTop, App: "116px", Prototype: "100px", Depth: 0},
	}
	got := compare.Group(ms, nil)
	if len(got) != 2 || got[0].Element != "panel" || got[0].Depth != 0 || got[1].Depth != 2 {
		t.Errorf("Group = %+v, want the depth-0 panel cause first", got)
	}
}

func TestGroup_unitlessCauseHasNoDelta(t *testing.T) {
	ms := []compare.Mismatch{
		{Element: "cite", State: "default", Width: 1440, Property: compare.PropFontWeight, App: "400", Prototype: "590"},
	}
	want := []compare.Cause{
		{Element: "cite", Property: compare.PropFontWeight, State: "default", Width: 1440, Earliest: "cite", Members: []int{0}},
	}
	if diff := cmp.Diff(want, compare.Group(ms, nil)); diff != "" {
		t.Errorf("Group (-want +got):\n%s", diff)
	}
}

func TestGroup(t *testing.T) {
	m := func(el string, p compare.Property, app, proto, src string) compare.Mismatch {
		return compare.Mismatch{Element: el, State: "default", Width: 1440, Property: p, App: app, Prototype: proto, Source: src}
	}
	ms := []compare.Mismatch{
		m("ic", compare.PropWidth, "10px", "12px", "ic.css:1 | ic.tsx:1"),
		m("sh-nav", compare.PropLeft, "216px", "232px", "a"),
		m("sh-main", compare.PropLeft, "240px", "256.2px", "b"),
		m("ic", compare.PropWidth, "10px", "14px", "ic.css:1 | ic.tsx:1"),
		m("sh-foot", compare.PropTop, "100px", "90px", "c"),
		m("sh-side", compare.PropLeft, "50px", "40px", "d"),
		m("sh-head", compare.PropTop, "5px", "9px", "e"),
	}
	order := []string{"sh-main", "sh-nav", "ic"}
	want := []compare.Cause{
		{Element: "ic", Property: compare.PropWidth, State: "default", Width: 1440, Earliest: "ic", Members: []int{0, 3}},
		{Offset: true, Element: "sh-nav", Property: compare.PropLeft, Delta: "-16.2px", State: "default", Width: 1440, Earliest: "sh-main", Members: []int{1, 2}},
		{Element: "sh-foot", Property: compare.PropTop, Delta: "+10px", State: "default", Width: 1440, Earliest: "sh-foot", Members: []int{4}},
		{Element: "sh-side", Property: compare.PropLeft, Delta: "+10px", State: "default", Width: 1440, Earliest: "sh-side", Members: []int{5}},
		{Element: "sh-head", Property: compare.PropTop, Delta: "-4px", State: "default", Width: 1440, Earliest: "sh-head", Members: []int{6}},
	}
	if diff := cmp.Diff(want, compare.Group(ms, order)); diff != "" {
		t.Errorf("Group (-want +got):\n%s", diff)
	}
}
