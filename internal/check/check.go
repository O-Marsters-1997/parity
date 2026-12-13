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
	"slices"
	"strings"
	"time"

	"github.com/O-Marsters-1997/parity/internal/baseline"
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
	AppURL           string
	Summary          bool // print per-pair counts instead of every line
	Version          string
	Env              string // from Chromium.Env; stamped into a written baseline, compared on --baseline
	Baseline         string
	WriteBaseline    string
	FailOnRegression bool
	Repeat           int
	JSON             bool
	Out              io.Writer
}

type page struct {
	pair               manifest.Pair
	fixture            fixture.Fixture
	appPage, protoPage string
	appSel, protoSel   map[string]string
}

func (pg page) targets(st manifest.State, w int) (app, proto browser.Target) {
	app = browser.Target{URL: withQuery(pg.appPage, st.App.Query), Width: w, Fixture: pg.fixture, Steps: st.App.Steps, Selectors: pg.appSel, App: true}
	proto = browser.Target{URL: withQuery(pg.protoPage, st.Prototype.Query), Width: w, Steps: st.Prototype.Steps, Selectors: pg.protoSel}
	return app, proto
}

func prepare(ctx context.Context, o Options) (pages []page, stop func() error, err error) {
	pairs := o.Manifest.Pairs
	if o.Pair != "" {
		pairs = slices.DeleteFunc(slices.Clone(pairs), func(p manifest.Pair) bool { return p.ID != o.Pair })
		if len(pairs) == 0 {
			return nil, nil, fmt.Errorf("no pair %q in manifest", o.Pair)
		}
	}
	appURL := o.Manifest.Parity.AppURL
	if o.AppURL != "" {
		appURL = o.AppURL
	}
	appURL, err = resolveAppURL(o.Root, appURL)
	if err != nil {
		return nil, nil, err
	}
	if err := ping(ctx, appURL); err != nil {
		return nil, nil, fmt.Errorf("start the app: just web-dev (%w)", err)
	}
	protoURL, stop, err := serveDir(filepath.Join(o.Root, o.Manifest.Parity.Prototype))
	if err != nil {
		return nil, nil, err
	}
	pages = make([]page, len(pairs))
	for i, p := range pairs {
		pg := page{
			pair:      p,
			appPage:   strings.TrimRight(appURL, "/") + p.Route,
			protoPage: protoURL + "/" + p.Prototype,
		}
		pg.appSel, pg.protoSel = selectors(p.Elements)
		if p.Fixture != "" {
			if pg.fixture, err = fixture.Run(ctx, o.Root, p.Fixture); err != nil {
				return nil, nil, errors.Join(fmt.Errorf("pair %q: %w", p.ID, err), stop())
			}
		}
		pages[i] = pg
	}
	return pages, stop, nil
}

func Shots(ctx context.Context, o Options) (code int, err error) {
	pages, stop, err := prepare(ctx, o)
	if err != nil {
		return ExitSetup, err
	}
	defer func() { err = errors.Join(err, stop()) }()
	taken := 0
	var overlayErrs error
	for _, pg := range pages {
		p := pg.pair
		dir := filepath.Join(o.Root, "design", "shots", p.ID)
		for st, w := range cells(p, o.Manifest.Parity.Widths, o.Width) {
			if o.State != "" && o.State != st.Name {
				continue
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return ExitSetup, fmt.Errorf("pair %q: %w", p.ID, err)
			}
			base := filepath.Join(dir, fmt.Sprintf("%s-%d-", st.Name, w))
			appT, protoT := pg.targets(st, w)
			if err := o.Shooter.Screenshot(ctx, appT, base+"app.png"); err != nil {
				return ExitSetup, fmt.Errorf("pair %q: screenshot app %s@%d: %w", p.ID, st.Name, w, err)
			}
			if err := o.Shooter.Screenshot(ctx, protoT, base+"prototype.png"); err != nil {
				return ExitSetup, fmt.Errorf("pair %q: screenshot prototype %s@%d: %w", p.ID, st.Name, w, err)
			}
			taken++
			if err := overlay(ctx, o, p, st, w, base, appT, protoT); err != nil {
				overlayErrs = errors.Join(overlayErrs, fmt.Errorf("pair %q: overlay %s@%d: %w", p.ID, st.Name, w, err))
			}
		}
	}
	if taken == 0 {
		return ExitSetup, fmt.Errorf("no shots matched --state %q --width %d", o.State, o.Width)
	}
	if overlayErrs != nil {
		return ExitSetup, overlayErrs
	}
	return ExitPass, nil
}

