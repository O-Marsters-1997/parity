package commands_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/urfave/cli/v3"

	"github.com/O-Marsters-1997/parity/internal/browser"
	"github.com/O-Marsters-1997/parity/internal/check"
	"github.com/O-Marsters-1997/parity/internal/commands"
	"github.com/O-Marsters-1997/parity/internal/compare"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

type fakeMeasurer struct {
	snaps map[bool]compare.Snapshot
	calls []browser.Target
	err   error
}

func (f *fakeMeasurer) Measure(_ context.Context, t browser.Target) (compare.Snapshot, error) {
	f.calls = append(f.calls, t)
	if f.err != nil {
		return compare.Snapshot{}, f.err
	}
	return f.snaps[t.App], nil
}

func node(display, padding string) compare.Node {
	return compare.Node{Found: true, Props: map[compare.Property]string{compare.PropDisplay: display, compare.PropPaddingTop: padding}}
}

func writeRepo(t *testing.T, manifestBody string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"design/manifest.toml":       manifestBody,
		"design/prototype/rail.css":  ".rail-item {\n  padding: 4px;\n}\n",
		"app/rail.tsx":               "<div data-component=\"RailItem\">\n",
		"design/prototype/rail.html": "",
	}
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

type fakeShooter struct {
	paths   []string
	targets []browser.Target
}

