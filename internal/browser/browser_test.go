package browser_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/parity/internal/browser"
	"github.com/O-Marsters-1997/parity/internal/compare"
	"github.com/O-Marsters-1997/parity/internal/fixture"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

const page = `<!doctype html>
<style>
  body { margin: 0 }
  .card { position: absolute; top: 10px; left: 20px; width: 100px; height: 40px; padding: 4px;
          background-color: oklch(0.5 0.1 200); color: rgb(255 0 0); display: flex }
  .card:hover { padding: 8px }
  .card.open { height: 80px }
  .loose { display: block }
  .plain { display: block }
</style>
<div class="card" data-component="Card" id="card">hi</div>
<div class="loose" data-component="Loose" id="loose">x</div>
<div class="plain">y</div>
<div class="loose" data-component="Hidden" style="display:none">z</div>
<script>
  if (localStorage.getItem("theme") === "dark") document.getElementById("card").style.display = "block";
  document.getElementById("card").addEventListener("click", (e) => e.currentTarget.classList.add("open"));
  fetch("/api/rail?current=%2F").then((r) => r.text()).then((t) => document.getElementById("loose").textContent = t);
  fetch("/api/missing");
  fetch("/stream").catch(() => {});
</script>`

func serve(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(page))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestChromium_Screenshot(t *testing.T) {
	c := &browser.Chromium{}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	path := filepath.Join(t.TempDir(), "app.png")
	fx := fixture.Fixture{"/api/rail?current=%2F": json.RawMessage(`"served"`)}
	steps := []manifest.Step{{Kind: manifest.StepClick, Selector: "#card"}}
	if err := c.Screenshot(context.Background(), browser.Target{URL: serve(t), Width: 800, Fixture: fx, Steps: steps, App: true}, path); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	})
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 800 {
		t.Errorf("screenshot width = %d, want 800", cfg.Width)
	}
}

