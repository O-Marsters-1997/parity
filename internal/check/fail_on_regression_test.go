package check_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/O-Marsters-1997/parity/internal/baseline"
	"github.com/O-Marsters-1997/parity/internal/check"
	"github.com/O-Marsters-1997/parity/internal/compare"
)

func TestRun_failOnRegression(t *testing.T) {
	run := homePairRunner(t)
	dir := t.TempDir()
	home := filepath.Join(dir, "home.json")
	if _, err := run(button("40px", "20px"), check.Options{WriteBaseline: home}); err != nil {
		t.Fatal(err)
	}
	otherPair := filepath.Join(dir, "other.json")
	if err := baseline.Write(otherPair, baseline.Baseline{Pairs: map[string]baseline.PairBaseline{}}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		app      compare.Snapshot
		baseline string
		failOn   bool
		want     int
	}{
		{"stalled passes the gate", button("40px", "20px"), home, true, check.ExitPass},
		{"clean passes the gate", protoButton, home, true, check.ExitPass},
		{"regressed fails the gate", button("40px", "30px"), home, true, check.ExitMismatch},
		{"pair missing from baseline fails on any mismatch", button("40px", "20px"), otherPair, true, check.ExitMismatch},
		{"without the gate any mismatch fails", button("40px", "20px"), home, false, check.ExitMismatch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := run(tt.app, check.Options{Baseline: tt.baseline, FailOnRegression: tt.failOn})
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Run = %d, want %d", got, tt.want)
			}
		})
	}

	t.Run("a baseline from another environment is a setup error", func(t *testing.T) {
		stamped := filepath.Join(dir, "stamped.json")
		if _, err := run(protoButton, check.Options{WriteBaseline: stamped, Env: "docker:1"}); err != nil {
			t.Fatal(err)
		}
		b, err := baseline.Read(stamped)
		if err != nil || b.Env != "docker:1" {
			t.Fatalf("Read = %+v, %v, want env docker:1", b, err)
		}
		var out strings.Builder
		got, err := run(button("40px", "20px"), check.Options{Baseline: stamped, Env: "native:2", Out: &out})
		if err != nil || got != check.ExitSetup {
			t.Errorf("Run = %d, %v, want %d", got, err, check.ExitSetup)
		}
		if want := "baseline: measured in docker:1, this is native:2; rebaseline"; !strings.Contains(out.String(), want) {
			t.Errorf("output %q lacks %q", out.String(), want)
		}
		got, err = run(button("40px", "20px"), check.Options{Baseline: home, Env: "native:2"})
		if err != nil || got != check.ExitMismatch {
			t.Errorf("unstamped baseline: Run = %d, %v, want %d", got, err, check.ExitMismatch)
		}
	})

	t.Run("gate without a baseline is a setup error", func(t *testing.T) {
		got, err := run(protoButton, check.Options{FailOnRegression: true})
		if got != check.ExitSetup || err == nil {
			t.Errorf("Run = %d, %v, want %d and an error", got, err, check.ExitSetup)
		}
	})
}
