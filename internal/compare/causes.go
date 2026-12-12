package compare

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

type Cause struct {
	Offset   bool
	Element  string
	Property Property
	Delta    string
	State    string
	Width    int
	Earliest string
	Members  []int
	Depth    int // fewest mapped ancestors among the cited elements
}

func Group(ms []Mismatch, order []string) []Cause {
	var causes []Cause
	taken := make([]bool, len(ms))

	type cell struct {
		prop  Property
		state string
		width int
	}
	cells := map[cell][]int{}
	for i, m := range ms {
		if _, ok := delta(m); ok && m.Within == "" && (m.Property == PropTop || m.Property == PropLeft) {
			c := cell{m.Property, m.State, m.Width}
			cells[c] = append(cells[c], i)
		}
	}
	for _, c := range slices.SortedFunc(maps.Keys(cells), func(a, b cell) int {
		return cmp.Or(cmp.Compare(a.prop, b.prop), cmp.Compare(a.state, b.state), cmp.Compare(a.width, b.width))
	}) {
		idx := cells[c]
		slices.SortStableFunc(idx, func(a, b int) int {
			da, _ := delta(ms[a])
			db, _ := delta(ms[b])
			return cmp.Compare(da, db)
		})
		for start := 0; start < len(idx); {
			d0, _ := delta(ms[idx[start]])
			end := start + 1
			for end < len(idx) {
				if d, _ := delta(ms[idx[end]]); d-d0 > LengthTolerance {
					break
				}
				end++
			}
			if end-start > 1 {
				members := slices.Clone(idx[start:end])
				for _, i := range members {
					taken[i] = true
				}
				causes = append(causes, newCause(ms, order, members, true))
			}
			start = end
		}
	}

	type rule struct {
		element string
		prop    Property
		source  string
		alone   int
	}
	rules := map[rule][]int{}
	for i, m := range ms {
		if taken[i] || m.Within != "" {
			continue
		}
		r := rule{element: m.Element, prop: m.Property, source: m.Source}
		if m.Source == "" {
			r.alone = i + 1
		}
		rules[r] = append(rules[r], i)
	}
	for _, members := range rules {
		causes = append(causes, newCause(ms, order, members, false))
	}

	slices.SortFunc(causes, func(a, b Cause) int {
		return cmp.Or(
			cmp.Compare(a.Depth, b.Depth),
			cmp.Compare(len(b.Members), len(a.Members)),
			cmp.Compare(a.Members[0], b.Members[0]),
		)
	})
	return causes
}

func newCause(ms []Mismatch, order []string, members []int, offset bool) Cause {
	slices.Sort(members)
	first := ms[members[0]]
	c := Cause{Offset: offset, Element: first.Element, Property: first.Property, State: first.State, Width: first.Width, Members: members, Earliest: first.Element}
	rank := func(name string) int {
		if i := slices.Index(order, name); i >= 0 {
			return i
		}
		return len(order)
	}
	c.Depth = first.Depth
	for _, i := range members {
		c.Depth = min(c.Depth, ms[i].Depth)
		if rank(ms[i].Element) < rank(c.Earliest) {
			c.Earliest = ms[i].Element
		}
	}
	d0 := math.Inf(1)
	for _, i := range members {
		d, ok := delta(ms[i])
		if !ok {
			return c
		}
		d0 = min(d0, d)
	}
	for _, i := range members {
		if d, _ := delta(ms[i]); d-d0 > LengthTolerance {
			return c
		}
	}
	c.Delta = fmt.Sprintf("%+gpx", math.Round(d0*100)/100)
	return c
}

func delta(m Mismatch) (float64, bool) {
	if !strings.HasSuffix(m.App, "px") || !strings.HasSuffix(m.Prototype, "px") {
		return 0, false
	}
	a, ok1 := parseLength(m.App)
	p, ok2 := parseLength(m.Prototype)
	return a - p, ok1 && ok2
}
