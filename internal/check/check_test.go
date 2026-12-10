package check

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/parity/internal/manifest"
)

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
