package direction_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/O-Marsters-1997/parity/internal/direction"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

type repos struct{ root, proto string }

func setup(t *testing.T) repos {
	t.Helper()
	root := t.TempDir()
	proto := filepath.Join(root, "proto")
	write(t, filepath.Join(proto, "card.html"), "<p>\n")
	write(t, filepath.Join(proto, "style.css"), ".card {\n}\n")
	git(t, proto, "init", "-q")
	git(t, proto, "add", ".")
	git(t, proto, "commit", "-qm", "p")
	sha := git(t, proto, "rev-parse", "HEAD")

	write(t, filepath.Join(root, "src", "card.tsx"), "<div data-component=\"card\">\n")
	write(t, filepath.Join(root, "ref"), sha+"\n")
	write(t, filepath.Join(root, ".gitignore"), "proto/\n")
	git(t, root, "init", "-q")
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "a")
	return repos{root, proto}
}

func testManifest() manifest.Manifest {
	return manifest.Manifest{
		Parity: manifest.Settings{Prototype: "proto", Ref: "ref"},
		Pairs: []manifest.Pair{{
			ID: "card", Prototype: "card.html?x=1",
			Elements: []manifest.Element{{Name: "c", App: `[data-component="card"]`, Prototype: ".card"}},
		}},
	}
}

func TestPairs(t *testing.T) {
	tests := []struct {
		name          string
		touchApp      bool
		touchProto    string
		want          direction.Status
		wantApp       []string
		wantPrototype []string
	}{
		{"in sync", false, "", direction.StatusInSync, nil, nil},
		{"app behind", false, "style.css", direction.StatusAppBehind, nil, []string{"style.css"}},
		{"prototype behind", true, "", direction.StatusPrototypeBehind, []string{"src/card.tsx"}, nil},
		{"both", true, "card.html", direction.StatusBoth, []string{"src/card.tsx"}, []string{"card.html"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := setup(t)
			if tt.touchApp {
				write(t, filepath.Join(r.root, "src", "card.tsx"), "<div data-component=\"card\">\nmore\n")
			}
			if tt.touchProto != "" {
				write(t, filepath.Join(r.proto, tt.touchProto), "changed\n.card {\n")
				git(t, r.proto, "add", ".")
				git(t, r.proto, "commit", "-qm", "later")
			}
			got, err := direction.Pairs(context.Background(), r.root, testManifest())
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].Pair != "card" || got[0].Status != tt.want ||
				!slices.Equal(got[0].AppFiles, tt.wantApp) || !slices.Equal(got[0].PrototypeFiles, tt.wantPrototype) {
				t.Errorf("Pairs = %+v, want status %s app %v prototype %v", got, tt.want, tt.wantApp, tt.wantPrototype)
			}
		})
	}
}

func TestPairsVariantElement(t *testing.T) {
	r := setup(t)
	write(t, filepath.Join(r.proto, "style.css"), ".card {\n}\n.card.big {\n}\n")
	m := testManifest()
	m.Pairs[0].Elements = []manifest.Element{{Name: "big", App: `[data-component="card"]`, Prototype: ".card.big", Class: "card"}}
	got, err := direction.Pairs(context.Background(), r.root, m)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"style.css"}; !slices.Equal(got[0].PrototypeFiles, want) {
		t.Errorf("PrototypeFiles = %v, want %v", got[0].PrototypeFiles, want)
	}
}

func TestPairsUncommittedPrototype(t *testing.T) {
	r := setup(t)
	write(t, filepath.Join(r.proto, "style.css"), ".card {\n  x: y;\n}\n")
	got, err := direction.Pairs(context.Background(), r.root, testManifest())
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Status != direction.StatusAppBehind {
		t.Errorf("status = %s, want app-behind", got[0].Status)
	}
}