func TestChromium_Measure_SharedWorkerStream(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<!doctype html><div id="a" data-component="A">x</div>
<script>
  if (window.SharedWorker) new SharedWorker("/w.js");
  else new EventSource("/stream").onerror = () => {};
</script>`))
	})
	mux.HandleFunc("/w.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = w.Write([]byte(`fetch("/stream")`))
	})
	mux.HandleFunc("/stream", func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	c := &browser.Chromium{}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := c.Measure(context.Background(), browser.Target{URL: srv.URL, Width: 800, Selectors: map[string]string{"a": "#a"}, App: true}); err != nil {
		t.Fatal(err)
	}
}

func serveHTML(t *testing.T, html string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(html)) }))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestChromium_Measure_Settles(t *testing.T) {
	c := &browser.Chromium{}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})

	t.Run("late render replaces an infinite placeholder", func(t *testing.T) {
		url := serveHTML(t, `<!doctype html><style>@keyframes p{50%{opacity:.5}} .ph{animation:p 1s infinite}</style>
<div id="root"><div class="ph" id="ph" data-component="Skeleton">...</div></div>
<script>
  const tick = setInterval(() => { document.getElementById("ph").textContent += "." }, 300);
  setTimeout(() => { clearInterval(tick); document.getElementById("root").innerHTML = '<div id="real" data-component="Real">done</div>' }, 1000);
</script>`)
		got, err := c.Measure(context.Background(), browser.Target{URL: url, Width: 800, Selectors: map[string]string{"real": "#real", "ph": "#ph"}, App: true})
		if err != nil {
			t.Fatal(err)
		}
		if !got.Nodes["real"].Found {
			t.Errorf("content missing from %+v", got.Nodes)
		}
		if got.Nodes["ph"].Found {
			t.Errorf("placeholder measured: %+v", got.Nodes)
		}
	})

	t.Run("a page that never stops mutating is a setup error", func(t *testing.T) {
		url := serveHTML(t, `<!doctype html><div id="a">x</div><script>setInterval(() => { document.getElementById("a").textContent = Math.random() }, 50)</script>`)
		_, err := c.Measure(context.Background(), browser.Target{URL: url, Width: 800, App: true})
		if err == nil || !strings.Contains(err.Error(), url) {
			t.Errorf("err = %v, want one naming %s", err, url)
		}
	})
}

func TestChromium_Measure(t *testing.T) {
	url := serve(t)
	sel := map[string]string{"card": "#card", "ghost": "#nope"}
	fx := fixture.Fixture{"/api/rail?current=%2F": json.RawMessage(`"served"`)}
	c := &browser.Chromium{}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})

	t.Run("box, computed values and oklch colours", func(t *testing.T) {
		got, err := c.Measure(context.Background(), browser.Target{URL: url, Width: 800, Fixture: fx, Selectors: sel, App: true})
		if err != nil {
			t.Fatal(err)
		}
		card := got.Nodes["card"]
		for prop, want := range map[compare.Property]string{
			compare.PropTop: "10px", compare.PropLeft: "20px", compare.PropWidth: "108px", compare.PropHeight: "48px",
			compare.PropPaddingTop: "4px", compare.PropDisplay: "flex",
			compare.PropBackground: "oklch(0.5000 0.1000 200.00 / 1.000)",
			compare.PropColor:      "oklch(0.6280 0.2577 29.23 / 1.000)",
		} {
			if card.Props[prop] != want {
				t.Errorf("card %s = %q, want %q", prop, card.Props[prop], want)
			}
		}
		if !card.Found || got.Nodes["ghost"].Found {
			t.Errorf("Found card=%v ghost=%v, want true false", card.Found, got.Nodes["ghost"].Found)
		}
		if diff := cmp.Diff([]compare.Candidate{{Selector: `[data-component="Loose"]`, Text: `"served"`}}, got.Unmapped); diff != "" {
			t.Errorf("Unmapped (-want +got):\n%s", diff)
		}
	})

	t.Run("fixture interception", func(t *testing.T) {
		got, err := c.Measure(context.Background(), browser.Target{URL: url, Width: 800, Fixture: fx, Selectors: sel, App: true})
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff([]string{"/api/missing"}, got.Unserved); diff != "" {
			t.Errorf("Unserved (-want +got):\n%s", diff)
		}
	})

	t.Run("steps change what is measured", func(t *testing.T) {
		tests := []struct {
			name string
			step manifest.Step
			prop compare.Property
			want string
		}{
			{"click", manifest.Step{Kind: manifest.StepClick, Selector: "#card"}, compare.PropHeight, "96px"},
			{"hover", manifest.Step{Kind: manifest.StepHover, Selector: "#card"}, compare.PropPaddingTop, "8px"},
			{"localStorage", manifest.Step{Kind: manifest.StepLocalStorage, Key: "theme", Value: "dark"}, compare.PropDisplay, "block"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := c.Measure(context.Background(), browser.Target{
					URL: url, Width: 800, Fixture: fx, Selectors: sel, App: true, Steps: []manifest.Step{tt.step},
				})
				if err != nil {
					t.Fatal(err)
				}
				if v := got.Nodes["card"].Props[tt.prop]; v != tt.want {
					t.Errorf("card %s after %s = %q, want %q", tt.prop, tt.name, v, tt.want)
				}
			})
		}
	})

	t.Run("first visible match", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "p.html")
		html := `<!doctype html><body style="margin:0">
<i class="dot" style="display:none"></i><i class="dot" style="display:block;width:6px;height:6px"></i>
<b class="gone" style="visibility:hidden">g</b><b class="flat" style="display:block;height:0"></b>
<p>Alpha beta</p><p style="display:none">hidden words</p></body>`
		if err := os.WriteFile(file, []byte(html), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := c.Measure(context.Background(), browser.Target{URL: "file://" + file, Width: 800,
			Selectors: map[string]string{"dot": ".dot", "gone": ".gone", "flat": ".flat"}})
		if err != nil {
			t.Fatal(err)
		}
		if dot := got.Nodes["dot"]; !dot.Found || dot.Props[compare.PropHeight] != "6px" {
			t.Errorf("dot = %+v, want the visible 6px match", dot)
		}
		if got.Nodes["gone"].Found || got.Nodes["flat"].Found {
			t.Errorf("Found gone=%v flat=%v, want false false", got.Nodes["gone"].Found, got.Nodes["flat"].Found)
		}
		if got.Text != "Alpha beta" {
			t.Errorf("Text = %q, want only the rendered text", got.Text)
		}
	})

	t.Run("border is read from a side that draws one", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "p.html")
		html := `<!doctype html><body style="margin:0;color:rgb(0 0 255)">
<b class="under" style="display:block;height:20px;border-bottom:2px solid rgb(255 0 0)">u</b>
<b class="bare" style="display:block;height:20px">b</b></body>`
		if err := os.WriteFile(file, []byte(html), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := c.Measure(context.Background(), browser.Target{URL: "file://" + file, Width: 800,
			Selectors: map[string]string{"under": ".under", "bare": ".bare"}})
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]map[compare.Property]string{
			"under": {compare.PropBorderColor: "oklch(0.6280 0.2577 29.23 / 1.000)", compare.PropBorderWidth: "2px"},
			"bare":  {compare.PropBorderColor: "none", compare.PropBorderWidth: "0px"},
		}
		for name, props := range want {
			for prop, v := range props {
				if g := got.Nodes[name].Props[prop]; g != v {
					t.Errorf("%s %s = %q, want %q", name, prop, g, v)
				}
			}
		}
	})

	t.Run("an element a person cannot see is not found", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "p.html")
		html := `<!doctype html><style>
.anim::details-content { content-visibility: visible; height: 0; overflow: hidden }
b { display: block; height: 20px }
</style><body style="margin:0">
<div style="display:grid;grid-template-rows:0fr"><div style="overflow:hidden"><b class="folded">f</b></div></div>
<details><summary class="head">h</summary><b class="shut" style="position:absolute">s</b></details>
<details class="anim"><summary>a</summary><b class="animated">a</b></details>
<div style="height:40px;overflow:auto"><b class="scrolled" style="margin-top:200px">c</b></div>
<div style="height:40px;overflow:hidden"><div style="height:40px;overflow:auto"><b class="panelled" style="margin-top:200px">p</b></div></div></body>`
		if err := os.WriteFile(file, []byte(html), 0o644); err != nil {
			t.Fatal(err)
		}
		sel := map[string]string{"folded": ".folded", "shut": ".shut", "animated": ".animated", "head": ".head", "scrolled": ".scrolled", "panelled": ".panelled"}
		got, err := c.Measure(context.Background(), browser.Target{URL: "file://" + file, Width: 800, Selectors: sel})
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]bool{"folded": false, "shut": false, "animated": false, "head": true, "scrolled": true, "panelled": true} {
			if got.Nodes[name].Found != want {
				t.Errorf("%s Found = %v, want %v: clipped-out and closed-details content is unseen, a scroll box's is", name, got.Nodes[name].Found, want)
			}
		}
	})

	t.Run("text is what a person can see", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "p.html")
		html := `<!doctype html><body style="margin:0">
<div style="display:grid;grid-template-rows:0fr"><div style="overflow:hidden"><p>folded words</p></div></div>
<div style="height:0;overflow:clip">clipped words</div>
<div style="height:40px;overflow:auto"><p style="margin:0">scrolled</p><p style="margin:200px 0 0">below</p></div>
<p>shown</p></body>`
		if err := os.WriteFile(file, []byte(html), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := c.Measure(context.Background(), browser.Target{URL: "file://" + file, Width: 800, Selectors: map[string]string{}})
		if err != nil {
			t.Fatal(err)
		}
		if want := "scrolled below shown"; got.Text != want {
			t.Errorf("Text = %q, want %q: text clipped out of an overflow box is not seen, a scroll box's is", got.Text, want)
		}
	})

	t.Run("waits for finite transitions, not infinite animations", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "p.html")
		html := `<!doctype html><style>
@keyframes spin { to { rotate: 360deg } }
#spin { display: block; animation: spin 1s linear infinite }
#fade { display: block; color: rgb(255 0 0); transition: color 300ms linear }
#fade.on { color: rgb(0 0 255) }
</style><i id="spin">s</i><b id="fade" onclick="this.classList.add('on')">f</b>`
		if err := os.WriteFile(file, []byte(html), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := c.Measure(context.Background(), browser.Target{
			URL: "file://" + file, Width: 800, Selectors: map[string]string{"fade": "#fade"},
			Steps: []manifest.Step{{Kind: manifest.StepClick, Selector: "#fade"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if v, want := got.Nodes["fade"].Props[compare.PropColor], "oklch(0.4520 0.3132 264.05 / 1.000)"; v != want {
			t.Errorf("fade color = %q, want the transition's end %q", v, want)
		}
	})

	t.Run("prototype unmapped classes", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "p.html")
		if err := os.WriteFile(file, []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := c.Measure(context.Background(), browser.Target{URL: "file://" + file, Width: 800, Selectors: map[string]string{"card": ".card"}})
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff([]compare.Candidate{{Selector: ".loose", Text: "x"}, {Selector: ".plain", Text: "y"}}, got.Unmapped); diff != "" {
			t.Errorf("Unmapped (-want +got):\n%s", diff)
		}
	})
}

func TestChromium_Env_native(t *testing.T) {
	c := &browser.Chromium{}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	got, err := c.Env()
	if err != nil {
		t.Fatal(err)
	}
	if prefix := "native:" + runtime.GOOS + "/"; !strings.HasPrefix(got, prefix) {
		t.Errorf("Env() = %q, want prefix %q", got, prefix)
	}
}

func TestChromium_Docker(t *testing.T) {
	if err := exec.Command("docker", "info").Run(); err != nil {
		t.Skip("docker is not available")
	}
	c := &browser.Chromium{Docker: true}
	closed := false
	t.Cleanup(func() {
		if !closed {
			if err := c.Close(); err != nil {
				t.Error(err)
			}
		}
	})
	got, err := c.Measure(context.Background(), browser.Target{URL: serve(t), Width: 800, Selectors: map[string]string{"card": "#card"}, App: true})
	if err != nil {
		t.Fatal(err)
	}
	if width := got.Nodes["card"].Props[compare.PropWidth]; width != "108px" {
		t.Errorf("card width = %q, want 108px", width)
	}
	env, err := c.Env()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(env, "docker:") || !strings.HasSuffix(env, "/amd64") {
		t.Errorf("Env() = %q, want docker:<tag>/amd64", env)
	}
	closed = true
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("docker", "ps", "-q", "--filter", "ancestor=mcr.microsoft.com/playwright:v"+strings.TrimSuffix(strings.TrimPrefix(env, "docker:"), "/amd64")+"-noble").Output()
	if err != nil {
		t.Fatal(err)
	}
	if len(bytes.TrimSpace(out)) != 0 {
		t.Errorf("containers still running after Close: %s", out)
	}
}
