package draft

import (
	"slices"
	"strings"

	"github.com/O-Marsters-1997/parity/internal/compare"
	"github.com/O-Marsters-1997/parity/internal/locate"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

func Draft(app, prototype []compare.Candidate) []manifest.Element {
	appByText, protoByText := byText(app), byText(prototype)
	var out []manifest.Element
	seen := map[string]bool{}
	for _, a := range app {
		text := strings.TrimSpace(a.Text)
		if text == "" || len(appByText[text]) != 1 || len(protoByText[text]) != 1 {
			continue
		}
		name, ok := locate.Component(a.Selector)
		if !ok || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, manifest.Element{Name: name, Prototype: protoByText[text][0], App: a.Selector})
	}
	slices.SortFunc(out, func(a, b manifest.Element) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func byText(cs []compare.Candidate) map[string][]string {
	m := map[string][]string{}
	for _, c := range cs {
		t := strings.TrimSpace(c.Text)
		m[t] = append(m[t], c.Selector)
	}
	return m
}
