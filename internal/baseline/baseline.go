// Package baseline turns a check run into baseline lines and judges a run against an earlier baseline.
package baseline

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"slices"

	"github.com/O-Marsters-1997/parity/internal/compare"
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
)

// Line is one difference in a pair. MissingUnits is how many elements a
// missing line stands for; the JSON key stays "prototype" so older baseline
// files load.
type Line struct {
	Class    Class  `json:"class"`
	Element  string `json:"element"`
	Property string `json:"property,omitempty"`
	Context  string `json:"context,omitempty"`

	Instance     string `json:"instance,omitempty"`
	MissingUnits int    `json:"prototype,omitempty"`
}

type PairBaseline struct {
	Lines  []Line `json:"lines"`
	Causes int    `json:"causes"`
}

type Baseline struct {
	Version         string                  `json:"version"`
	PrototypeCommit string                  `json:"prototype_commit,omitempty"`
	Pairs           map[string]PairBaseline `json:"pairs"`
}

// Cell is one state at one width within a pair.
type Cell struct {
	State string
	Width int
}

func (c Cell) String() string { return fmt.Sprintf("%s@%d", c.State, c.Width) }

// Lines is the baseline lines one cell's comparison produced.
func Lines(cell Cell, res compare.Result) []Line {
	var out []Line
	for _, m := range res.Mismatches {
		out = append(out, Line{Class: ClassMismatch, Element: m.Element, Property: string(m.Property), Context: Cell{m.State, m.Width}.String()})
	}
	for _, m := range res.Missing {
		out = append(out, Line{Class: ClassMissing, Element: m.Element, Context: cell.String(), Instance: m.Context, MissingUnits: m.Prototype})
	}
	for _, c := range res.ContextDiffs {
		out = append(out, Line{Class: ClassContext, Element: c, Context: cell.String()})
	}
	for _, u := range res.Unserved {
		out = append(out, Line{Class: ClassUnserved, Element: u, Context: cell.String()})
	}
	for _, name := range res.TagGaps {
		out = append(out, Line{Class: ClassUnmapped, Element: "tag gap " + name})
	}
	for _, u := range res.UnmappedApp {
		out = append(out, Line{Class: ClassUnmapped, Element: "app " + u})
	}
	for _, u := range res.UnmappedPrototype {
		out = append(out, Line{Class: ClassUnmapped, Element: "prototype " + u})
	}
	return out
}

// NewPair sorts lines and counts a repeated unmapped line once.
func NewPair(lines []Line, causes int) PairBaseline {
	lines = slices.Clone(lines)
	slices.SortFunc(lines, func(a, b Line) int {
		return cmp.Or(cmp.Compare(a.Class, b.Class), cmp.Compare(a.Element, b.Element), cmp.Compare(a.Property, b.Property), cmp.Compare(a.Context, b.Context), cmp.Compare(a.Instance, b.Instance))
	})
	lines = slices.CompactFunc(lines, func(a, b Line) bool { return a == b && a.Class == ClassUnmapped })
	return PairBaseline{Lines: lines, Causes: causes}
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
}

func (d Delta) String() string {
	return fmt.Sprintf("lines %d -> %d (%+d), causes %d -> %d, converted %d, added %d, resolved %d",
		d.Before, d.After, d.After-d.Before, d.CausesBefore, d.CausesNow, d.Converted, d.Added, d.Resolved)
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

// withUnits gives every missing line at least one unit; fresh lines leave
// MissingUnits zero when the app side alone has extras.
func withUnits(ls []Line) []Line {
	out := slices.Clone(ls)
	for i := range out {
		if out[i].Class == ClassMissing {
			out[i].MissingUnits = max(1, out[i].MissingUnits)
		}
	}
	return out
}

func compareLines(before, after PairBaseline, clean bool) Delta {
	before.Lines, after.Lines = withUnits(before.Lines), withUnits(after.Lines)
	d := Delta{
		Before: len(before.Lines), After: len(after.Lines),
		CausesBefore: before.Causes, CausesNow: after.Causes,
	}
	type site struct{ element, context string }
	missingUnits := map[site]int{}
	mismatchBefore, mismatchAfter := map[site]int{}, map[site]int{}
	for _, l := range before.Lines {
		s := site{l.Element, l.Context}
		switch l.Class {
		case ClassMissing:
			missingUnits[s] += l.MissingUnits
		case ClassMismatch:
			mismatchBefore[s]++
		case ClassContext, ClassUnmapped, ClassUnserved:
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
			m[l]++
		}
		return m
	}
	was, now := count(before.Lines), count(after.Lines)
	added, resolved := map[site]int{}, map[site]int{}
	regression := false
	for l, n := range now {
		s := site{l.Element, l.Context}
		if l.Class == ClassMismatch {
			added[s] += max(0, n-was[l])
			if n > was[l] && missingUnits[s] == 0 {
				regression = true
			}
		} else if n > was[l] {
			d.Added += n - was[l]
			regression = true
		}
	}
	for l, n := range was {
		if l.Class == ClassMissing {
			resolved[site{l.Element, l.Context}] += l.MissingUnits * max(0, n-now[l])
		} else {
			d.Resolved += max(0, n-now[l])
		}
	}
	newlyMeasured := false
	for s, n := range added {
		d.Added += n - converted[s]
		newlyMeasured = newlyMeasured || missingUnits[s] > 0 && n > converted[s]
	}
	for s, n := range resolved {
		d.Resolved += max(0, n-converted[s])
	}
	switch {
	case clean:
		d.Verdict = VerdictPass
	case regression:
		d.Verdict = VerdictRegressed
	case d.After < d.Before || d.CausesNow < d.CausesBefore || d.Resolved > 0 || newlyMeasured:
		d.Verdict = VerdictProgress
	default:
		d.Verdict = VerdictStalled
	}
	return d
}
