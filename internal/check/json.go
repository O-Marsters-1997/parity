package check

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/O-Marsters-1997/parity/internal/baseline"
)

type Report struct {
	Exit  int          `json:"exit"`
	Pairs []PairReport `json:"pairs"`
}

type PairReport struct {
	ID       string          `json:"id"`
	Failed   bool            `json:"failed"`
	Counts   Counts          `json:"counts"`
	Causes   []string        `json:"causes"`
	Regions  []RegionReport  `json:"regions"`
	Lines    []LineReport    `json:"lines"`
	Baseline *baseline.Delta `json:"baseline,omitempty"`
	Added    []LineReport    `json:"added,omitempty"`
	Unstable []LineReport    `json:"unstable,omitempty"`
	Reason   baseline.Reason `json:"reason,omitempty"`
}

type LineReport struct {
	baseline.Line
	AppValue       string `json:"app_value,omitempty"`
	PrototypeValue string `json:"prototype_value,omitempty"`
}

func (s *pairStats) added(d *baseline.Delta) []LineReport {
	if d == nil {
		return nil
	}
	return s.withValues(d.AddedLines)
}

func (s *pairStats) withValues(lines []baseline.Line) []LineReport {
	out := make([]LineReport, len(lines))
	for i, l := range lines {
		key := l
		key.Value = ""
		v := s.values[key]
		out[i] = LineReport{Line: l, AppValue: v[0], PrototypeValue: v[1]}
	}
	return out
}

type Counts struct {
	Mismatches   int `json:"mismatches"`
	Missing      int `json:"missing"`
	Unmapped     int `json:"unmapped"`
	Unserved     int `json:"unserved"`
	DataMismatch int `json:"data_mismatch"`
	Stale        int `json:"stale"`
	ContextDiffs int `json:"context_differs"`
	Unstable     int `json:"unstable"`
}

func (r *report) writeJSON(w io.Writer, exit int, j *baseline.Judgement) error {
	rep := Report{Exit: exit, Pairs: make([]PairReport, len(r.pairs))}
	for i, s := range r.pairs {
		causes := s.causes()
		described := make([]string, len(causes))
		for j, c := range causes {
			described[j] = describe(c)
		}
		delta := deltaOf(j, s.id)
		var reason baseline.Reason
		if s.failed {
			noBaseline := j != nil && j.NoBaseline[s.id]
			protoDrift := j != nil && j.PrototypeDrift != nil
			envDrift := j != nil && j.EnvDrift != nil
			reason = baseline.Classify(s.data, s.unserved, noBaseline, delta, protoDrift, envDrift)
		}
		rep.Pairs[i] = PairReport{
			ID:     s.id,
			Failed: s.failed,
			Counts: Counts{
				Mismatches: s.mismatches, Missing: s.missing, Unmapped: s.unmapped,
				Unserved: s.unserved, DataMismatch: s.data, Stale: s.stale,
				ContextDiffs: s.contextDiffs, Unstable: s.unstable,
			},
			Causes:   described,
			Regions:  s.regions(r.oldPair(s.id)),
			Lines:    s.withValues(s.baseline().Lines),
			Baseline: delta,
			Added:    s.added(delta),
			Unstable: s.unstableLines,
			Reason:   reason,
		}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}
