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
	return baseline.NewPair(s.keys, len(s.causes()))
}

func (r *report) baselineLines() ([]string, error) {
	b := r.snapshot()
	if r.o.WriteBaseline != "" {
		if err := baseline.Write(r.o.WriteBaseline, b); err != nil {
			return nil, err
		}
	}
	if r.old == nil {
		return nil, nil
	}
	status := map[string]baseline.PairStatus{}
	for _, s := range r.pairs {
		status[s.id] = baseline.PairStatus{Clean: !s.failed, DataMismatch: s.data > 0}
	}
	j := baseline.Judge(*r.old, b, status)
	r.regressed = r.regressed || j.Regressed
	r.protoDrift = j.PrototypeDrift != nil
	r.envDrift = j.EnvDrift != nil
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
			s.noBaseline = true
			out = append(out, fmt.Sprintf("%s: no baseline for this pair", s.id))
			continue
		}
		d := j.Deltas[s.id]
		s.delta = &d
		out = append(out, fmt.Sprintf("%s: %s: %s", s.id, d.Verdict, d))
	}
	return out, nil
}