func overlay(ctx context.Context, o Options, p manifest.Pair, st manifest.State, w int, base string, appT, protoT browser.Target) error {
	app, err := o.Measurer.Measure(ctx, appT)
	if err != nil {
		return fmt.Errorf("measure app: %w", err)
	}
	proto, err := o.Measurer.Measure(ctx, protoT)
	if err != nil {
		return fmt.Errorf("measure prototype: %w", err)
	}
	r := &report{o: o, cur: &pairStats{region: map[string]string{}}}
	names := flaggedNames(r.compare(p, st.Name, w, app, proto))
	return writeOverlay(base+"app.png", base+"prototype.png", base+"overlay.png", flaggedBoxes(app, names), flaggedBoxes(proto, names))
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

func Run(ctx context.Context, o Options) (code int, err error) {
	if o.Repeat < 0 {
		return ExitSetup, errors.New("--repeat must not be negative")
	}
	if o.FailOnRegression && o.Baseline == "" {
		return ExitSetup, errors.New("--fail-on-regression needs --baseline")
	}
	pages, stop, err := prepare(ctx, o)
	if err != nil {
		return ExitSetup, err
	}
	defer func() { err = errors.Join(err, stop()) }()

	r := &report{o: o, seen: map[string]bool{}}
	if w := r.refWarning(ctx); w != "" {
		if _, err := fmt.Fprintln(o.Out, w); err != nil {
			return ExitSetup, fmt.Errorf("write report: %w", err)
		}
	}
	if o.Baseline != "" {
		old, err := baseline.Read(o.Baseline)
		if err != nil {
			return ExitSetup, err
		}
		r.old = &old
	}
	for _, pg := range pages {
		if err := r.pair(ctx, pg); err != nil {
			return ExitSetup, fmt.Errorf("pair %q: %w", pg.pair.ID, err)
		}
	}
	return r.finish()
}

func MeasureDefault(ctx context.Context, o Options) (app, proto compare.Snapshot, err error) {
	if !slices.ContainsFunc(o.Manifest.Pairs, func(p manifest.Pair) bool { return p.ID == o.Pair }) {
		return app, proto, fmt.Errorf("no pair %q in manifest", o.Pair)
	}
	pages, stop, err := prepare(ctx, o)
	if err != nil {
		return app, proto, err
	}
	defer func() { err = errors.Join(err, stop()) }()
	pg := pages[0]
	for st, w := range cells(pg.pair, o.Manifest.Parity.Widths, 0) {
		appT, protoT := pg.targets(st, w)
		if app, err = o.Measurer.Measure(ctx, appT); err != nil {
			return app, proto, fmt.Errorf("measure app: %w", err)
		}
		if proto, err = o.Measurer.Measure(ctx, protoT); err != nil {
			return app, proto, fmt.Errorf("measure prototype: %w", err)
		}
		break
	}
	return app, proto, nil
}

var boxProps = []compare.Property{compare.PropTop, compare.PropLeft, compare.PropWidth, compare.PropHeight}

type report struct {
	o        Options
	failed   bool
	seen     map[string]bool
	data     []string
	warnings []string
	pairs    []*pairStats
	cur      *pairStats
	old      *baseline.Baseline

	protoHead  string
	protoDirty bool
}

type pairStats struct {
	id                                                                           string
	mismatches, missing, unmapped, unserved, data, stale, contextDiffs, unstable int
	elements, props                                                              map[string]int
	order                                                                        []string
	found                                                                        []compare.Mismatch
	keys                                                                         []baseline.Line
	measured                                                                     []baseline.Site
	values                                                                       map[baseline.Line][2]string
	unstableLines                                                                []LineReport
	failed                                                                       bool
	region                                                                       map[string]string
}

func (r *report) pair(ctx context.Context, pg page) error {
	p := pg.pair
	r.cur = &pairStats{id: p.ID, elements: map[string]int{}, props: map[string]int{}, values: map[baseline.Line][2]string{}, region: map[string]string{}}
	for _, e := range p.Elements {
		r.cur.order = append(r.cur.order, e.Name)
	}
	r.pairs = append(r.pairs, r.cur)
	settings := r.o.Manifest.Parity

	runs := 0
	staleCount := map[manifest.KnownDiff]int{}
	absentCount := map[string]int{}
	for st, w := range cells(p, settings.Widths, r.o.Width) {
		appT, protoT := pg.targets(st, w)
		results := make([]compare.Result, max(1, r.o.Repeat))
		for i := range results {
			app, err := r.o.Measurer.Measure(ctx, appT)
			if err != nil {
				return fmt.Errorf("measure app %s@%d: %w", st.Name, w, err)
			}
			proto, err := r.o.Measurer.Measure(ctx, protoT)
			if err != nil {
				return fmt.Errorf("measure prototype %s@%d: %w", st.Name, w, err)
			}
			results[i] = r.compare(p, st.Name, w, app, proto)
		}
		res, unstable := settle(results)
		for _, m := range unstable {
			k := baseline.Line{Class: baseline.ClassMismatch, Element: m.Element, Property: string(m.Property), Context: baseline.Cell{State: m.State, Width: m.Width}.String()}
			r.cur.unstableLines = append(r.cur.unstableLines, LineReport{Line: k, AppValue: m.App, PrototypeValue: m.Prototype})
			r.warn(false, &r.cur.unstable, "unstable %s [%s@%d] %s app %s, prototype %s", m.Element, m.State, m.Width, m.Property, m.App, m.Prototype)
		}
		runs++
		for _, e := range p.Elements {
			r.cur.measured = append(r.cur.measured, baseline.Site{Element: e.Name, Context: baseline.Cell{State: st.Name, Width: w}.String()})
		}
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
			k := baseline.Line{Class: baseline.ClassMismatch, Element: m.Element, Property: string(m.Property), Context: baseline.Cell{State: m.State, Width: m.Width}.String()}
			if _, ok := r.cur.values[k]; !ok {
				r.cur.values[k] = [2]string{m.App, m.Prototype}
			}
			if !slices.Contains(boxProps, m.Property) {
				k.Value = m.App
			}
			r.cur.keys = append(r.cur.keys, k)
		}
		for _, d := range r.differences(p, baseline.Cell{State: st.Name, Width: w}, res) {
			r.cur.keys = append(r.cur.keys, d.line)
			r.warn(d.fails, d.count, "%s", d.text)
		}
		for _, k := range res.Stale {
			staleCount[k]++
		}
		for _, name := range res.Absent {
			absentCount[name]++
		}
	}
	for _, e := range p.Elements {
		if runs > 0 && absentCount[e.Name] == runs {
			r.cur.keys = append(r.cur.keys, baseline.Line{Class: baseline.ClassMissing, Element: e.Name, Context: baseline.EveryState})
			r.warn(true, &r.cur.missing, "missing %s [%s]", e.Name, baseline.EveryState)
		}
	}
	for _, k := range p.Known {
		if runs > 0 && staleCount[k] == runs {
			r.warn(false, &r.cur.stale, "stale known difference %s %s app %s, prototype %s", k.Element, k.Property, k.App, k.Prototype)
		}
	}
	return nil
}

