package check_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/O-Marsters-1997/parity/internal/browser"
	"github.com/O-Marsters-1997/parity/internal/check"
	"github.com/O-Marsters-1997/parity/internal/compare"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

type stateMeasurer struct{}

func (stateMeasurer) Measure(_ context.Context, t browser.Target) (compare.Snapshot, error) {
	nodes := map[string]compare.Node{
		"menu": {Found: len(t.Steps) > 0, Tag: "div"},
		"dead": {},
	}
	return compare.Snapshot{Text: "Go", Nodes: nodes}, nil
}

func TestRun_elementNeitherSideRenders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "design", "prototype"), 0o755); err != nil {
		t.Fatal(err)
	}
	open := manifest.Side{Steps: []manifest.Step{{Kind: manifest.StepClick, Selector: "x"}}}
	mf := manifest.Manifest{
		Parity: manifest.Settings{Prototype: "design/prototype", AppURL: srv.URL, Widths: []int{800}},
		Pairs: []manifest.Pair{{
			ID: "home", Prototype: "home.html",
			Elements: []manifest.Element{{Name: "menu", Prototype: ".menu", App: "menu"}, {Name: "dead", Prototype: ".dead", App: "dead"}},
			States:   []manifest.State{{Name: "open", App: open, Prototype: open}},
		}},
	}
	var out strings.Builder
	if _, err := check.Run(context.Background(), check.Options{Root: root, Manifest: mf, Pair: "home", Measurer: stateMeasurer{}, Out: &out}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if strings.Contains(got, "missing menu") {
		t.Errorf("Run output reports menu, which neither side renders by default but both do when open:\n%s", got)
	}
	if n := strings.Count(got, "missing dead [every state]"); n != 1 {
		t.Errorf("Run output has %d %q lines, want 1:\n%s", n, "missing dead [every state]", got)
	}
}
