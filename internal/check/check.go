package check

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/O-Marsters-1997/parity/internal/browser"
	"github.com/O-Marsters-1997/parity/internal/compare"
	"github.com/O-Marsters-1997/parity/internal/fixture"
	"github.com/O-Marsters-1997/parity/internal/locate"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

type Shooter interface {
	Screenshot(ctx context.Context, t browser.Target, path string) error
}

type Measurer interface {
	Measure(ctx context.Context, t browser.Target) (compare.Snapshot, error)
}

const (
	ExitPass     = 0
	ExitMismatch = 1 // any mismatch, missing element or unserved URL; with FailOnRegression, a regressed pair
	ExitSetup    = 2 // app not answering at app_url, bad manifest, fixture command failed
)

type Options struct {
	Root             string
	Manifest         manifest.Manifest
	Pair             string
	Width            int
	Measurer         Measurer
	Shooter          Shooter
	State            string
	Summary          bool // print per-pair counts instead of every line
	Version          string
	Baseline         string
	WriteBaseline    string
	FailOnRegression bool
	JSON             bool
	Out              io.Writer
}

var componentRE = regexp.MustCompile(`data-component="([^"]+)"`)

func prepare(ctx context.Context, o Options) (pairs []manifest.Pair, appURL string, fixtures []fixture.Fixture, err error) {
	pairs = o.Manifest.Pairs
	if o.Pair != "" {
		pairs = slices.DeleteFunc(slices.Clone(pairs), func(p manifest.Pair) bool { return p.ID != o.Pair })
		if len(pairs) == 0 {
			return nil, "", nil, fmt.Errorf("no pair %q in manifest", o.Pair)
		}
	}
	if appURL, err = resolveAppURL(o.Root, o.Manifest.Parity.AppURL); err != nil {
		return nil, "", nil, err
	}
	if err := ping(ctx, appURL); err != nil {
		return nil, "", nil, fmt.Errorf("start the app: just web-dev (%w)", err)
	}
	fixtures = make([]fixture.Fixture, len(pairs))
	for i, p := range pairs {
		if p.Fixture == "" {
			continue
		}
		if fixtures[i], err = fixture.Run(ctx, o.Root, p.Fixture); err != nil {
			return nil, "", nil, fmt.Errorf("pair %q: %w", p.ID, err)
		}
	}
	return pairs, appURL, fixtures, nil
}

func Shots(ctx context.Context, o Options) (int, error) {
	pairs, appURL, fixtures, err := prepare(ctx, o)
	if err != nil {
		return ExitSetup, err
	}
	taken := 0
	for i, p := range pairs {
		dir := filepath.Join(o.Root, "design", "shots", p.ID)
		appPage := strings.TrimRight(appURL, "/") + p.Route
		protoPage := "file://" + filepath.Join(o.Root, o.Manifest.Parity.Prototype, p.Prototype)
		for st, w := range cells(p, o.Manifest.Parity.Widths, o.Width) {
			if o.State != "" && o.State != st.Name {
				continue
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return ExitSetup, fmt.Errorf("pair %q: %w", p.ID, err)
			}
			base := filepath.Join(dir, fmt.Sprintf("%s-%d-", st.Name, w))
			if err := o.Shooter.Screenshot(ctx, browser.Target{
				URL: withQuery(appPage, st.App.Query), Width: w, Fixture: fixtures[i], Steps: st.App.Steps, App: true,
			}, base+"app.png"); err != nil {
				return ExitSetup, fmt.Errorf("pair %q: screenshot app %s@%d: %w", p.ID, st.Name, w, err)
			}
			if err := o.Shooter.Screenshot(ctx, browser.Target{
				URL: withQuery(protoPage, st.Prototype.Query), Width: w, Steps: st.Prototype.Steps,
			}, base+"prototype.png"); err != nil {
				return ExitSetup, fmt.Errorf("pair %q: screenshot prototype %s@%d: %w", p.ID, st.Name, w, err)
			}
			taken++
		}
	}
	if taken == 0 {
		return ExitSetup, fmt.Errorf("no shots matched --state %q --width %d", o.State, o.Width)
	}
	return ExitPass, nil
}