func settle(results []compare.Result) (compare.Result, []compare.Mismatch) {
	res := results[0]
	if len(results) == 1 {
		return res, nil
	}
	seen := map[compare.Mismatch]int{}
	var order []compare.Mismatch
	for _, rr := range results {
		inRun := map[compare.Mismatch]bool{}
		for _, m := range rr.Mismatches {
			if inRun[m] {
				continue
			}
			inRun[m] = true
			if seen[m] == 0 {
				order = append(order, m)
			}
			seen[m]++
		}
	}
	res.Mismatches = slices.DeleteFunc(slices.Clone(res.Mismatches), func(m compare.Mismatch) bool { return seen[m] != len(results) })
	return res, slices.DeleteFunc(order, func(m compare.Mismatch) bool { return seen[m] == len(results) })
}

type difference struct {
	line  baseline.Line
	text  string
	fails bool
	count *int
}

func (r *report) differences(p manifest.Pair, cell baseline.Cell, res compare.Result) []difference {
	where := fmt.Sprintf("[%s]", cell)
	c, out := r.cur, []difference(nil)
	for _, m := range res.Missing {
		out = append(out, difference{baseline.Line{Class: baseline.ClassMissing, Element: m.Element, Context: cell.String(), Instance: m.Context, MissingUnits: m.Prototype}, fmt.Sprintf("missing %s %s", m, where), true, &c.missing})
	}
	for _, e := range res.ContextDiffs {
		out = append(out, difference{baseline.Line{Class: baseline.ClassContext, Element: e, Context: cell.String()}, fmt.Sprintf("context differs: %s %s", e, where), true, &c.contextDiffs})
	}
	for _, u := range res.Unserved {
		out = append(out, difference{baseline.Line{Class: baseline.ClassUnserved, Element: u, Context: cell.String()}, fmt.Sprintf("unserved %s %s", u, where), true, &c.unserved})
	}
	for _, name := range res.TagGaps {
		out = append(out, difference{baseline.Line{Class: baseline.ClassNotice, Element: "tag gap " + name}, fmt.Sprintf("tag gap %s: app and prototype tags differ, so box and display were not compared", name), false, &c.unmapped})
	}
	for _, u := range res.UnmappedApp {
		out = append(out, difference{baseline.Line{Class: baseline.ClassUnmapped, Element: "app " + u}, "unmapped app " + u, false, &c.unmapped})
	}
	for _, u := range res.UnmappedPrototype {
		d := difference{baseline.Line{Class: baseline.ClassUnmapped, Element: "prototype " + u}, "unmapped prototype " + u, false, &c.unmapped}
		if slices.Contains(r.o.Manifest.Parity.Required, u) || slices.Contains(p.Required, u) {
			d.text, d.fails = fmt.Sprintf("unmapped required prototype %s %s", u, where), true
		}
		out = append(out, d)
	}
	return out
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
	r.cur.noteRegions(app, proto)
	return compare.Compare(state, width, app, proto, known)
}

