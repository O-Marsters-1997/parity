package manifest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/parity/internal/manifest"
)

func write(t *testing.T, body string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "design"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "design", "manifest.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestLoad(t *testing.T) {
	m, err := manifest.Load(write(t, `
[[pair]]
id = "home"
[[pair.element]]
name = "rail"
[[pair.known]]
element = "rail"
`))
	if err != nil {
		t.Fatal(err)
	}
	want := manifest.Settings{Prototype: "design/prototype", Ref: "design/prototype-ref", Widths: []int{1440, 390}}
	if diff := cmp.Diff(want, m.Parity); diff != "" {
		t.Errorf("Load settings (-want +got):\n%s", diff)
	}
}

func TestLoad_ignoresRemovedTokensCommand(t *testing.T) {
	if _, err := manifest.Load(write(t, "[parity]\ntokens_command = \"echo hi\"\n")); err != nil {
		t.Fatal(err)
	}
}

func TestLoad_errors(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"duplicate pair", "[[pair]]\nid='a'\n[[pair]]\nid='a'\n", `pair "a"`},
		{"duplicate element", "[[pair]]\nid='a'\n[[pair.element]]\nname='x'\n[[pair.element]]\nname='x'\n", `pair "a"`},
		{"unknown step", "[[pair]]\nid='a'\n[[pair.state]]\nname='s'\n[[pair.state.app.steps]]\nkind='tap'\n", `pair "a"`},
		{"bad required", "[parity]\nrequired=['btn']\n", `parity.required: "btn"`},
		{"compound required", "[parity]\nrequired=['.a.b']\n", `parity.required: ".a.b"`},
		{"empty required", "[parity]\nrequired=['']\n", `parity.required: ""`},
		{"bad pair required", "[[pair]]\nid='a'\nrequired=['slots']\n", `pair "a": required: "slots"`},
		{"unknown known element", "[[pair]]\nid='a'\n[[pair.known]]\nelement='ghost'\n", `pair "a"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := manifest.Load(write(t, tt.body))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Load error = %v, want it to name %s", err, tt.want)
			}
		})
	}
	t.Run("missing file", func(t *testing.T) {
		if _, err := manifest.Load(t.TempDir()); err == nil {
			t.Error("Load of missing file succeeded")
		}
	})
}

func TestLoad_required(t *testing.T) {
	m, err := manifest.Load(write(t, "[parity]\nrequired=['.btn','.kpi-card']\n"))
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]string{".btn", ".kpi-card"}, m.Parity.Required); diff != "" {
		t.Errorf("Required (-want +got):\n%s", diff)
	}
	m, err = manifest.Load(write(t, "[[pair]]\nid='a'\nrequired=['.slots']\n"))
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]string{".slots"}, m.Pairs[0].Required); diff != "" {
		t.Errorf("pair Required (-want +got):\n%s", diff)
	}
}

func TestLoad_variants(t *testing.T) {
	m, err := manifest.Load(write(t, `
[[pair]]
id = "home"
[[pair.element]]
name = "btn"
prototype = ".btn"
app = '[data-component="button"]'
variants = { primary = ".btn-primary" }
flags = { small = ".btn-sm" }
[[pair.known]]
element = "btn[primary]"
`))
	if err != nil {
		t.Fatal(err)
	}
	var got []manifest.Element
	for _, e := range m.Pairs[0].Elements {
		e.Variants, e.Flags = nil, nil
		got = append(got, e)
	}
	want := []manifest.Element{
		{Name: "btn", Prototype: ".btn", App: `[data-component="button"]`},
		{Name: "btn[primary]", Prototype: ".btn.btn-primary", App: `[data-component="button"][data-variant="primary"]`, Class: "btn-primary", Parent: "btn"},
		{Name: "btn[small]", Prototype: ".btn.btn-sm", App: `[data-component="button"][data-small="true"]`, Class: "btn-sm", Parent: "btn"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Load elements (-want +got):\n%s", diff)
	}
}

func TestLoad_variantErrors(t *testing.T) {
	const head = "[[pair]]\nid='a'\n[[pair.element]]\nname='btn'\n"
	const sel = "prototype='.btn'\napp='[data-component=\"b\"]'\n"
	tests := []struct{ name, body string }{
		{"no selectors", head + "variants = { x = '.y' }\n"},
		{"bad class", head + sel + "variants = { x = 'y' }\n"},
		{"bad key", head + sel + "variants = { 'x\"]' = '.y' }\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := manifest.Load(write(t, tt.body)); err == nil {
				t.Error("Load() error = nil, want error")
			}
		})
	}
}

func TestLoad_globalElements(t *testing.T) {
	const head = `
[[parity.element]]
name = "btn"
prototype = ".btn"
app = '[data-component="button"]'
variants = { primary = ".btn-primary" }
[[parity.element]]
name = "chip"
prototype = ".chip"
app = '[data-component="chip"]'
`
	names := func(m manifest.Manifest, pair int) []string {
		var out []string
		for _, e := range m.Pairs[pair].Elements {
			out = append(out, e.Name)
		}
		return out
	}
	m, err := manifest.Load(write(t, head+`
[[pair]]
id = "a"
[[pair]]
id = "b"
[[pair.element]]
name = "btn"
prototype = ".button"
app = '[data-component="button"]'
[[pair.element]]
name = "extra"
prototype = ".extra"
app = '[data-component="extra"]'
[[pair.known]]
element = "chip"
`))
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]string{"btn", "chip", "btn[primary]"}, names(m, 0)); diff != "" {
		t.Errorf("pair a elements (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"btn", "extra", "chip"}, names(m, 1)); diff != "" {
		t.Errorf("pair b elements, override drops global variants (-want +got):\n%s", diff)
	}
	if !m.Pairs[0].Elements[1].Global || m.Pairs[1].Elements[0].Global {
		t.Error("Global flag: want global chip and pair-owned btn")
	}

	if _, err := manifest.Load(write(t, head+"[[parity.element]]\nname = \"chip\"\n")); err == nil {
		t.Error("Load() with duplicate global element: error = nil, want error")
	}
}
