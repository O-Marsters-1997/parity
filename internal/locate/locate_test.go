package locate_test

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/O-Marsters-1997/parity/internal/locate"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

func TestElement(t *testing.T) {
	root := t.TempDir()
	proto := t.TempDir()
	write(t, root, map[string]string{"a.tsx": "<i data-component=\"card\"/>\n"})
	write(t, proto, map[string]string{"s.css": ".card {\n}\n.card-big {\n}\n"})
	tests := []struct {
		name       string
		el         manifest.Element
		app, proto []string
	}{
		{"selector", manifest.Element{App: `[data-component="card"]`, Prototype: ".card"}, []string{"a.tsx:1"}, []string{"s.css:1"}},
		{"variant", manifest.Element{App: `[data-component="card"]`, Prototype: ".card.big", Class: "card-big"}, []string{"a.tsx:1"}, []string{"s.css:3"}},
		{"bare app", manifest.Element{App: "card"}, []string{"a.tsx:1"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, p, err := locate.Element(root, proto, tt.el)
			if err != nil {
				t.Fatal(err)
			}
			if g := lines(t, a, root); !slices.Equal(g, tt.app) {
				t.Errorf("app = %v, want %v", g, tt.app)
			}
			if g := lines(t, p, proto); !slices.Equal(g, tt.proto) {
				t.Errorf("proto = %v, want %v", g, tt.proto)
			}
		})
	}
}

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func lines(t *testing.T, locs []locate.Location, root string) []string {
	t.Helper()
	var out []string
	for _, l := range locs {
		rel, err := filepath.Rel(root, l.File)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, rel+":"+strconv.Itoa(l.Line))
	}
	return out
}

func TestComponent(t *testing.T) {
	tests := []struct {
		selector string
		want     string
		ok       bool
	}{
		{`[data-component="card"]`, "card", true},
		{`.card`, "", false},
		{``, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.selector, func(t *testing.T) {
			got, ok := locate.Component(tt.selector)
			if got != tt.want || ok != tt.ok {
				t.Errorf("Component(%q) = %q, %v, want %q, %v", tt.selector, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestMissingRoot(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	if _, err := locate.App(missing, "x"); err == nil {
		t.Error("App(missing root) = nil error, want error")
	}
	if _, err := locate.Prototype(missing, "x"); err == nil {
		t.Error("Prototype(missing root) = nil error, want error")
	}
}

func TestApp(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"a.tsx":              "x\n<div data-component=\"card\">\n",
		"b/c.tsx":            "<i data-component=\"card\"/>\n<i data-component=\"card-big\"/>\n<b data-component=\"card\"/>\n",
		"node_modules/n.tsx": "<i data-component=\"card\"/>\n",
		"dist/d.js":          "data-component=\"card\"\n",
		".git/g":             "data-component=\"card\"\n",
		"only.tsx":           "data-component=\"solo\"\n",
	})
	linked := t.TempDir()
	write(t, linked, map[string]string{"p.html": "data-component=\"card\"\n"})
	if err := os.Symlink(linked, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, component string
		want            []string
	}{
		{"zero", "missing", nil},
		{"one", "solo", []string{"only.tsx:1"}},
		{"several", "card", []string{"a.tsx:2", "b/c.tsx:1", "b/c.tsx:3"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := locate.App(root, tt.component)
			if err != nil {
				t.Fatal(err)
			}
			if g := lines(t, got, root); !slices.Equal(g, tt.want) {
				t.Errorf("App(%q) = %v, want %v", tt.component, g, tt.want)
			}
		})
	}
}

func TestPrototype(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"s.css":   ".card {\n  color: red;\n}\n.card-big {\n}\n.wrap .card:hover,\n.other {\n}\n.card.on {\n}\n.card { color: red }\n",
		"t/u.css": ".solo {\n}\n",
		"t/v.txt": ".solo {\n",
	})
	tests := []struct {
		name, class string
		want        []string
	}{
		{"zero", "missing", nil},
		{"one", "solo", []string{"t/u.css:1"}},
		{"several", "card", []string{"s.css:1", "s.css:6", "s.css:9", "s.css:11"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := locate.Prototype(dir, tt.class)
			if err != nil {
				t.Fatal(err)
			}
			if g := lines(t, got, dir); !slices.Equal(g, tt.want) {
				t.Errorf("Prototype(%q) = %v, want %v", tt.class, g, tt.want)
			}
		})
	}
	t.Run("symlinked dir", func(t *testing.T) {
		link := filepath.Join(t.TempDir(), "prototype")
		if err := os.Symlink(dir, link); err != nil {
			t.Fatal(err)
		}
		got, err := locate.Prototype(link, "solo")
		if err != nil {
			t.Fatal(err)
		}
		if g := lines(t, got, link); !slices.Equal(g, []string{"t/u.css:1"}) {
			t.Errorf("Prototype(link, solo) = %v, want [t/u.css:1]", g)
		}
	})
}
