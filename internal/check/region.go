package check

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/O-Marsters-1997/parity/internal/baseline"
	"github.com/O-Marsters-1997/parity/internal/compare"
)

const pageRegion = "(page)"

type RegionReport struct {
	Region  string           `json:"region"`
	Before  *int             `json:"before,omitempty"`
	After   int              `json:"after"`
	Verdict baseline.Verdict `json:"verdict,omitempty"`
}

func (s *pairStats) noteRegions(snaps ...compare.Snapshot) {
	for _, snap := range snaps {
		for name, n := range snap.Nodes {
			if _, ok := s.region[name]; !ok && n.Found {
				s.region[name] = cmp.Or(n.Region, name)
			}
		}
		for name, ns := range snap.Instances {
			if _, ok := s.region[name]; !ok && len(ns) > 0 {
				s.region[name] = cmp.Or(ns[0].Region, name)
			}
		}
	}
}

func (s *pairStats) regionOf(l baseline.Line) string {
	if r, ok := s.region[l.Element]; ok {
		return r
	}
	return pageRegion
}

func (s *pairStats) regions(old *baseline.PairBaseline) []RegionReport {
	now := s.baseline()
	after := map[string]int{}
	for _, l := range now.Lines {
		if l.Class == baseline.ClassNotice {
			continue
		}
		after[s.regionOf(l)]++
	}
	out := []RegionReport{}
	if old == nil {
		for r, n := range after {
			out = append(out, RegionReport{Region: r, After: n})
		}
		slices.SortFunc(out, func(a, b RegionReport) int {
			return cmp.Or(cmp.Compare(b.After, a.After), cmp.Compare(a.Region, b.Region))
		})
		return out
	}
	for r, d := range baseline.ByRegion(*old, now, s.regionOf) {
		out = append(out, RegionReport{Region: r, Before: &d.Before, After: d.After, Verdict: d.Verdict})
	}
	slices.SortFunc(out, func(a, b RegionReport) int {
		return cmp.Or(cmp.Compare(*b.Before, *a.Before), cmp.Compare(b.After, a.After), cmp.Compare(a.Region, b.Region))
	})
	return out
}

func (r *report) oldPair(id string) *baseline.PairBaseline {
	if r.old == nil {
		return nil
	}
	p, ok := r.old.Pairs[id]
	if !ok {
		return nil
	}
	return &p
}

func formatRegions(rs []RegionReport) string {
	parts := make([]string, len(rs))
	for i, r := range rs {
		switch {
		case r.Before == nil:
			parts[i] = fmt.Sprintf("%s %d", r.Region, r.After)
		case r.Verdict == baseline.VerdictRegressed:
			parts[i] = fmt.Sprintf("%s %d -> %d (regressed)", r.Region, *r.Before, r.After)
		default:
			parts[i] = fmt.Sprintf("%s %d -> %d", r.Region, *r.Before, r.After)
		}
	}
	return strings.Join(parts, ", ")
}
