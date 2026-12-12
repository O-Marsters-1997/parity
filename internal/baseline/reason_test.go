package baseline_test

import (
	"testing"

	"github.com/O-Marsters-1997/parity/internal/baseline"
)

func TestClassify(t *testing.T) {
	regressed := &baseline.Delta{Verdict: baseline.VerdictRegressed}
	tests := []struct {
		name       string
		data, uns  int
		noBaseline bool
		delta      *baseline.Delta
		drift      bool
		envDrift   bool
		want       baseline.Reason
	}{
		{"env first", 1, 1, true, regressed, true, true, baseline.ReasonEnvironmentDiffers},
		{"data first", 1, 1, true, regressed, true, false, baseline.ReasonDataMismatch},
		{"unserved", 0, 1, true, regressed, true, false, baseline.ReasonUnserved},
		{"no baseline", 0, 0, true, nil, true, false, baseline.ReasonNoBaseline},
		{"prototype moved", 0, 0, false, regressed, true, false, baseline.ReasonPrototypeMoved},
		{"regressed", 0, 0, false, regressed, false, false, baseline.ReasonRegressed},
		{"failing without baseline flag", 0, 0, false, nil, false, false, baseline.ReasonRegressed},
		{"drift but not regressed", 0, 0, false, &baseline.Delta{}, true, false, baseline.ReasonRegressed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := baseline.Classify(tt.data, tt.uns, tt.noBaseline, tt.delta, tt.drift, tt.envDrift); got != tt.want {
				t.Errorf("Classify(...) = %q, want %q", got, tt.want)
			}
		})
	}
}
