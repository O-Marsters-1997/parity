package check

import (
	"fmt"

	"github.com/O-Marsters-1997/parity/internal/baseline"
)

func (r *report) snapshot() baseline.Baseline {
	b := baseline.Baseline{Version: r.o.Version, PrototypeCommit: r.protoHead, Env: r.o.Env, Pairs: map[string]baseline.PairBaseline{}}
	for _, s := range r.pairs {
		b.Pairs[s.id] = s.baseline()
	}
	return b
}

func (s *pairStats) baseline() baseline.PairBaseline {
	pb := baseline.NewPair(s.keys, len(s.causes()))
	pb.Measured = s.measured
	return pb
}

func (r *report) judge() *baseline.Judgement {
	if r.old == nil {
		return nil
	}
	status := map[string]baseline.PairStatus{}
	for _, s := range r.pairs {
		status[s.id] = baseline.PairStatus{Clean: !s.failed, DataMismatch: s.data > 0}
	}
	j := baseline.Judge(*r.old, r.snapshot(), status)
	return &j
}

func (r *report) verdictLines(j *baseline.Judgement) []string {
	if j == nil {
		return nil
	}
	var out []string
	if d := j.EnvDrift; d != nil {
		out = append(out, fmt.Sprintf("baseline: measured in %s, this is %s; rebaseline", d.Old, d.Now))
	}
	if d := j.VersionDrift; d != nil {
		out = append(out, fmt.Sprintf("baseline: written by parity %s, this is %s; compare with care", d.Old, d.Now))
	}
	if d := j.PrototypeDrift; d != nil {
		out = append(out, fmt.Sprintf("baseline: measured against prototype %s, this is %s; compare with care", d.Old, d.Now))
	}
	for _, s := range r.pairs {
		if j.NoBaseline[s.id] {
			out = append(out, fmt.Sprintf("%s: no baseline for this pair", s.id))
			continue
		}
		d := j.Deltas[s.id]
		out = append(out, fmt.Sprintf("%s: %s: %s", s.id, d.Verdict, d))
	}
	return out
}

func deltaOf(j *baseline.Judgement, id string) *baseline.Delta {
	if j == nil || j.NoBaseline[id] {
		return nil
	}
	d := j.Deltas[id]
	return &d
}