func (f *fakeShooter) Screenshot(_ context.Context, t browser.Target, path string) error {
	f.paths = append(f.paths, path)
	f.targets = append(f.targets, t)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func run(t *testing.T, m *fakeMeasurer, args ...string) (code int, out string) {
	t.Helper()
	return runCmd(t, m, nil, "check", args...)
}

func runCmd(t *testing.T, m *fakeMeasurer, s *fakeShooter, sub string, args ...string) (code int, out string) {
	t.Helper()
	var buf bytes.Buffer
	var shooter check.Shooter
	if s != nil {
		shooter = s
	}
	app := &cli.Command{Name: "parity", Writer: &buf, Commands: commands.Router(m, shooter), ExitErrHandler: func(_ context.Context, _ *cli.Command, err error) {
		var ec cli.ExitCoder
		if errors.As(err, &ec) {
			code = ec.ExitCode()
		}
	}}
	_ = app.Run(context.Background(), append([]string{"parity", sub}, args...))
	return code, buf.String()
}

func TestShots(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	manifestFor := func(appURL string) string {
		return "[parity]\napp_url='" + appURL + "'\nwidths=[1440,390]\n" +
			"[[pair]]\nid='rail'\nroute='/r'\nprototype='rail.html'\nfixture='echo {}'\n[[pair.state]]\nname='open'\nwidth=390\n" +
			"[[pair]]\nid='other'\nroute='/o'\nprototype='rail.html'\n"
	}
	shot := func(pair, name string) string { return "design/shots/" + pair + "/" + name + ".png" }
	tests := []struct {
		name     string
		appURL   string
		args     []string
		wantCode int
		want     []string
	}{
		{"all pairs", srv.URL, nil, 0, []string{
			shot("rail", "default-1440-app"), shot("rail", "default-1440-prototype"),
			shot("rail", "default-390-app"), shot("rail", "default-390-prototype"),
			shot("rail", "open-390-app"), shot("rail", "open-390-prototype"),
			shot("other", "default-1440-app"), shot("other", "default-1440-prototype"),
			shot("other", "default-390-app"), shot("other", "default-390-prototype"),
		}},
		{"pair and state", srv.URL, []string{"--pair", "rail", "--state", "open"}, 0, []string{
			shot("rail", "open-390-app"), shot("rail", "open-390-prototype"),
		}},
		{"default state only", srv.URL, []string{"--pair", "other", "--state", "default"}, 0, []string{
			shot("other", "default-1440-app"), shot("other", "default-1440-prototype"),
			shot("other", "default-390-app"), shot("other", "default-390-prototype"),
		}},
		{"unknown state", srv.URL, []string{"--state", "nope"}, 2, nil},
		{"dead app", "http://127.0.0.1:1", nil, 2, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := writeRepo(t, manifestFor(tt.appURL))
			s := &fakeShooter{}
			code, _ := runCmd(t, &fakeMeasurer{}, s, "shots", append([]string{"--root", root}, tt.args...)...)
			if code != tt.wantCode {
				t.Errorf("exit = %d, want %d", code, tt.wantCode)
			}
			var got []string
			for _, p := range s.paths {
				got = append(got, strings.TrimPrefix(p, root+"/"))
				if overlay, ok := strings.CutSuffix(p, "-app.png"); ok {
					if _, err := os.Stat(overlay + "-overlay.png"); err != nil {
						t.Errorf("no overlay beside %s: %v", p, err)
					}
				}
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("paths (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("targets", shotsTargets)
	t.Run("relative root", shotsRelativeRoot)
}

func shotsRelativeRoot(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	root := writeRepo(t, "[parity]\napp_url='"+srv.URL+"'\nwidths=[1440]\n[[pair]]\nid='rail'\nroute='/r'\nprototype='rail.html'\n")
	t.Chdir(root)
	s := &fakeShooter{}
	if code, _ := runCmd(t, &fakeMeasurer{}, s, "shots"); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if len(s.targets) != 2 {
		t.Fatalf("shots = %d, want 2", len(s.targets))
	}
	if got := s.targets[1].URL; !strings.HasPrefix(got, "http://127.0.0.1:") || !strings.HasSuffix(got, "/rail.html") {
		t.Errorf("prototype URL = %q, want loopback http .../rail.html", got)
	}
}

func TestShots_overlayFailureKeepsShooting(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	root := writeRepo(t, "[parity]\napp_url='"+srv.URL+"'\nwidths=[1440,390]\n[[pair]]\nid='rail'\nroute='/r'\nprototype='rail.html'\n")
	s := &fakeShooter{}
	code, _ := runCmd(t, &fakeMeasurer{err: errors.New("boom")}, s, "shots", "--root", root)
	if code != check.ExitSetup {
		t.Errorf("exit = %d, want %d", code, check.ExitSetup)
	}
	if len(s.paths) != 4 {
		t.Errorf("screenshots taken = %d, want 4: every width still shot", len(s.paths))
	}
}

func TestShots_foundNodesDoNotPanic(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	root := writeRepo(t, "[parity]\napp_url='"+srv.URL+"'\nwidths=[1440]\n[[pair]]\nid='rail'\nroute='/r'\nprototype='rail.html'\n")
	s := &fakeShooter{}
	m := &fakeMeasurer{snaps: map[bool]compare.Snapshot{
		true:  {Nodes: map[string]compare.Node{"rail-item": node("flex", "4px")}},
		false: {Nodes: map[string]compare.Node{"rail-item": node("flex", "8px")}},
	}}
	runCmd(t, m, s, "shots", "--root", root)
	if len(s.paths) != 2 {
		t.Errorf("screenshots taken = %d, want 2", len(s.paths))
	}
}

func shotsTargets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	root := writeRepo(t, "[parity]\napp_url='"+srv.URL+"'\nwidths=[1440]\n[[pair]]\nid='rail'\nroute='/r'\nprototype='rail.html'\nfixture='echo {}'\n")
	s := &fakeShooter{}
	if code, _ := runCmd(t, &fakeMeasurer{}, s, "shots", "--root", root); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if len(s.targets) != 2 {
		t.Fatalf("shots = %d, want 2", len(s.targets))
	}
	app, proto := s.targets[0], s.targets[1]
	if !app.App || app.Fixture == nil || app.Width != 1440 || app.URL != srv.URL+"/r" {
		t.Errorf("app target = %+v", app)
	}
	if proto.App || proto.Fixture != nil || !strings.HasPrefix(proto.URL, "http://127.0.0.1:") {
		t.Errorf("prototype target = %+v", proto)
	}
}

func TestDirection(t *testing.T) {
	root := t.TempDir()
	proto := filepath.Join(root, "design", "prototype")
	for path, body := range map[string]string{
		filepath.Join(proto, "a.html"):                 "<p>\n",
		filepath.Join(root, "design", "manifest.toml"): "[[pair]]\nid='a'\nprototype='a.html'\n",
		filepath.Join(root, ".gitignore"):              "design/prototype/\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(dir string, args ...string) string {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git(proto, "init", "-q")
	git(proto, "add", ".")
	git(proto, "commit", "-qm", "p")
	sha := git(proto, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(root, "design", "prototype-ref"), []byte(sha), 0o644); err != nil {
		t.Fatal(err)
	}
	git(root, "init", "-q")
	git(root, "add", ".")
	git(root, "commit", "-qm", "a")

	var out bytes.Buffer
	app := &cli.Command{Name: "parity", Commands: commands.Router(nil, nil), Writer: &out}
	if err := app.Run(context.Background(), []string{"parity", "direction", "--root", root}); err != nil {
		t.Fatal(err)
	}
	if want := "a\tin-sync\tapp: \tprototype: \n"; out.String() != want {
		t.Errorf("direction output = %q, want %q", out.String(), want)
	}
}

func TestCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	manifestFor := func(appURL, extra string) string {
		return "[parity]\napp_url='" + appURL + "'\nwidths=[1440,390]\n[[pair]]\nid='rail'\nroute='/r'\nprototype='rail.html'\nfixture='echo {}'\n" +
			"[[pair.element]]\nname='item'\nprototype='.rail-item'\napp='[data-component=\"RailItem\"]'\n" + extra
	}
	matching := map[bool]compare.Snapshot{
		true:  {Nodes: map[string]compare.Node{"item": node("flex", "4px")}},
		false: {Nodes: map[string]compare.Node{"item": node("flex", "4px")}},
	}
	differing := map[bool]compare.Snapshot{
		true:  {Nodes: map[string]compare.Node{"item": node("flex", "8px")}},
		false: {Nodes: map[string]compare.Node{"item": node("flex", "4px")}},
	}
	missing := map[bool]compare.Snapshot{
		true:  {Nodes: map[string]compare.Node{"item": node("flex", "4px")}},
		false: {Nodes: map[string]compare.Node{"item": {}}},
	}
	unmapped := map[bool]compare.Snapshot{
		true:  {Nodes: matching[true].Nodes, Unmapped: []compare.Candidate{{Selector: "Extra"}}},
		false: matching[false],
	}
	protoUnmapped := map[bool]compare.Snapshot{
		true:  matching[true],
		false: {Nodes: matching[false].Nodes, Unmapped: []compare.Candidate{{Selector: ".btn"}}},
	}
	otherData := map[bool]compare.Snapshot{
		true:  {Nodes: differing[true].Nodes, Text: "Home Tickets alpha beta gamma"},
		false: {Nodes: differing[false].Nodes, Text: "Home Tickets delta epsilon zeta"},
	}
	withRequired := func(required string) string {
		return strings.Replace(manifestFor(srv.URL, ""), "widths=[1440,390]\n", "widths=[1440,390]\nrequired="+required+"\n", 1)
	}
	globalManifest := "[parity]\napp_url='" + srv.URL + "'\nwidths=[1440,390]\n[[parity.element]]\nname='item'\nprototype='.rail-item'\napp='[data-component=\"RailItem\"]'\n" +
		"[[pair]]\nid='rail'\nroute='/r'\nprototype='rail.html'\nfixture='echo {}'\n"
	line := "rail: item [default@1440] padding-top app 8px, prototype 4px (design/prototype/rail.css:1 | app/rail.tsx:1, design/manifest.toml:12) [c1]\n"
	tests := []struct {
		name     string
		manifest string
		snaps    map[bool]compare.Snapshot
		args     []string
		wantCode int
		wantOut  string
		wantRuns int
	}{
		{"pass", manifestFor(srv.URL, ""), matching, nil, 0, "", 4},
		{"mismatch with locations", manifestFor(srv.URL, ""), differing, []string{"--width", "1440"}, 1, line, 2},
		{"missing element fails", manifestFor(srv.URL, ""), missing, []string{"--width", "390"}, 1, "rail: missing item [default@390]\n", 2},
		{"unmapped warns only", manifestFor(srv.URL, ""), unmapped, []string{"--width", "390"}, 0, "rail: unmapped app Extra\n", 2},
		{"required and unmapped fails", withRequired("['.btn']"), protoUnmapped, []string{"--width", "390"}, 1, "rail: unmapped required prototype .btn [default@390]\n", 2},
		{"required and mapped passes", withRequired("['.btn']"), matching, []string{"--width", "390"}, 0, "", 2},
		{"unmapped outside required warns", withRequired("['.chip']"), protoUnmapped, []string{"--width", "390"}, 0, "rail: unmapped prototype .btn\n", 2},
		{"pair required and unmapped fails", strings.Replace(manifestFor(srv.URL, ""), "fixture='echo {}'\n", "fixture='echo {}'\nrequired=['.btn']\n", 1), protoUnmapped, []string{"--width", "390"}, 1, "rail: unmapped required prototype .btn [default@390]\n", 2},
		{"absent setting warns only", manifestFor(srv.URL, ""), protoUnmapped, []string{"--width", "390"}, 0, "rail: unmapped prototype .btn\n", 2},
		{"different data leads and fails", manifestFor(srv.URL, ""), otherData, []string{"--width", "1440"}, 1,
			"rail: data-mismatch [default@1440] app and prototype share 25% of their words, so they render different data\n" + line, 2},
		{"summary", manifestFor(srv.URL, ""), differing, []string{"--summary"}, 1,
			"rail: 2 mismatches, 0 missing, 0 unmapped, 0 unserved, 0 data-mismatch, 0 context-differs\n  elements: item 2\n  properties: padding-top 2\n  regions: item 2\n  causes: 1\n    c1: 2 lines of item padding-top +4px cite one rule (earliest: item)\n", 4},
		{"summary of a clean pair", manifestFor(srv.URL, ""), matching, []string{"--summary"}, 0,
			"rail: 0 mismatches, 0 missing, 0 unmapped, 0 unserved, 0 data-mismatch, 0 context-differs\n", 4},
		{"state width and pair filter", manifestFor(srv.URL, "[[pair.state]]\nname='open'\nwidth=390\n"), matching, []string{"--pair", "rail"}, 0, "", 6},
		{"global element compares", globalManifest, matching, []string{"--width", "390"}, 0, "", 2},
		{"global element absent from page is skipped", globalManifest, missing, []string{"--width", "390"}, 0, "", 2},
		{"unknown pair", manifestFor(srv.URL, ""), matching, []string{"--pair", "nope"}, 2, "", 0},
		{"dead app", manifestFor("http://127.0.0.1:1", ""), matching, nil, 2, "", 0},
		{"bad manifest", "[[pair]]\nid='a'\n[[pair]]\nid='a'\n", matching, nil, 2, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := writeRepo(t, tt.manifest)
			m := &fakeMeasurer{snaps: tt.snaps}
			code, out := run(t, m, append([]string{"--root", root}, tt.args...)...)
			if code != tt.wantCode {
				t.Errorf("exit = %d, want %d", code, tt.wantCode)
			}
			if diff := cmp.Diff(tt.wantOut, strings.ReplaceAll(out, root+"/", "")); diff != "" {
				t.Errorf("output (-want +got):\n%s", diff)
			}
			if len(m.calls) != tt.wantRuns {
				t.Errorf("measure calls = %d, want %d", len(m.calls), tt.wantRuns)
			}
		})
	}
}

func TestMap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	base := "[parity]\napp_url='" + srv.URL + "'\n[[pair]]\nid='rail'\nroute='/r'\nprototype='rail.html'\n"
	root := writeRepo(t, base)
	m := &fakeMeasurer{snaps: map[bool]compare.Snapshot{
		true:  {Unmapped: []compare.Candidate{{Selector: `[data-component="RailItem"]`, Text: "Home"}, {Selector: `[data-component="Dup"]`, Text: "x"}}},
		false: {Unmapped: []compare.Candidate{{Selector: ".rail-item", Text: "Home"}, {Selector: ".a", Text: "x"}, {Selector: ".b", Text: "x"}}},
	}}
	var out bytes.Buffer
	app := &cli.Command{Name: "parity", Writer: &out, Commands: commands.Router(m, nil)}
	if err := app.Run(context.Background(), []string{"parity", "map", "--root", root, "--pair", "rail"}); err != nil {
		t.Fatal(err)
	}
	if len(m.calls) != 2 || m.calls[0].Width != 1440 {
		t.Fatalf("measured %d targets, want 2 with first width 1440", len(m.calls))
	}
	if err := os.WriteFile(filepath.Join(root, "design", "manifest.toml"), []byte(base+out.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	mf, err := manifest.Load(root)
	if err != nil {
		t.Fatalf("manifest.Load after pasting output %q: %v", out.String(), err)
	}
	want := []manifest.Element{{Name: "RailItem", Prototype: ".rail-item", App: `[data-component="RailItem"]`}}
	if diff := cmp.Diff(want, mf.Pairs[0].Elements); diff != "" {
		t.Errorf("elements (-want +got):\n%s", diff)
	}
}

func TestBrowserFlag(t *testing.T) {
	root := writeRepo(t, "[parity]\n")
	for _, cmd := range []string{"check", "shots", "map"} {
		t.Run(cmd, func(t *testing.T) {
			args := []string{"--root", root, "--browser", "firefox"}
			if cmd == "map" {
				args = append(args, "--pair", "x")
			}
			if code, _ := runCmd(t, &fakeMeasurer{}, nil, cmd, args...); code != check.ExitSetup {
				t.Errorf("%s --browser firefox exit = %d, want %d", cmd, code, check.ExitSetup)
			}
		})
	}
}
