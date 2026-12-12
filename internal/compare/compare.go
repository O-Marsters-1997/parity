package compare

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/O-Marsters-1997/parity/internal/manifest"
)

type Property string

const (
	PropTop, PropLeft, PropWidth, PropHeight                             Property = "top", "left", "width", "height"
	PropPaddingTop, PropPaddingRight, PropPaddingBottom, PropPaddingLeft Property = "padding-top", "padding-right", "padding-bottom", "padding-left"
	PropMarginTop, PropMarginRight, PropMarginBottom, PropMarginLeft     Property = "margin-top", "margin-right", "margin-bottom", "margin-left"
	PropRowGap, PropColumnGap                                            Property = "row-gap", "column-gap"
	PropFontSize, PropFontWeight, PropLineHeight, PropLetterSpacing      Property = "font-size", "font-weight", "line-height", "letter-spacing"
	PropColor, PropBackground, PropBorderColor                           Property = "color", "background-color", "border-color"
	PropBorderWidth, PropBorderRadius, PropDisplay                       Property = "border-width", "border-radius", "display"
)

type kind int

const (
	kindLength kind = iota
	kindBox
	kindColour
	kindKeyword
)

type measure struct {
	prop Property
	kind kind
}

var measured = []measure{
	{PropTop, kindBox}, {PropLeft, kindBox}, {PropWidth, kindBox}, {PropHeight, kindBox},
	{PropPaddingTop, kindLength}, {PropPaddingRight, kindLength}, {PropPaddingBottom, kindLength}, {PropPaddingLeft, kindLength},
	{PropMarginTop, kindLength}, {PropMarginRight, kindLength}, {PropMarginBottom, kindLength}, {PropMarginLeft, kindLength},
	{PropRowGap, kindLength}, {PropColumnGap, kindLength},
	{PropFontSize, kindLength}, {PropFontWeight, kindLength}, {PropLineHeight, kindLength}, {PropLetterSpacing, kindLength},
	{PropColor, kindColour}, {PropBackground, kindColour}, {PropBorderColor, kindColour},
	{PropBorderWidth, kindLength}, {PropBorderRadius, kindLength}, {PropDisplay, kindKeyword},
}

func MeasuredProps() []Property {
	out := make([]Property, len(measured))
	for i, m := range measured {
		out[i] = m.prop
	}
	return out
}

func kindOf(p Property) kind {
	for _, m := range measured {
		if m.prop == p {
			return m.kind
		}
	}
	return kindLength
}

const (
	LengthTolerance = 0.5 // px
	ColourTolerance = 1.0 // ΔE in OKLab, on colours the page normalised to oklch()
)

type Node struct {
	Found bool
	Tag   string // lower-case tag name; mapped elements of different tags skip box and display
	Props map[Property]string
	Text  string

	Context string
	Rel     *Offset // nil without a mapped ancestor
	Depth   int     // mapped ancestors above this node
	Region  string  // outermost mapped ancestor, or the node's own element when it has none
}

type Offset struct{ Top, Left float64 }

type Candidate struct {
	Selector string // [data-component=…] on the app side, .<class> on the prototype side
	Text     string // trimmed textContent
}

type Snapshot struct {
	Nodes     map[string]Node // keyed by Element.Name
	Instances map[string][]Node
	Unmapped  []Candidate
	Unserved  []string // /api URLs the fixture had no entry for
	Text      string   // document.body.innerText: rendered text only
}

type Mismatch struct {
	Element   string
	State     string
	Width     int
	Property  Property
	App       string
	Prototype string
	Source    string
	Within    string // mapped ancestor whose shift explains a top or left mismatch
	Depth     int    // mapped ancestors above the element
	Region    string
}

type Miss struct {
	Element        string
	Context        string
	App, Prototype int
}

func (m Miss) String() string {
	if m.App == 0 && m.Prototype == 0 {
		return m.Element
	}
	return fmt.Sprintf("%s in %q (app %d, prototype %d)", m.Element, m.Context, m.App, m.Prototype)
}

type Result struct {
	Mismatches        []Mismatch
	Missing           []Miss
	ContextDiffs      []string // leftover instances paired across differently named contexts
	Stale             []manifest.KnownDiff
	UnmappedApp       []string
	UnmappedPrototype []string
	Unserved          []string
	TagGaps           []string // mapped elements whose tags differ, so box and display went uncompared
	TextShare         float64  // Jaccard index of the two pages' word sets; 1 when both are empty
}

const TextShareFloor = 0.5