func TestPairsSyncFile(t *testing.T) {
	t.Run("empty app_ref is an error", func(t *testing.T) {
		r := setup(t)
		write(t, filepath.Join(r.proto, "design-sync.toml"), "app_repo = \"o/r\"\n")
		if _, err := direction.Pairs(context.Background(), r.root, testManifest()); err == nil {
			t.Error("Pairs error = nil, want error")
		}
	})
	t.Run("sync commit is not design", func(t *testing.T) {
		r := setup(t)
		write(t, filepath.Join(r.proto, "style.css"), ".card {\n  x: y;\n}\n")
		git(t, r.proto, "add", ".")
		git(t, r.proto, "commit", "-qm", "copy app\n\nDesign-Sync: abc")
		got, err := direction.Pairs(context.Background(), r.root, testManifest())
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Status != direction.StatusInSync {
			t.Errorf("status = %s, want in-sync", got[0].Status)
		}
	})
	t.Run("design commit after a sync commit is design", func(t *testing.T) {
		r := setup(t)
		for i, msg := range []string{"copy app\n\nDesign-Sync: abc", "redesign"} {
			write(t, filepath.Join(r.proto, "style.css"), fmt.Sprintf(".card {\n  x: %d;\n}\n", i))
			git(t, r.proto, "add", ".")
			git(t, r.proto, "commit", "-qm", msg)
		}
		got, err := direction.Pairs(context.Background(), r.root, testManifest())
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Status != direction.StatusAppBehind {
			t.Errorf("status = %s, want app-behind", got[0].Status)
		}
	})
	t.Run("app measured from app_ref", func(t *testing.T) {
		r := setup(t)
		first := git(t, r.root, "rev-parse", "HEAD")
		write(t, filepath.Join(r.root, "src", "card.tsx"), "<div data-component=\"card\">\nmore\n")
		git(t, r.root, "add", ".")
		git(t, r.root, "commit", "-qm", "app change")
		write(t, filepath.Join(r.proto, "design-sync.toml"), "app_ref = \""+first+"\"\n")
		got, err := direction.Pairs(context.Background(), r.root, testManifest())
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Status != direction.StatusPrototypeBehind {
			t.Errorf("status = %s, want prototype-behind", got[0].Status)
		}
	})
}

func TestReadSyncFile(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		if _, ok, err := direction.ReadSyncFile(t.TempDir()); ok || err != nil {
			t.Errorf("ReadSyncFile = ok %v, err %v, want false, nil", ok, err)
		}
	})
	t.Run("valid", func(t *testing.T) {
		dir := t.TempDir()
		write(t, filepath.Join(dir, "design-sync.toml"), "app_repo = \"o/r\"\napp_ref = \"abc1234\"\n")
		f, ok, err := direction.ReadSyncFile(dir)
		if err != nil || !ok || f.AppRepo != "o/r" || f.AppRef != "abc1234" {
			t.Errorf("ReadSyncFile = %+v, %v, %v", f, ok, err)
		}
	})
	t.Run("malformed", func(t *testing.T) {
		dir := t.TempDir()
		write(t, filepath.Join(dir, "design-sync.toml"), "app_repo = = \n")
		if _, _, err := direction.ReadSyncFile(dir); err == nil {
			t.Error("ReadSyncFile error = nil, want error")
		}
	})
}

func TestPairsBadRef(t *testing.T) {
	tests := []struct {
		name string
		body string // empty removes the file
	}{
		{"missing", ""},
		{"malformed", "not a sha"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := setup(t)
			refPath := filepath.Join(r.root, "ref")
			if tt.body == "" {
				if err := os.Remove(refPath); err != nil {
					t.Fatal(err)
				}
			} else {
				write(t, refPath, tt.body)
			}
			_, err := direction.Pairs(context.Background(), r.root, testManifest())
			if err == nil || !strings.Contains(err.Error(), refPath) {
				t.Errorf("Pairs() error = %v, want error naming %s", err, refPath)
			}
		})
	}
}
