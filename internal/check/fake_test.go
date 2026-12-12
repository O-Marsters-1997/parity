package check_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/O-Marsters-1997/parity/internal/browser"
	"github.com/O-Marsters-1997/parity/internal/check"
	"github.com/O-Marsters-1997/parity/internal/compare"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

type fakeMeasurer struct{ app, proto compare.Snapshot }

func (f fakeMeasurer) Measure(_ context.Context, t browser.Target) (compare.Snapshot, error) {
	if t.App {
		return f.app, nil
	}
	return f.proto, nil
}

func button(width, height string) compare.Snapshot {
	props := map[compare.Property]string{compare.PropWidth: width, compare.PropHeight: height}
	return compare.Snapshot{Text: "Go", Nodes: map[string]compare.Node{"btn": {Found: true, Tag: "button", Props: props}}}
}

var protoButton = button("30px", "20px")

func homePairRunner(t *testing.T) func(app compare.Snapshot, o check.Options) (int, error) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "design", "prototype"), 0o755); err != nil {
		t.Fatal(err)
	}
	mf := manifest.Manifest{
		Parity: manifest.Settings{Prototype: "design/prototype", AppURL: srv.URL, Widths: []int{800}},
		Pairs: []manifest.Pair{{ID: "home", Prototype: "home.html", Elements: []manifest.Element{
			{Name: "btn", Prototype: ".btn", App: `[data-component="Button"]`},
		}}},
	}
	return func(app compare.Snapshot, o check.Options) (int, error) {
		o.Root, o.Manifest = root, mf
		if o.Measurer == nil {
			o.Measurer = fakeMeasurer{app, protoButton}
		}
		if o.Out == nil {
			o.Out = io.Discard
		}
		return check.Run(context.Background(), o)
	}
}
