// Package baseline turns a check run into baseline lines and judges a run against an earlier baseline.
package baseline

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
)

type Verdict string

const (
	VerdictPass      Verdict = "pass"
	VerdictProgress  Verdict = "progress"
	VerdictStalled   Verdict = "stalled"
	VerdictRegressed Verdict = "regressed"
)

type Class string

const (
	ClassMismatch Class = "mismatch"
	ClassMissing  Class = "missing"
	ClassContext  Class = "context"
	ClassUnmapped Class = "unmapped"
	ClassUnserved Class = "unserved"
	ClassNotice   Class = "notice"
)

const EveryState = "every state"

// Line is one difference in a pair. MissingUnits is how many elements a
// missing line stands for; the JSON key stays "prototype" so older baseline
// files load.
type Line struct {
	Class    Class  `json:"class"`
	Element  string `json:"element"`
	Property string `json:"property,omitempty"`
	Context  string `json:"context,omitempty"`
	Value    string `json:"value,omitempty"`

	Instance     string `json:"instance,omitempty"`
	MissingUnits int    `json:"prototype,omitempty"`
}

type Site struct {
	Element string `json:"element"`
	Context string `json:"context"`
}

type PairBaseline struct {
	Lines    []Line `json:"lines"`
	Causes   int    `json:"causes"`
	Measured []Site `json:"measured,omitempty"`
}

type Baseline struct {
	Version         string                  `json:"version"`
	PrototypeCommit string                  `json:"prototype_commit,omitempty"`
	Env             string                  `json:"env,omitempty"`
	Pairs           map[string]PairBaseline `json:"pairs"`
}

// Cell is one state at one width within a pair.
type Cell struct {
	State string
	Width int
}

func (c Cell) String() string { return fmt.Sprintf("%s@%d", c.State, c.Width) }

// NewPair sorts lines and counts a repeated unmapped line once.
func NewPair(lines []Line, causes int) PairBaseline {
	lines = slices.Clone(lines)
	slices.SortFunc(lines, compareLine)
	lines = slices.CompactFunc(lines, func(a, b Line) bool { return a == b && (a.Class == ClassUnmapped || a.Class == ClassNotice) })
	return PairBaseline{Lines: lines, Causes: causes}
}

func compareLine(a, b Line) int {
	return cmp.Or(cmp.Compare(a.Class, b.Class), cmp.Compare(a.Element, b.Element), cmp.Compare(a.Property, b.Property), cmp.Compare(a.Context, b.Context), cmp.Compare(a.Value, b.Value), cmp.Compare(a.Instance, b.Instance), cmp.Compare(a.MissingUnits, b.MissingUnits))
}

func Read(path string) (Baseline, error) {
	var b Baseline
	data, err := os.ReadFile(path)
	if err != nil {
		return b, fmt.Errorf("read baseline: %w", err)
	}
	if err := json.Unmarshal(data, &b); err != nil {
		return b, fmt.Errorf("parse baseline %s: %w", path, err)
	}
	return b, nil
}

func Write(path string, b Baseline) error {
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return fmt.Errorf("encode baseline: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write baseline: %w", err)
	}
	return nil
}

// Delta compares one pair's lines before and after. A missing line whose
// element and context now report a mismatch is converted, not new.
type Delta struct {
	Before       int     `json:"lines_before"`
	After        int     `json:"lines_after"`
	CausesBefore int     `json:"causes_before"`
	CausesNow    int     `json:"causes_now"`
	Converted    int     `json:"converted"`
	Added        int     `json:"added"`
	Resolved     int     `json:"resolved"`
	Verdict      Verdict `json:"verdict"`

	NewlyMeasured int `json:"newly_measured,omitempty"`

	AddedLines         []Line `json:"added_lines,omitempty"`
	ResolvedLines      []Line `json:"resolved_lines,omitempty"`
	NewlyMeasuredLines []Line `json:"newly_measured_lines,omitempty"`
}

