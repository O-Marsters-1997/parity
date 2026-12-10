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

func TestRun_failOnRegression(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	proto := button("30px", "20px")
	mf := manifest.Manifest{
		Parity: manifest.Settings{Prototype: "design/prototype", AppURL: srv.URL, Widths: []int{800}},
		Pairs: []manifest.Pair{{ID: "home", Prototype: "home.html", Elements: []manifest.Element{
			{Name: "btn", Prototype: ".btn", App: `[data-component="Button"]`},
		}}},
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "design", "prototype"), 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(app compare.Snapshot, o check.Options) (int, error) {
		o.Root, o.Manifest, o.Measurer, o.Out = root, mf, fakeMeasurer{app, proto}, io.Discard
		return check.Run(context.Background(), o)
	}

	dir := t.TempDir()
	baseline := filepath.Join(dir, "home.json")
	if _, err := run(button("40px", "20px"), check.Options{WriteBaseline: baseline}); err != nil {
		t.Fatal(err)
	}
	otherPair := filepath.Join(dir, "other.json")
	if err := check.WriteBaseline(otherPair, check.Baseline{Pairs: map[string]check.PairBaseline{}}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		app      compare.Snapshot
		baseline string
		failOn   bool
		want     int
	}{
		{"stalled passes the gate", button("40px", "20px"), baseline, true, check.ExitPass},
		{"clean passes the gate", proto, baseline, true, check.ExitPass},
		{"regressed fails the gate", button("40px", "30px"), baseline, true, check.ExitMismatch},
		{"pair missing from baseline fails on any mismatch", button("40px", "20px"), otherPair, true, check.ExitMismatch},
		{"without the gate any mismatch fails", button("40px", "20px"), baseline, false, check.ExitMismatch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := run(tt.app, check.Options{Baseline: tt.baseline, FailOnRegression: tt.failOn})
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Run = %d, want %d", got, tt.want)
			}
		})
	}

	t.Run("gate without a baseline is a setup error", func(t *testing.T) {
		got, err := run(proto, check.Options{FailOnRegression: true})
		if got != check.ExitSetup || err == nil {
			t.Errorf("Run = %d, %v, want %d and an error", got, err, check.ExitSetup)
		}
	})
}
