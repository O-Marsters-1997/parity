package check_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/O-Marsters-1997/parity/internal/browser"
	"github.com/O-Marsters-1997/parity/internal/check"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

const styleText = "Save changes now please"

func styledPage(padding, text string) string {
	return fmt.Sprintf(`<!doctype html><style>body{margin:0}.btn{display:block;width:120px;box-sizing:border-box;padding:%s}</style>
<div class="btn" data-component="Button">%s</div>`, padding, text)
}

func TestRun_gateJudgesRealStyleChanges(t *testing.T) {
	var page atomic.Value
	set := func(padding, text string) { page.Store(styledPage(padding, text)) }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(page.Load().(string)))
	}))
	t.Cleanup(srv.Close)

	root := t.TempDir()
	protoDir := filepath.Join(root, "design", "prototype")
	if err := os.MkdirAll(protoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	proto := styledPage("10px", styleText)
	if err := os.WriteFile(filepath.Join(protoDir, "home.html"), []byte(proto), 0o644); err != nil {
		t.Fatal(err)
	}
	mf := manifest.Manifest{
		Parity: manifest.Settings{Prototype: "design/prototype", AppURL: srv.URL, Widths: []int{800}},
		Pairs: []manifest.Pair{{ID: "home", Prototype: "home.html", Elements: []manifest.Element{
			{Name: "btn", Prototype: ".btn", App: `[data-component="Button"]`},
		}}},
	}
	c := &browser.Chromium{}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	run := func(t *testing.T, o check.Options) (int, string) {
		t.Helper()
		var out strings.Builder
		o.Root, o.Manifest, o.Measurer, o.Out = root, mf, c, &out
		code, err := check.Run(context.Background(), o)
		if err != nil {
			t.Fatal(err)
		}
		return code, out.String()
	}
	baselineAt := func(t *testing.T, padding string) string {
		t.Helper()
		set(padding, styleText)
		path := filepath.Join(t.TempDir(), "base.json")
		run(t, check.Options{WriteBaseline: path})
		return path
	}
	gate := func(t *testing.T, base string) (int, string) {
		t.Helper()
		return run(t, check.Options{Baseline: base, FailOnRegression: true})
	}
	regressedNaming := func(t *testing.T, base, line string) {
		t.Helper()
		code, out := gate(t, base)
		if code != check.ExitMismatch || !strings.Contains(out, "home: regressed:") || !strings.Contains(out, line) {
			t.Errorf("Run = %d, want %d with a regressed verdict and %q in\n%s", code, check.ExitMismatch, line, out)
		}
	}

	t.Run("a change to a matching style regresses", func(t *testing.T) {
		base := baselineAt(t, "10px")
		set("14px", styleText)
		regressedNaming(t, base, "btn [default@800] padding-top app 14px, prototype 10px")
	})

	t.Run("worsening an existing mismatch regresses", func(t *testing.T) {
		base := baselineAt(t, "12px")
		set("16px", styleText)
		regressedNaming(t, base, "btn [default@800] padding-top app 16px, prototype 10px")
	})

	t.Run("no change, a text-only change and a revert add nothing", func(t *testing.T) {
		base := baselineAt(t, "12px")
		addsNothing := func(t *testing.T) {
			t.Helper()
			code, out := gate(t, base)
			if code != check.ExitPass || strings.Contains(out, "home: regressed:") || !strings.Contains(out, "added 0, resolved 0") {
				t.Errorf("Run = %d, want %d and a verdict adding nothing in\n%s", code, check.ExitPass, out)
			}
		}
		t.Run("re-run", addsNothing)
		t.Run("text only", func(t *testing.T) {
			set("12px", "Save changes now")
			addsNothing(t)
		})
		t.Run("change then revert", func(t *testing.T) {
			set("14px", styleText)
			if code, out := gate(t, base); code != check.ExitMismatch || !strings.Contains(out, "home: regressed:") {
				t.Fatalf("changed: Run = %d, want %d and a regressed verdict in\n%s", code, check.ExitMismatch, out)
			}
			set("12px", styleText)
			addsNothing(t)
		})
	})
}
