package check

import (
	"testing"

	"github.com/O-Marsters-1997/parity/internal/compare"
)

func TestPairStats_baselineConvertsMissingToMismatch(t *testing.T) {
	before := &pairStats{id: "home", keys: []Line{
		{Class: classMissing, Element: "row", Context: "default@800"},
		{Class: classUnmapped, Element: "app x"},
		{Class: classUnmapped, Element: "app x"},
	}}
	after := &pairStats{id: "home", found: []compare.Mismatch{{Element: "row", Property: "top", State: "default", Width: 800}}}

	b := before.baseline()
	if len(b.Lines) != 2 {
		t.Errorf("baseline lines = %d, want 2 (repeated unmapped counts once)", len(b.Lines))
	}
	d := Compare(b, after.baseline(), false)
	if d.Converted != 1 || d.Verdict == VerdictRegressed {
		t.Errorf("Compare = %s, want 1 converted and not regressed", d)
	}
}