func cells(p manifest.Pair, widths []int, only int) iter.Seq2[manifest.State, int] {
	return func(yield func(manifest.State, int) bool) {
		for _, st := range append([]manifest.State{{Name: "default"}}, p.States...) {
			ws := widths
			if st.Width != 0 {
				ws = []int{st.Width}
			}
			for _, w := range ws {
				if only != 0 && only != w {
					continue
				}
				if !yield(st, w) {
					return
				}
			}
		}
	}
}

func Run(ctx context.Context, o Options) (int, error) {
	if o.FailOnRegression && o.Baseline == "" {
		return ExitSetup, errors.New("--fail-on-regression needs --baseline")
	}
	pairs, appURL, fixtures, err := prepare(ctx, o)
	if err != nil {
		return ExitSetup, err
	}

	r := &report{o: o, seen: map[string]bool{}}
	if w := r.refWarning(ctx); w != "" {
		if _, err := fmt.Fprintln(o.Out, w); err != nil {
			return ExitSetup, fmt.Errorf("write report: %w", err)
		}
	}
	if o.Baseline != "" {
		old, err := ReadBaseline(o.Baseline)
		if err != nil {
			return ExitSetup, err
		}
		r.old = &old
	}
	for i, p := range pairs {
		if err := r.pair(ctx, p, appURL, fixtures[i]); err != nil {
			return ExitSetup, fmt.Errorf("pair %q: %w", p.ID, err)
		}
	}
	return r.finish()
}

func MeasureDefault(ctx context.Context, o Options) (app, proto compare.Snapshot, err error) {
	i := slices.IndexFunc(o.Manifest.Pairs, func(p manifest.Pair) bool { return p.ID == o.Pair })
	if i < 0 {
		return app, proto, fmt.Errorf("no pair %q in manifest", o.Pair)
	}
	p := o.Manifest.Pairs[i]
	appURL, err := resolveAppURL(o.Root, o.Manifest.Parity.AppURL)
	if err != nil {
		return app, proto, err
	}
	if err := ping(ctx, appURL); err != nil {
		return app, proto, fmt.Errorf("start the app: just web-dev (%w)", err)
	}
	var fx fixture.Fixture
	if p.Fixture != "" {
		if fx, err = fixture.Run(ctx, o.Root, p.Fixture); err != nil {
			return app, proto, fmt.Errorf("pair %q: %w", p.ID, err)
		}
	}
	appSel, protoSel := selectors(p.Elements)
	w := o.Manifest.Parity.Widths[0]
	app, err = o.Measurer.Measure(ctx, browser.Target{
		URL: strings.TrimRight(appURL, "/") + p.Route, Width: w, Fixture: fx, Selectors: appSel, App: true,
	})
	if err != nil {
		return app, proto, fmt.Errorf("measure app: %w", err)
	}
	proto, err = o.Measurer.Measure(ctx, browser.Target{
		URL: "file://" + filepath.Join(o.Root, o.Manifest.Parity.Prototype, p.Prototype), Width: w, Selectors: protoSel,
	})
	if err != nil {
		return app, proto, fmt.Errorf("measure prototype: %w", err)
	}
	return app, proto, nil
}

type report struct {
	o         Options
	failed    bool
	regressed bool
	seen      map[string]bool
	data      []string
	warnings  []string
	pairs     []*pairStats
	cur       *pairStats
	old       *Baseline

	protoHead  string
	protoDirty bool
}

type pairStats struct {
	id                                                                 string
	mismatches, missing, unmapped, unserved, data, stale, contextDiffs int
	elements, props                                                    map[string]int
	order                                                              []string
	found                                                              []compare.Mismatch
	keys                                                               []Line
	failed                                                             bool
	delta                                                              *Delta
}

