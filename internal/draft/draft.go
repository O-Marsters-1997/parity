package draft

import (
	"regexp"
	"slices"
	"strings"

	"github.com/O-Marsters-1997/parity/internal/compare"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

var componentRE = regexp.MustCompile(`data-component="([^"]+)"`)

func Draft(app, prototype []compare.Candidate) []manifest.Element {
	appByText, protoByText := byText(app), byText(prototype)
	var out []manifest.Element
	seen := map[string]bool{}
	for _, a := range app {
		text := strings.TrimSpace(a.Text)
		if text == "" || len(appByText[text]) != 1 || len(protoByText[text]) != 1 {
			continue
		}
		sub := componentRE.FindStringSubmatch(a.Selector)
		if sub == nil || seen[sub[1]] {
			continue
		}
		seen[sub[1]] = true
		out = append(out, manifest.Element{Name: sub[1], Prototype: protoByText[text][0], App: a.Selector})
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