func (d Delta) String() string {
	s := fmt.Sprintf("lines %d -> %d (%+d), causes %d -> %d, converted %d, added %d, resolved %d",
		d.Before, d.After, d.After-d.Before, d.CausesBefore, d.CausesNow, d.Converted, d.Added, d.Resolved)
	if d.NewlyMeasured > 0 {
		s += fmt.Sprintf(", newly measured %d", d.NewlyMeasured)
	}
	return s
}

// PairStatus is what a run knew about a pair that a baseline does not store.
type PairStatus struct {
	Clean        bool
	DataMismatch bool
}

// Drift is a baseline value that differs from this run's.
type Drift struct{ Old, Now string }

// Judgement is Judge's verdict on a whole run.
type Judgement struct {
	Deltas         map[string]Delta
	NoBaseline     map[string]bool
	Regressed      bool
	VersionDrift   *Drift
	PrototypeDrift *Drift
	EnvDrift       *Drift
}

// Judge compares each pair in status with old. A pair absent from old
// regresses if it failed; a data-mismatch always regresses.
func Judge(old, now Baseline, status map[string]PairStatus) Judgement {
	j := Judgement{Deltas: map[string]Delta{}, NoBaseline: map[string]bool{}}
	if old.Version != now.Version {
		j.VersionDrift = &Drift{old.Version, now.Version}
	}
	if old.PrototypeCommit != "" && now.PrototypeCommit != "" && old.PrototypeCommit != now.PrototypeCommit {
		j.PrototypeDrift = &Drift{old.PrototypeCommit, now.PrototypeCommit}
	}
	if old.Env != "" && now.Env != "" && old.Env != now.Env {
		j.EnvDrift = &Drift{old.Env, now.Env}
	}
	for id, s := range status {
		before, ok := old.Pairs[id]
		if !ok {
			j.NoBaseline[id] = true
			j.Regressed = j.Regressed || !s.Clean
			continue
		}
		d := compareLines(before, now.Pairs[id], s.Clean)
		j.Deltas[id] = d
		j.Regressed = j.Regressed || d.Verdict == VerdictRegressed || s.DataMismatch
	}
	return j
}

func ByRegion(before, after PairBaseline, regionOf func(Line) string) map[string]Delta {
	split := func(p PairBaseline) map[string][]Line {
		out := map[string][]Line{}
		for _, l := range p.Lines {
			if l.Class == ClassNotice {
				continue
			}
			r := regionOf(l)
			out[r] = append(out[r], l)
		}
		return out
	}
	b, a := split(before), split(after)
	out := map[string]Delta{}
	for _, r := range slices.Concat(slices.Collect(maps.Keys(b)), slices.Collect(maps.Keys(a))) {
		out[r] = compareLines(PairBaseline{Lines: b[r]}, PairBaseline{Lines: a[r]}, len(a[r]) == 0)
	}
	return out
}

func changedValue(l Line, before []Line) bool {
	return l.Value != "" && slices.ContainsFunc(before, func(b Line) bool {
		return b.Class == ClassMismatch && b.Element == l.Element && b.Context == l.Context && b.Property == l.Property && b.Value != "" && b.Value != l.Value
	})
}

func (l Line) units() int { return max(1, l.MissingUnits) }