func (r *report) pair(ctx context.Context, p manifest.Pair, appURL string, fx fixture.Fixture) error {
	r.cur = &pairStats{id: p.ID, elements: map[string]int{}, props: map[string]int{}}
	for _, e := range p.Elements {
		r.cur.order = append(r.cur.order, e.Name)
	}
	r.pairs = append(r.pairs, r.cur)
	settings := r.o.Manifest.Parity
	appSel, protoSel := selectors(p.Elements)
	protoPage := "file://" + filepath.Join(r.o.Root, settings.Prototype, p.Prototype)
	appPage := strings.TrimRight(appURL, "/") + p.Route

	runs := 0
	staleCount := map[manifest.KnownDiff]int{}
	for st, w := range cells(p, settings.Widths, r.o.Width) {
		app, err := r.o.Measurer.Measure(ctx, browser.Target{
			URL: withQuery(appPage, st.App.Query), Width: w, Fixture: fx, Steps: st.App.Steps, Selectors: appSel, App: true,
		})
		if err != nil {
			return fmt.Errorf("measure app %s@%d: %w", st.Name, w, err)
		}
		proto, err := r.o.Measurer.Measure(ctx, browser.Target{
			URL: withQuery(protoPage, st.Prototype.Query), Width: w, Steps: st.Prototype.Steps, Selectors: protoSel,
		})
		if err != nil {
			return fmt.Errorf("measure prototype %s@%d: %w", st.Name, w, err)
		}
		res := r.compare(p, st.Name, w, app, proto)
		runs++
		where := fmt.Sprintf("[%s@%d]", st.Name, w)
		if res.TextShare < compare.TextShareFloor {
			r.failed, r.cur.failed = true, true
			r.cur.data++
			r.data = append(r.data, fmt.Sprintf("%s: data-mismatch %s app and prototype share %.0f%% of their words, so they render different data",
				p.ID, where, 100*res.TextShare))
		}
		for _, m := range res.Mismatches {
			if err := r.mismatch(p, m); err != nil {
				return err
			}
		}
		for _, m := range res.Missing {
			r.cur.keys = append(r.cur.keys, Line{Class: classMissing, Element: m.Element, Context: fmt.Sprintf("%s@%d", st.Name, w), Instance: m.Context, Prototype: m.Prototype})
			r.warn(true, &r.cur.missing, "missing %s %s", m, where)
		}
		for _, c := range res.ContextDiffs {
			r.cur.keys = append(r.cur.keys, Line{Class: classContext, Element: c, Context: fmt.Sprintf("%s@%d", st.Name, w)})
			r.warn(true, &r.cur.contextDiffs, "context differs: %s %s", c, where)
		}
		for _, u := range res.Unserved {
			r.cur.keys = append(r.cur.keys, Line{Class: classUnserved, Element: u, Context: fmt.Sprintf("%s@%d", st.Name, w)})
			r.warn(true, &r.cur.unserved, "unserved %s %s", u, where)
		}
		for _, name := range res.TagGaps {
			r.cur.keys = append(r.cur.keys, Line{Class: classUnmapped, Element: "tag gap " + name})
			r.warn(false, &r.cur.unmapped, "tag gap %s: app and prototype tags differ, so box and display were not compared", name)
		}
		for _, u := range res.UnmappedApp {
			r.cur.keys = append(r.cur.keys, Line{Class: classUnmapped, Element: "app " + u})
			r.warn(false, &r.cur.unmapped, "unmapped app %s", u)
		}
		for _, u := range res.UnmappedPrototype {
			r.cur.keys = append(r.cur.keys, Line{Class: classUnmapped, Element: "prototype " + u})
			if slices.Contains(settings.Required, u) || slices.Contains(p.Required, u) {
				r.warn(true, &r.cur.unmapped, "unmapped required prototype %s %s", u, where)
				continue
			}
			r.warn(false, &r.cur.unmapped, "unmapped prototype %s", u)
		}
		for _, k := range res.Stale {
			staleCount[k]++
		}
	}
	for _, k := range p.Known {
		if runs > 0 && staleCount[k] == runs {
			r.warn(false, &r.cur.stale, "stale known difference %s %s app %s, prototype %s", k.Element, k.Property, k.App, k.Prototype)
		}
	}
	return nil
}