func Compare(state string, width int, app, prototype Snapshot, known []manifest.KnownDiff) Result {
	res := Result{
		UnmappedApp:       selectors(app.Unmapped),
		UnmappedPrototype: selectors(prototype.Unmapped),
		Unserved:          slices.Concat(app.Unserved, prototype.Unserved),
		TextShare:         textShare(app.Text, prototype.Text),
	}
	names := map[string]bool{}
	for _, s := range []Snapshot{app, prototype} {
		for n := range s.Nodes {
			names[n] = true
		}
	}
	used := map[int]bool{}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		as, ps := instances(app, name), instances(prototype, name)
		if len(as) == 0 || len(ps) == 0 {
			res.Missing = append(res.Missing, Miss{Element: name})
			continue
		}
		contexts := map[string]bool{}
		for _, n := range slices.Concat(as, ps) {
			contexts[n.Context] = true
		}
		ctxs := slices.Sorted(maps.Keys(contexts))
		extraApp, extraProto := map[string][]Node{}, map[string][]Node{}
		for _, ctx := range ctxs {
			ac, pc := inContext(as, ctx), inContext(ps, ctx)
			pairs, ea, ep := pairByPosition(ac, pc)
			for _, pr := range pairs {
				compareNode(&res, used, name, state, width, pr[0], pr[1], known)
			}
			extraApp[ctx], extraProto[ctx] = ea, ep
		}
		for _, x := range ctxs {
			for _, y := range ctxs {
				var keep []Node
				n := 0
				for _, a := range extraApp[x] {
					j := slices.IndexFunc(extraProto[y], func(p Node) bool { return boxesAgree(a, p) })
					if j < 0 {
						keep = append(keep, a)
						continue
					}
					compareNode(&res, used, name, state, width, a, extraProto[y][j], known)
					extraProto[y] = slices.Delete(slices.Clone(extraProto[y]), j, j+1)
					n++
				}
				extraApp[x] = keep
				if n > 0 {
					res.ContextDiffs = append(res.ContextDiffs, fmt.Sprintf("%s app %q, prototype %q (%d)", name, x, y, n))
				}
			}
		}
		for _, ctx := range ctxs {
			if len(extraApp[ctx]) != 0 || len(extraProto[ctx]) != 0 {
				res.Missing = append(res.Missing, Miss{Element: name, Context: ctx, App: len(extraApp[ctx]), Prototype: len(extraProto[ctx])})
			}
		}
	}
	for i, k := range known {
		if !used[i] {
			res.Stale = append(res.Stale, k)
		}
	}
	return res
}

func instances(s Snapshot, name string) []Node {
	if len(s.Instances[name]) > 0 {
		return s.Instances[name]
	}
	if n := s.Nodes[name]; n.Found {
		return []Node{n}
	}
	return nil
}

func inContext(ns []Node, ctx string) []Node {
	return slices.DeleteFunc(slices.Clone(ns), func(n Node) bool { return n.Context != ctx })
}

func pairByPosition(a, b []Node) (pairs [][2]Node, extraA, extraB []Node) {
	usedA, usedB := make([]bool, len(a)), make([]bool, len(b))
	take := func(i, j int) {
		pairs = append(pairs, [2]Node{a[i], b[j]})
		usedA[i], usedB[j] = true, true
	}
	occurrences := func(ns []Node, text string) int {
		return len(slices.DeleteFunc(slices.Clone(ns), func(n Node) bool { return n.Text != text }))
	}
	for i := range a {
		if a[i].Text == "" || occurrences(a, a[i].Text) != 1 {
			continue
		}
		for j := range b {
			if b[j].Text == a[i].Text && occurrences(b, a[i].Text) == 1 {
				take(i, j)
				break
			}
		}
	}
	if allRel(a) && allRel(b) {
		type cand struct {
			i, j int
			d    float64
		}
		var cands []cand
		for i := range a {
			for j := range b {
				if usedA[i] || usedB[j] {
					continue
				}
				d := math.Abs(a[i].Rel.Top-b[j].Rel.Top) + math.Abs(a[i].Rel.Left-b[j].Rel.Left)
				cands = append(cands, cand{i, j, d})
			}
		}
		slices.SortStableFunc(cands, func(x, y cand) int { return cmp.Compare(x.d, y.d) })
		for _, c := range cands {
			if !usedA[c.i] && !usedB[c.j] {
				take(c.i, c.j)
			}
		}
	} else {
		ia := slices.DeleteFunc(byPosition(a), func(i int) bool { return usedA[i] })
		ib := slices.DeleteFunc(byPosition(b), func(j int) bool { return usedB[j] })
		for k := range min(len(ia), len(ib)) {
			take(ia[k], ib[k])
		}
	}
	return pairs, unpaired(a, usedA), unpaired(b, usedB)
}

func boxesAgree(a, p Node) bool {
	return !slices.ContainsFunc(measured, func(m measure) bool {
		return m.kind == kindBox && !equal(m.prop, a.Props[m.prop], p.Props[m.prop])
	})
}

