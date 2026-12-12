package check

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/parity/internal/baseline"
	"github.com/O-Marsters-1997/parity/internal/compare"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

func TestReport_differences(t *testing.T) {
	r := &report{cur: &pairStats{}, o: Options{Manifest: manifest.Manifest{Parity: manifest.Settings{Required: []string{"p"}}}}}
	res := compare.Result{
		Missing:           []compare.Miss{{Element: "glyph", Context: "tbl", Prototype: 8}},
		ContextDiffs:      []string{"x"},
		Unserved:          []string{"/u"},
		TagGaps:           []string{"g"},
		UnmappedApp:       []string{"a"},
		UnmappedPrototype: []string{"p", "q"},
	}
	var lines []baseline.Line
	var texts []string
	for _, d := range r.differences(manifest.Pair{}, baseline.Cell{State: "default", Width: 800}, res) {
		lines = append(lines, d.line)
		texts = append(texts, d.text)
	}
	wantLines := []baseline.Line{
		{Class: baseline.ClassMissing, Element: "glyph", Context: "default@800", Instance: "tbl", MissingUnits: 8},
		{Class: baseline.ClassContext, Element: "x", Context: "default@800"},
		{Class: baseline.ClassUnserved, Element: "/u", Context: "default@800"},
		{Class: baseline.ClassUnmapped, Element: "tag gap g"},
		{Class: baseline.ClassUnmapped, Element: "app a"},
		{Class: baseline.ClassUnmapped, Element: "prototype p"},
		{Class: baseline.ClassUnmapped, Element: "prototype q"},
	}
	if diff := cmp.Diff(wantLines, lines); diff != "" {
		t.Errorf("differences lines (-want +got):\n%s", diff)
	}
	if len(texts) != len(wantLines) || texts[5] != "unmapped required prototype p [default@800]" || texts[6] != "unmapped prototype q" {
		t.Errorf("differences texts = %q", texts)
	}
}

func TestSelectors_baseExcludesVariants(t *testing.T) {
	elements := []manifest.Element{
		{Name: "btn", Prototype: ".btn", App: `[data-component="Button"]`},
		{Name: "btn[small]", Prototype: ".btn.btn-sm", App: `[data-component="Button"][data-variant="small"]`, Parent: "btn"},
	}
	app, proto := selectors(elements)
	wantApp := map[string]string{
		"btn":        `[data-component="Button"]:not([data-variant="small"])`,
		"btn[small]": `[data-component="Button"][data-variant="small"]`,
	}
	wantProto := map[string]string{"btn": ".btn:not(.btn-sm)", "btn[small]": ".btn.btn-sm"}
	if diff := cmp.Diff(wantApp, app); diff != "" {
		t.Errorf("app (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(wantProto, proto); diff != "" {
		t.Errorf("prototype (-want +got):\n%s", diff)
	}
}