func selectors(elements []manifest.Element) (app, proto map[string]string) {
	app, proto = map[string]string{}, map[string]string{}
	for _, e := range elements {
		app[e.Name], proto[e.Name] = e.App, e.Prototype
	}
	for _, e := range elements {
		if e.Parent == "" {
			continue
		}
		parent := slices.IndexFunc(elements, func(x manifest.Element) bool { return x.Name == e.Parent })
		if parent < 0 {
			continue
		}
		app[e.Parent] += ":not(" + strings.TrimPrefix(e.App, elements[parent].App) + ")"
		proto[e.Parent] += ":not(" + strings.TrimPrefix(e.Prototype, elements[parent].Prototype) + ")"
	}
	return app, proto
}

func (r *report) compare(p manifest.Pair, state string, width int, app, proto compare.Snapshot) compare.Result {
	known := p.Known
	for _, e := range p.Elements {
		if !e.Global || proto.Nodes[e.Name].Found {
			continue
		}
		delete(app.Nodes, e.Name)
		delete(proto.Nodes, e.Name)
		delete(app.Instances, e.Name)
		delete(proto.Instances, e.Name)
		known = slices.DeleteFunc(slices.Clone(known), func(k manifest.KnownDiff) bool { return k.Element == e.Name })
	}
	return compare.Compare(state, width, app, proto, known)
}

func (r *report) mismatch(p manifest.Pair, m compare.Mismatch) error {
	var el manifest.Element
	for _, e := range p.Elements {
		if e.Name == m.Element {
			el = e
		}
	}
	class := cmp.Or(el.Class, strings.TrimPrefix(el.Prototype, "."))
	protoLocs, err := locate.Prototype(filepath.Join(r.o.Root, r.o.Manifest.Parity.Prototype), class)
	if err != nil {
		return err
	}
	component := el.App
	if sub := componentRE.FindStringSubmatch(el.App); sub != nil {
		component = sub[1]
	}
	appLocs, err := locate.App(r.o.Root, component)
	if err != nil {
		return err
	}
	r.failed, r.cur.failed = true, true
	r.cur.mismatches++
	r.cur.elements[m.Element]++
	r.cur.props[string(m.Property)]++
	m.Source = r.locs(protoLocs) + " | " + r.locs(appLocs)
	r.cur.found = append(r.cur.found, m)
	return nil
}

func (s *pairStats) causes() []compare.Cause {
	return compare.Group(s.found, s.order)
}

func (s *pairStats) lines() []string {
	causeOf := make([]int, len(s.found))
	for id, c := range s.causes() {
		for _, i := range c.Members {
			causeOf[i] = id + 1
		}
	}
	out := make([]string, len(s.found))
	for i, m := range s.found {
		tag := fmt.Sprintf("c%d", causeOf[i])
		if m.Within != "" {
			tag = "consequence of " + m.Within
		}
		out[i] = fmt.Sprintf("%s: %s [%s@%d] %s app %s, prototype %s (%s) [%s]",
			s.id, m.Element, m.State, m.Width, m.Property, m.App, m.Prototype, m.Source, tag)
	}
	return out
}

