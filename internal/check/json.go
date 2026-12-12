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
	Lines    []baseline.Line `json:"lines"`
	Baseline *baseline.Delta `json:"baseline,omitempty"`
}

type Counts struct {
	Mismatches   int `json:"mismatches"`
	Missing      int `json:"missing"`
	Unmapped     int `json:"unmapped"`
	Unserved     int `json:"unserved"`
	DataMismatch int `json:"data_mismatch"`
	Stale        int `json:"stale"`
	ContextDiffs int `json:"context_differs"`
}

func (r *report) writeJSON(w io.Writer, exit int, j *baseline.Judgement) error {
	rep := Report{Exit: exit, Pairs: make([]PairReport, len(r.pairs))}
	for i, s := range r.pairs {
		causes := s.causes()
		described := make([]string, len(causes))
		for j, c := range causes {
			described[j] = describe(c)
		}
		rep.Pairs[i] = PairReport{
			ID:     s.id,
			Failed: s.failed,
			Counts: Counts{
				Mismatches: s.mismatches, Missing: s.missing, Unmapped: s.unmapped,
				Unserved: s.unserved, DataMismatch: s.data, Stale: s.stale,
				ContextDiffs: s.contextDiffs,
			},
			Causes:   described,
			Lines:    s.baseline().Lines,
			Baseline: deltaOf(j, s.id),
		}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}