func compareLines(before, after PairBaseline, clean bool) Delta {
	d := Delta{
		Before: len(before.Lines), After: len(after.Lines),
		CausesBefore: before.Causes, CausesNow: after.Causes,
	}
	type site struct{ element, context string }
	missingUnits := map[site]int{}
	seenBefore := map[site]bool{}
	for _, m := range before.Measured {
		seenBefore[site{m.Element, m.Context}] = true
	}
	noMeasuredRecord := len(before.Measured) == 0
	mismatchBefore, mismatchAfter := map[site]int{}, map[site]int{}
	missingBefore := map[string]bool{}
	for _, l := range before.Lines {
		s := site{l.Element, l.Context}
		seenBefore[s] = true
		switch l.Class {
		case ClassMissing:
			missingUnits[s] += l.units()
			missingBefore[l.Element] = true
		case ClassMismatch:
			mismatchBefore[s]++
		case ClassContext, ClassUnmapped, ClassUnserved, ClassNotice:
		}
	}
	for _, l := range after.Lines {
		if l.Class == ClassMismatch {
			mismatchAfter[site{l.Element, l.Context}]++
		}
	}
	converted := map[site]int{}
	for s, units := range missingUnits {
		converted[s] = min(units, max(0, mismatchAfter[s]-mismatchBefore[s]))
		d.Converted += converted[s]
	}
	count := func(ls []Line) map[Line]int {
		m := map[Line]int{}
		for _, l := range ls {
			if l.Class == ClassNotice {
				continue
			}
			l.Instance = ""
			if l.Class == ClassMissing {
				units := l.units()
				l.MissingUnits = 0
				m[l] += units
				continue
			}
			m[l]++
		}
		return m
	}
	was, now := count(before.Lines), map[Line]int{}
	for l, n := range count(after.Lines) {
		if bare := (Line{Class: l.Class, Element: l.Element, Property: l.Property, Context: l.Context}); l.Value != "" && was[l] == 0 && was[bare] > 0 {
			l = bare
		}
		now[l] += n
	}
	added, resolved := map[site][]Line{}, map[site][]Line{}
	regression := false
	for l, n := range now {
		s := site{l.Element, l.Context}
		if l.Class == ClassMismatch && !noMeasuredRecord && !seenBefore[s] {
			for range n {
				d.NewlyMeasuredLines = append(d.NewlyMeasuredLines, l)
			}
		} else if l.Class == ClassMismatch {
			for range max(0, n-was[l]) {
				added[s] = append(added[s], l)
			}
			if n > was[l] && (missingUnits[s] == 0 || changedValue(l, before.Lines)) {
				regression = true
			}
		} else if l.Class == ClassMissing && l.Context == EveryState && missingBefore[l.Element] {
			continue
		} else if n > was[l] {
			for range n - was[l] {
				d.AddedLines = append(d.AddedLines, l)
			}
			regression = true
		}
	}
	for l, n := range was {
		if l.Class == ClassMissing {
			s := site{l.Element, l.Context}
			for range max(0, n-now[l]) {
				resolved[s] = append(resolved[s], l)
			}
		} else {
			for range max(0, n-now[l]) {
				d.ResolvedLines = append(d.ResolvedLines, l)
			}
		}
	}
	convertedWithExtra := false
	for s, ls := range added {
		slices.SortFunc(ls, compareLine)
		d.AddedLines = append(d.AddedLines, ls[:max(0, len(ls)-converted[s])]...)
		convertedWithExtra = convertedWithExtra || missingUnits[s] > 0 && len(ls) > converted[s]
	}
	for s, ls := range resolved {
		d.ResolvedLines = append(d.ResolvedLines, ls[:max(0, len(ls)-converted[s])]...)
	}
	slices.SortFunc(d.AddedLines, compareLine)
	slices.SortFunc(d.ResolvedLines, compareLine)
	slices.SortFunc(d.NewlyMeasuredLines, compareLine)
	d.NewlyMeasured = len(d.NewlyMeasuredLines)
	d.Added, d.Resolved = len(d.AddedLines), len(d.ResolvedLines)
	switch {
	case clean:
		d.Verdict = VerdictPass
	case regression:
		d.Verdict = VerdictRegressed
	case d.After < d.Before || d.CausesNow < d.CausesBefore || d.Resolved > 0 || convertedWithExtra:
		d.Verdict = VerdictProgress
	default:
		d.Verdict = VerdictStalled
	}
	return d
}