func describe(c compare.Cause) string {
	noun := "lines"
	if len(c.Members) == 1 {
		noun = "line"
	}
	delta := ""
	if c.Delta != "" {
		delta = " " + c.Delta
	}
	if c.Offset {
		return fmt.Sprintf("%d %s share %s%s in %s@%d (earliest: %s)", len(c.Members), noun, c.Property, delta, c.State, c.Width, c.Earliest)
	}
	return fmt.Sprintf("%d %s of %s %s%s cite one rule (earliest: %s)", len(c.Members), noun, c.Element, c.Property, delta, c.Earliest)
}

func (r *report) locs(ls []locate.Location) string {
	if len(ls) == 0 {
		return "?"
	}
	parts := make([]string, len(ls))
	for i, l := range ls {
		file, err := filepath.Rel(r.o.Root, l.File)
		if err != nil {
			file = l.File
		}
		parts[i] = fmt.Sprintf("%s:%d", file, l.Line)
	}
	return strings.Join(parts, ", ")
}

func (r *report) warn(fails bool, count *int, format string, args ...any) {
	line := r.cur.id + ": " + fmt.Sprintf(format, args...)
	if r.seen[line] {
		return
	}
	r.seen[line] = true
	*count++
	r.failed = r.failed || fails
	r.cur.failed = r.cur.failed || fails
	r.warnings = append(r.warnings, line)
}

func (s *pairStats) summary() []string {
	out := []string{fmt.Sprintf("%s: %d mismatches, %d missing, %d unmapped, %d unserved, %d data-mismatch, %d context-differs",
		s.id, s.mismatches, s.missing, s.unmapped, s.unserved, s.data, s.contextDiffs)}
	for _, c := range []struct {
		label  string
		counts map[string]int
	}{{"elements", s.elements}, {"properties", s.props}} {
		if len(c.counts) == 0 {
			continue
		}
		keys := slices.SortedFunc(maps.Keys(c.counts), func(a, b string) int {
			return cmp.Or(cmp.Compare(c.counts[b], c.counts[a]), cmp.Compare(a, b))
		})
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = fmt.Sprintf("%s %d", k, c.counts[k])
		}
		out = append(out, fmt.Sprintf("  %s: %s", c.label, strings.Join(parts, ", ")))
	}
	if causes := s.causes(); len(causes) > 0 {
		out = append(out, fmt.Sprintf("  causes: %d", len(causes)))
		for i, c := range causes {
			out = append(out, fmt.Sprintf("    c%d: %s", i+1, describe(c)))
		}
	}
	return out
}

func (r *report) finish() (int, error) {
	var lines []string
	for _, s := range r.pairs {
		lines = append(lines, s.lines()...)
	}
	out := slices.Concat(r.data, lines, r.warnings)
	if r.o.Summary {
		out = nil
		for _, s := range r.pairs {
			out = append(out, s.summary()...)
		}
	}
	verdicts, err := r.baselineLines()
	if err != nil {
		return ExitSetup, err
	}
	failed := r.failed
	if r.o.FailOnRegression {
		failed = r.regressed
	}
	code := ExitPass
	if failed {
		code = ExitMismatch
	}
	if r.o.JSON {
		if err := r.writeJSON(code); err != nil {
			return ExitSetup, err
		}
		return code, nil
	}
	out = append(out, verdicts...)
	for _, l := range out {
		if _, err := fmt.Fprintln(r.o.Out, l); err != nil {
			return ExitSetup, fmt.Errorf("write report: %w", err)
		}
	}
	return code, nil
}

func withQuery(base, query string) string {
	query = strings.TrimPrefix(query, "?")
	switch {
	case query == "":
		return base
	case strings.Contains(base, "?"):
		return base + "&" + query
	}
	return base + "?" + query
}

func resolveAppURL(root, appURL string) (string, error) {
	path, ok := strings.CutPrefix(appURL, "file:")
	if !ok {
		return appURL, nil
	}
	data, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		return "", fmt.Errorf("read app_url file: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

func ping(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("get %s: %w", url, err)
	}
	return resp.Body.Close()
}