func (r *report) mismatch(p manifest.Pair, m compare.Mismatch) error {
	var el manifest.Element
	for _, e := range p.Elements {
		if e.Name == m.Element {
			el = e
		}
	}
	appLocs, protoLocs, err := locate.Element(r.o.Root, filepath.Join(r.o.Root, r.o.Manifest.Parity.Prototype), el)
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

func (s *pairStats) summary(old *baseline.PairBaseline) []string {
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
	if rs := s.regions(old); len(rs) > 0 {
		out = append(out, "  regions: "+formatRegions(rs))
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
	if r.o.WriteBaseline != "" {
		if err := baseline.Write(r.o.WriteBaseline, r.snapshot()); err != nil {
			return ExitSetup, err
		}
	}
	j := r.judge()
	code := r.exit(j)
	render := r.writeText
	if r.o.JSON {
		render = func(w io.Writer, j *baseline.Judgement) error { return r.writeJSON(w, code, j) }
	}
	if err := render(r.o.Out, j); err != nil {
		return ExitSetup, err
	}
	return code, nil
}

func (r *report) exit(j *baseline.Judgement) int {
	if j != nil && j.EnvDrift != nil {
		return ExitSetup
	}
	failed := r.failed
	if r.o.FailOnRegression {
		failed = j != nil && j.Regressed
	}
	if failed {
		return ExitMismatch
	}
	return ExitPass
}

func (r *report) writeText(w io.Writer, j *baseline.Judgement) error {
	var out []string
	if r.o.Summary {
		for _, s := range r.pairs {
			out = append(out, s.summary(r.oldPair(s.id))...)
		}
	} else {
		out = slices.Clone(r.data)
		for _, s := range r.pairs {
			out = append(out, s.lines()...)
		}
		out = append(out, r.warnings...)
	}
	for _, l := range slices.Concat(out, r.verdictLines(j)) {
		if _, err := fmt.Fprintln(w, l); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	return nil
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
