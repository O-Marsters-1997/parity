package check

import (
	"cmp"
	"encoding/json"
	"fmt"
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

const (
	classMismatch = "mismatch"
	classMissing  = "missing"
	classContext  = "context"
	classUnmapped = "unmapped"
	classUnserved = "unserved"
)

type Line struct {
	Class    string `json:"class"`
	Element  string `json:"element"`
	Property string `json:"property,omitempty"`
	Context  string `json:"context,omitempty"`

	Instance  string `json:"instance,omitempty"`
	Prototype int    `json:"prototype,omitempty"`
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

func ReadBaseline(path string) (Baseline, error) {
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

func WriteBaseline(path string, b Baseline) error {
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

func Compare(before, after PairBaseline, clean bool) Delta {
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
		case classMissing:
			missingUnits[s] += max(1, l.Prototype)
		case classMismatch:
			mismatchBefore[s]++
		}
	}
	for _, l := range after.Lines {
		if l.Class == classMismatch {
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
		if l.Class == classMismatch {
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
		if l.Class == classMissing {
			resolved[site{l.Element, l.Context}] += max(1, l.Prototype) * max(0, n-now[l])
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

func (d Delta) String() string {
	return fmt.Sprintf("lines %d -> %d (%+d), causes %d -> %d, converted %d, added %d, resolved %d",
		d.Before, d.After, d.After-d.Before, d.CausesBefore, d.CausesNow, d.Converted, d.Added, d.Resolved)
}

func (r *report) snapshot() Baseline {
	b := Baseline{Version: r.o.Version, PrototypeCommit: r.protoHead, Pairs: map[string]PairBaseline{}}
	for _, s := range r.pairs {
		b.Pairs[s.id] = s.baseline()
	}
	return b
}

func (s *pairStats) baseline() PairBaseline {
	lines := slices.Clone(s.keys)
	for _, m := range s.found {
		lines = append(lines, Line{Class: classMismatch, Element: m.Element, Property: string(m.Property), Context: fmt.Sprintf("%s@%d", m.State, m.Width)})
	}
	slices.SortFunc(lines, func(a, b Line) int {
		return cmp.Or(cmp.Compare(a.Class, b.Class), cmp.Compare(a.Element, b.Element), cmp.Compare(a.Property, b.Property), cmp.Compare(a.Context, b.Context), cmp.Compare(a.Instance, b.Instance))
	})
	lines = slices.CompactFunc(lines, func(a, b Line) bool { return a == b && a.Class == classUnmapped })
	return PairBaseline{Lines: lines, Causes: len(s.causes())}
}

func (r *report) baselineLines() ([]string, error) {
	b := r.snapshot()
	if r.o.WriteBaseline != "" {
		if err := WriteBaseline(r.o.WriteBaseline, b); err != nil {
			return nil, err
		}
	}
	if r.old == nil {
		return nil, nil
	}
	old := *r.old
	var out []string
	if old.Version != b.Version {
		out = append(out, fmt.Sprintf("baseline: written by parity %s, this is %s; compare with care", old.Version, b.Version))
	}
	if old.PrototypeCommit != "" && b.PrototypeCommit != "" && old.PrototypeCommit != b.PrototypeCommit {
		out = append(out, fmt.Sprintf("baseline: measured against prototype %s, this is %s; compare with care", old.PrototypeCommit, b.PrototypeCommit))
	}
	for _, s := range r.pairs {
		before, ok := old.Pairs[s.id]
		if !ok {
			out = append(out, fmt.Sprintf("%s: no baseline for this pair", s.id))
			r.regressed = r.regressed || s.failed
			continue
		}
		d := Compare(before, b.Pairs[s.id], !s.failed)
		s.delta = &d
		r.regressed = r.regressed || d.Verdict == VerdictRegressed || s.data > 0
		out = append(out, fmt.Sprintf("%s: %s: %s", s.id, d.Verdict, d))
	}
	return out, nil
}
