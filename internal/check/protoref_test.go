package check_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/O-Marsters-1997/parity/internal/browser"
	"github.com/O-Marsters-1997/parity/internal/check"
	"github.com/O-Marsters-1997/parity/internal/compare"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

type emptyMeasurer struct{}

func (emptyMeasurer) Measure(context.Context, browser.Target) (compare.Snapshot, error) {
	return compare.Snapshot{}, nil
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func runIn(t *testing.T, root, baseline, writeBaseline string) string {
	t.Helper()
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	var out strings.Builder
	_, err := check.Run(context.Background(), check.Options{
		Root: root, Measurer: emptyMeasurer{}, Out: &out, Baseline: baseline, WriteBaseline: writeBaseline,
		Manifest: manifest.Manifest{
			Parity: manifest.Settings{Prototype: "design/prototype", Ref: "design/prototype-ref", AppURL: srv.URL, Widths: []int{800}},
			Pairs:  []manifest.Pair{{ID: "home", Prototype: "home.html"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestRun_prototypeRef(t *testing.T) {
	root := t.TempDir()
	proto := filepath.Join(root, "design", "prototype")
	if err := os.MkdirAll(proto, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, proto, "init")
	if err := os.WriteFile(filepath.Join(proto, "home.html"), []byte("<p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, proto, "add", ".")
	gitIn(t, proto, "commit", "-m", "one")
	first := gitIn(t, proto, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(root, "design", "prototype-ref"), []byte(first[:8]+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if out := runIn(t, root, "", ""); strings.Contains(out, "prototype:") {
		t.Errorf("HEAD at ref warned:\n%s", out)
	}

	baseline := filepath.Join(t.TempDir(), "b.json")
	runIn(t, root, "", baseline)

	if err := os.WriteFile(filepath.Join(proto, "home.html"), []byte("<p>2"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "prototype: at " + first + " (dirty), design/prototype-ref names " + first[:8]
	if out := runIn(t, root, "", ""); !strings.Contains(out, want) {
		t.Errorf("dirty tree: want %q in:\n%s", want, out)
	}

	gitIn(t, proto, "commit", "-am", "two")
	second := gitIn(t, proto, "rev-parse", "HEAD")
	want = "prototype: at " + second + ", design/prototype-ref names " + first[:8]
	out := runIn(t, root, baseline, "")
	if !strings.Contains(out, want) {
		t.Errorf("moved HEAD: want %q in:\n%s", want, out)
	}
	want = "baseline: measured against prototype " + first + ", this is " + second + "; compare with care"
	if !strings.Contains(out, want) {
		t.Errorf("baseline: want %q in:\n%s", want, out)
	}
}

func TestRun_prototypeNotGit(t *testing.T) {
	root := t.TempDir()
	gitIn(t, root, "init")
	if err := os.MkdirAll(filepath.Join(root, "design", "prototype"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, root, "commit", "--allow-empty", "-m", "app")
	if err := os.WriteFile(filepath.Join(root, "design", "prototype-ref"), []byte("abc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := runIn(t, root, "", ""); strings.Contains(out, "prototype:") {
		t.Errorf("non-git prototype warned:\n%s", out)
	}
}
