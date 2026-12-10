package manifest

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

type Manifest struct {
	Parity Settings `toml:"parity"`
	Pairs  []Pair   `toml:"pair"`
}

type Settings struct {
	Prototype     string    `toml:"prototype"`      // default "design/prototype"
	Ref           string    `toml:"ref"`            // default "design/prototype-ref"
	AppURL        string    `toml:"app_url"`        // "http://…" or "file:<path holding the URL>"
	Widths        []int     `toml:"widths"`         // default [1440, 390]
	TokensCommand string    `toml:"tokens_command"` // prints :root custom properties
	Required      []string  `toml:"required"`       // prototype class selectors (".btn") that fail check when unmapped
	Elements      []Element `toml:"element"`        // applied to every pair whose prototype page matches
}

type Pair struct {
	ID        string      `toml:"id"`
	Route     string      `toml:"route"`
	Prototype string      `toml:"prototype"` // page under Settings.Prototype, may carry ?query
	Fixture   string      `toml:"fixture"`   // shell command, run from the repo root
	Required  []string    `toml:"required"`  // added to Settings.Required for this pair only
	Elements  []Element   `toml:"element"`
	States    []State     `toml:"state"`
	Known     []KnownDiff `toml:"known"`
}

type Element struct {
	Name      string `toml:"name"`
	Prototype string `toml:"prototype"`
	App       string `toml:"app"`

	Variants map[string]string `toml:"variants"`
	Flags    map[string]string `toml:"flags"`
	Class    string            `toml:"-"`
	Parent   string            `toml:"-"`
	Global   bool              `toml:"-"`
}

type State struct {
	Name      string `toml:"name"`
	Width     int    `toml:"width"` // 0 means every Settings.Widths entry
	App       Side   `toml:"app"`
	Prototype Side   `toml:"prototype"`
}

type Side struct {
	Query string `toml:"query"`
	Steps []Step `toml:"steps"`
}

type StepKind string

const (
	StepClick        StepKind = "click"
	StepHover        StepKind = "hover"
	StepLocalStorage StepKind = "localStorage"
)

type Step struct {
	Kind     StepKind `toml:"kind"`
	Selector string   `toml:"selector"` // click, hover
	Key      string   `toml:"key"`      // localStorage
	Value    string   `toml:"value"`    // localStorage
}

type KnownDiff struct {
	Element   string `toml:"element"`
	Property  string `toml:"property"`
	State     string `toml:"state"` // empty matches every state
	App       string `toml:"app"`
	Prototype string `toml:"prototype"`
	Reason    string `toml:"reason"`
}

// Load reads design/manifest.toml under root, applies defaults and validates it.
func Load(root string) (Manifest, error) {
	path := filepath.Join(root, "design", "manifest.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("read manifest: %w", err)
	}
	var m Manifest
	if err := toml.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("parse manifest %s: %w", path, err)
	}
	if m.Parity.Prototype == "" {
		m.Parity.Prototype = "design/prototype"
	}
	if m.Parity.Ref == "" {
		m.Parity.Ref = "design/prototype-ref"
	}
	if len(m.Parity.Widths) == 0 {
		m.Parity.Widths = []int{1440, 390}
	}
	if err := m.expandElements(); err != nil {
		return Manifest{}, err
	}
	if err := m.validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

var variantKeyRE = regexp.MustCompile(`^[A-Za-z][\w-]*$`)

func (m *Manifest) expandElements() error {
	globals, err := expandVariants(m.Parity.Elements)
	if err != nil {
		return fmt.Errorf("parity: %w", err)
	}
	seen := map[string]bool{}
	for i := range globals {
		if seen[globals[i].Name] {
			return fmt.Errorf("parity: duplicate element %q", globals[i].Name)
		}
		seen[globals[i].Name] = true
		globals[i].Global = true
	}
	for i := range m.Pairs {
		p := &m.Pairs[i]
		own, err := expandVariants(p.Elements)
		if err != nil {
			return fmt.Errorf("pair %q: %w", p.ID, err)
		}
		names := map[string]bool{}
		for _, e := range own {
			names[e.Name] = true
		}
		p.Elements = own
		for _, g := range globals {
			if !names[g.Name] && !names[g.Parent] {
				p.Elements = append(p.Elements, g)
			}
		}
	}
	return nil
}

func expandVariants(elements []Element) ([]Element, error) {
	out := slices.Clone(elements)
	for _, e := range elements {
		if len(e.Variants)+len(e.Flags) > 0 && (e.Prototype == "" || e.App == "") {
			return nil, fmt.Errorf("element %q has variants but no prototype and app", e.Name)
		}
		groups := []struct {
			set  map[string]string
			attr func(key string) string
		}{
			{e.Variants, func(k string) string { return fmt.Sprintf("[data-variant=%q]", k) }},
			{e.Flags, func(k string) string { return fmt.Sprintf(`[data-%s="true"]`, k) }},
		}
		for _, g := range groups {
			for _, key := range slices.Sorted(maps.Keys(g.set)) {
				class := g.set[key]
				if !variantKeyRE.MatchString(key) {
					return nil, fmt.Errorf("element %q: variant %q is not a plain name", e.Name, key)
				}
				if !classSelectorRE.MatchString(class) {
					return nil, fmt.Errorf("element %q: variant %q: %q is not a class selector like \".btn-primary\"", e.Name, key, class)
				}
				out = append(out, Element{
					Name:      fmt.Sprintf("%s[%s]", e.Name, key),
					Prototype: e.Prototype + class,
					App:       e.App + g.attr(key),
					Class:     strings.TrimPrefix(class, "."),
					Parent:    e.Name,
				})
			}
		}
	}
	return out, nil
}

var classSelectorRE = regexp.MustCompile(`^\.-?[A-Za-z_][\w-]*$`)

func validateRequired(classes []string) error {
	for _, c := range classes {
		if !classSelectorRE.MatchString(c) {
			return fmt.Errorf("required: %q is not a class selector like \".btn\"", c)
		}
	}
	return nil
}

func (m Manifest) validate() error {
	if err := validateRequired(m.Parity.Required); err != nil {
		return fmt.Errorf("parity.%w", err)
	}
	ids := map[string]bool{}
	for _, p := range m.Pairs {
		if ids[p.ID] {
			return fmt.Errorf("pair %q: duplicate pair id", p.ID)
		}
		ids[p.ID] = true
		if err := p.validate(); err != nil {
			return fmt.Errorf("pair %q: %w", p.ID, err)
		}
	}
	return nil
}

func (p Pair) validate() error {
	if err := validateRequired(p.Required); err != nil {
		return err
	}
	elements := map[string]bool{}
	for _, e := range p.Elements {
		if elements[e.Name] {
			return fmt.Errorf("duplicate element %q", e.Name)
		}
		elements[e.Name] = true
	}
	for _, s := range p.States {
		for _, side := range []Side{s.App, s.Prototype} {
			for _, st := range side.Steps {
				switch st.Kind {
				case StepClick, StepHover, StepLocalStorage:
				default:
					return fmt.Errorf("state %q: unknown step kind %q", s.Name, st.Kind)
				}
			}
		}
	}
	for _, k := range p.Known {
		if !elements[k.Element] {
			return fmt.Errorf("known difference names unknown element %q", k.Element)
		}
	}
	return nil
}
