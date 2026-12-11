package check_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/O-Marsters-1997/parity/internal/browser"
	"github.com/O-Marsters-1997/parity/internal/check"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

func TestRun(t *testing.T) {
	const style = `<style>*{margin:0}</style>`
	const smallBox, plainBox = "position:absolute;top:0;left:0;width:30px;height:20px", "position:absolute;top:50px;left:0;width:80px;height:40px"
	elements := []manifest.Element{
		{Name: "btn", Prototype: ".btn", App: `[data-component="Button"]`},
		{Name: "btn[small]", Prototype: ".btn.btn-sm", App: `[data-component="Button"][data-variant="small"]`, Parent: "btn"},
	}
	appPage := style +
		`<button data-component="Button" data-variant="small" style="` + smallBox + `">Go</button>` +
		`<button data-component="Button" style="` + plainBox + `">Go</button>`
	protoPage := style +
		`<button class="btn" style="` + plainBox + `">Go</button>` +
		`<button class="btn btn-sm" style="` + smallBox + `">Go</button>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, appPage)
	}))
	t.Cleanup(srv.Close)
	root := t.TempDir()
	proto := filepath.Join(root, "design", "prototype")
	if err := os.MkdirAll(proto, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proto, "home.html"), []byte(protoPage), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &browser.Chromium{}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})

	t.Run("repeated selectors in different orders pair by variant", func(t *testing.T) {
		var out strings.Builder
		code, err := check.Run(context.Background(), check.Options{
			Root: root, Pair: "home", Measurer: c, Out: &out,
			Manifest: manifest.Manifest{
				Parity: manifest.Settings{Prototype: "design/prototype", AppURL: srv.URL, Widths: []int{800}},
				Pairs:  []manifest.Pair{{ID: "home", Prototype: "home.html", Elements: elements}},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if code != check.ExitPass {
			t.Errorf("Run = %d, want %d:\n%s", code, check.ExitPass, out.String())
		}
	})
}

func TestRun_pairsRepeatedInstancesByContext(t *testing.T) {
	const style = `<style>*{margin:0} div{position:absolute;top:0;left:100px;width:200px;height:100px}</style>`
	const top, inRail = "position:absolute;top:10px;left:100px;width:80px;height:40px", "position:absolute;top:10px;left:0;width:80px;height:40px"
	elements := []manifest.Element{
		{Name: "rail", Prototype: ".rail", App: `[data-component="Rail"]`},
		{Name: "btn", Prototype: ".btn", App: `[data-component="Button"]`},
	}
	appRail := `<div data-component="Rail"><button data-component="Button" style="` + inRail + `">Go</button></div>`
	protoRail := `<div class="rail"><button class="btn" style="` + inRail + `">Go</button></div>`
	appTop := `<button data-component="Button" style="` + top + `">Go</button>`
	protoTop := `<button class="btn" style="` + top + `">Go</button>`

	tests := []struct {
		name, app, proto string
		wantCode         int
		wantOut          string
	}{
		{"opposite orders pair by context", style + appTop + appRail, style + protoRail + protoTop, check.ExitPass, ""},
		{"same count in differently named contexts is one line", style + appRail, style + protoTop, check.ExitMismatch, `context differs: btn app "rail", prototype "" (1)`},
		{"unequal leftovers pair the overlap", style + appRail + appRail, style + protoTop, check.ExitMismatch, `context differs: btn app "rail", prototype "" (1)`},
		{"unequal leftovers keep the remainder missing", style + appRail + appRail, style + protoTop, check.ExitMismatch, `missing btn in "rail" (app 1, prototype 0)`},
		{"count difference reports the extra instance", style + appRail, style + protoRail + protoTop, check.ExitMismatch, `missing btn in "" (app 0, prototype 1)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, tt.app)
			}))
			t.Cleanup(srv.Close)
			root := t.TempDir()
			proto := filepath.Join(root, "design", "prototype")
			if err := os.MkdirAll(proto, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(proto, "home.html"), []byte(tt.proto), 0o644); err != nil {
				t.Fatal(err)
			}
			c := &browser.Chromium{}
			t.Cleanup(func() {
				if err := c.Close(); err != nil {
					t.Error(err)
				}
			})
			var out strings.Builder
			code, err := check.Run(context.Background(), check.Options{
				Root: root, Pair: "home", Measurer: c, Out: &out,
				Manifest: manifest.Manifest{
					Parity: manifest.Settings{Prototype: "design/prototype", AppURL: srv.URL, Widths: []int{800}},
					Pairs:  []manifest.Pair{{ID: "home", Prototype: "home.html", Elements: elements}},
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			if code != tt.wantCode || !strings.Contains(out.String(), tt.wantOut) {
				t.Errorf("Run = %d, want %d containing %q:\n%s", code, tt.wantCode, tt.wantOut, out.String())
			}
		})
	}
}

func TestRun_contextDiffsEnterBaseline(t *testing.T) {
	const style = `<style>*{margin:0} div{position:absolute;top:0;left:100px;width:200px;height:100px}</style>`
	const inRail, outside = "position:absolute;top:10px;left:0;width:80px;height:40px", "position:absolute;top:10px;left:100px;width:80px;height:40px"
	elements := []manifest.Element{
		{Name: "rail", Prototype: ".rail", App: `[data-component="Rail"]`},
		{Name: "btn", Prototype: ".btn", App: `[data-component="Button"]`},
	}
	appRail := `<div data-component="Rail"><button data-component="Button" style="` + inRail + `">Go</button></div>`
	protoRail := `<div class="rail"><button class="btn" style="` + inRail + `">Go</button></div>`
	protoTop := `<div class="rail"></div><button class="btn" style="` + outside + `">Go</button>`

	root := t.TempDir()
	proto := filepath.Join(root, "design", "prototype")
	if err := os.MkdirAll(proto, 0o755); err != nil {
		t.Fatal(err)
	}
	c := &browser.Chromium{}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	run := func(app, protoHTML, write, read string) string {
		t.Helper()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, app)
		}))
		defer srv.Close()
		if err := os.WriteFile(filepath.Join(proto, "home.html"), []byte(protoHTML), 0o644); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		if _, err := check.Run(context.Background(), check.Options{
			Root: root, Pair: "home", Measurer: c, Out: &out, WriteBaseline: write, Baseline: read,
			Manifest: manifest.Manifest{
				Parity: manifest.Settings{Prototype: "design/prototype", AppURL: srv.URL, Widths: []int{800}},
				Pairs:  []manifest.Pair{{ID: "home", Prototype: "home.html", Elements: elements}},
			},
		}); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	withLine := filepath.Join(root, "with.json")
	run(style+appRail, style+protoTop, withLine, "")
	data, err := os.ReadFile(withLine)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"class": "context"`) {
		t.Fatalf("baseline lacks the context line:\n%s", data)
	}
	if out := run(style+appRail, style+protoRail, "", withLine); !strings.Contains(out, "resolved 1") {
		t.Errorf("line gone: want resolved 1:\n%s", out)
	}
	cleanLine := filepath.Join(root, "clean.json")
	run(style+appRail, style+protoRail, cleanLine, "")
	if out := run(style+appRail, style+protoTop, "", cleanLine); !strings.Contains(out, "added 1") {
		t.Errorf("line appeared: want added 1:\n%s", out)
	}
}