func unpaired(ns []Node, used []bool) []Node {
	var rest []Node
	for i, n := range ns {
		if !used[i] {
			rest = append(rest, n)
		}
	}
	return rest
}

func allRel(ns []Node) bool {
	return !slices.ContainsFunc(ns, func(n Node) bool { return n.Rel == nil })
}

func byPosition(ns []Node) []int {
	idx := make([]int, len(ns))
	for i := range idx {
		idx[i] = i
	}
	pos := func(n Node, p Property) float64 { f, _ := parseLength(n.Props[p]); return f }
	slices.SortStableFunc(idx, func(x, y int) int {
		return cmp.Or(cmp.Compare(pos(ns[x], PropTop), pos(ns[y], PropTop)), cmp.Compare(pos(ns[x], PropLeft), pos(ns[y], PropLeft)))
	})
	return idx
}

func compareNode(res *Result, used map[int]bool, name, state string, width int, a, p Node, known []manifest.KnownDiff) {
	sameTag := a.Tag == "" || p.Tag == "" || a.Tag == p.Tag
	if !sameTag {
		res.TagGaps = append(res.TagGaps, name)
	}
	skipBox := !sameTag || a.Props[PropDisplay] == "inline" || p.Props[PropDisplay] == "inline"
	props := map[Property]bool{}
	for k := range a.Props {
		props[k] = true
	}
	for k := range p.Props {
		props[k] = true
	}
	for _, prop := range slices.Sorted(maps.Keys(props)) {
		if skipBox && kindOf(prop) == kindBox {
			continue
		}
		if !sameTag && prop == PropDisplay {
			continue
		}
		av, pv := a.Props[prop], p.Props[prop]
		if equal(prop, av, pv) {
			continue
		}
		if i := slices.IndexFunc(known, func(k manifest.KnownDiff) bool {
			return k.Element == name && k.Property == string(prop) && (k.State == "" || k.State == state) && k.App == av && k.Prototype == pv
		}); i >= 0 {
			used[i] = true
			continue
		}
		res.Mismatches = append(res.Mismatches, Mismatch{Element: name, State: state, Width: width, Property: prop, App: av, Prototype: pv, Within: within(prop, a, p), Depth: min(a.Depth, p.Depth), Region: cmp.Or(a.Region, p.Region)})
	}
}

func within(prop Property, a, p Node) string {
	if a.Rel == nil || p.Rel == nil {
		return ""
	}
	var da float64
	switch prop {
	case PropTop:
		da = a.Rel.Top - p.Rel.Top
	case PropLeft:
		da = a.Rel.Left - p.Rel.Left
	default:
		return ""
	}
	if math.Abs(da) > LengthTolerance {
		return ""
	}
	return a.Context
}

func textShare(a, b string) float64 {
	wa, wb := words(a), words(b)
	union := len(wa)
	shared := 0
	for w := range wb {
		if wa[w] {
			shared++
		} else {
			union++
		}
	}
	if union == 0 {
		return 1
	}
	return float64(shared) / float64(union)
}

func words(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		out[w] = true
	}
	return out
}

func selectors(cs []Candidate) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Selector)
	}
	return out
}

func equal(prop Property, a, b string) bool {
	if a == b {
		return true
	}
	switch kindOf(prop) {
	case kindColour:
		la, ok1 := parseOKLCH(a)
		lb, ok2 := parseOKLCH(b)
		return ok1 && ok2 && deltaE(la, lb) < ColourTolerance
	case kindKeyword:
		return false
	default:
		fa, ok1 := parseLength(a)
		fb, ok2 := parseLength(b)
		return ok1 && ok2 && math.Abs(fa-fb) <= LengthTolerance
	}
}

func parseLength(s string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(s), "px"), 64)
	return f, err == nil
}

var oklchRE = regexp.MustCompile(`^oklch\(\s*([\d.]+)(%?)\s+([\d.]+)\s+([\d.]+)(?:deg)?\s*(?:/[^)]*)?\)$`)

type lab struct{ l, a, b float64 }

func parseOKLCH(s string) (lab, bool) {
	m := oklchRE.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return lab{}, false
	}
	var v [3]float64
	for i, g := range []string{m[1], m[3], m[4]} {
		f, err := strconv.ParseFloat(g, 64)
		if err != nil {
			return lab{}, false
		}
		v[i] = f
	}
	if m[2] == "%" {
		v[0] /= 100
	}
	h := v[2] * math.Pi / 180
	return lab{v[0], v[1] * math.Cos(h), v[1] * math.Sin(h)}, true
}

func deltaE(a, b lab) float64 {
	dl, da, db := a.l-b.l, a.a-b.a, a.b-b.b
	return 100 * math.Sqrt(dl*dl+da*da+db*db)
}
