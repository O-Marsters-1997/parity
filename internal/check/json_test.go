package check_test

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/O-Marsters-1997/parity/internal/baseline"
	"github.com/O-Marsters-1997/parity/internal/check"
	"github.com/O-Marsters-1997/parity/internal/compare"
)

func TestRun_json(t *testing.T) {
	run := homePairRunner(t)
	home := filepath.Join(t.TempDir(), "home.json")
	if _, err := run(button("40px", "20px"), check.Options{WriteBaseline: home}); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	code, err := run(button("40px", "20px"), check.Options{JSON: true, Baseline: home, Out: &out})
	if err != nil {
		t.Fatal(err)
	}
	var got check.Report
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("decode %q: %v", out.String(), err)
	}

	one := 1
	want := check.Report{Exit: check.ExitMismatch, Pairs: []check.PairReport{{
		ID:       "home",
		Failed:   true,
		Counts:   check.Counts{Mismatches: 1},
		Regions:  []check.RegionReport{{Region: "btn", Before: &one, After: 1, Verdict: baseline.VerdictStalled}},
		Lines:    []check.LineReport{{Line: baseline.Line{Class: baseline.ClassMismatch, Element: "btn", Property: "width", Context: "default@800"}, AppValue: "40px", PrototypeValue: "30px"}},
		Baseline: &baseline.Delta{Before: 1, After: 1, CausesBefore: 1, CausesNow: 1, Verdict: baseline.VerdictStalled},
		Reason:   baseline.ReasonRegressed,
	}}}
	if diff := cmp.Diff(want, got, cmpopts.IgnoreFields(check.PairReport{}, "Causes")); diff != "" {
		t.Errorf("Run JSON report mismatch (-want +got):\n%s", diff)
	}
	if code != check.ExitMismatch || len(got.Pairs) != 1 || len(got.Pairs[0].Causes) != 1 {
		t.Errorf("Run = %d with causes %v, want %d and one cause", code, got.Pairs, check.ExitMismatch)
	}
}

func TestRun_jsonAddedLines(t *testing.T) {
	run := homePairRunner(t)
	clean := filepath.Join(t.TempDir(), "clean.json")
	if _, err := run(button("30px", "20px"), check.Options{WriteBaseline: clean}); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if _, err := run(button("40px", "20px"), check.Options{JSON: true, Baseline: clean, Out: &out}); err != nil {
		t.Fatal(err)
	}
	var got check.Report
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("decode %q: %v", out.String(), err)
	}
	want := []check.LineReport{{
		Line:           baseline.Line{Class: baseline.ClassMismatch, Element: "btn", Property: "width", Context: "default@800"},
		AppValue:       "40px",
		PrototypeValue: "30px",
	}}
	if diff := cmp.Diff(want, got.Pairs[0].Added); diff != "" {
		t.Errorf("Run JSON added (-want +got):\n%s", diff)
	}
}

func TestRun_jsonAddedStyleLine(t *testing.T) {
	run := homePairRunner(t)
	padded := func(padding string) compare.Snapshot {
		s := button("30px", "20px")
		s.Nodes["btn"].Props[compare.PropPaddingTop] = padding
		return s
	}
	old := filepath.Join(t.TempDir(), "old.json")
	if _, err := run(padded("12px"), check.Options{WriteBaseline: old}); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if _, err := run(padded("16px"), check.Options{JSON: true, Baseline: old, Out: &out}); err != nil {
		t.Fatal(err)
	}
	var got check.Report
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("decode %q: %v", out.String(), err)
	}
	pair := got.Pairs[0]
	if pair.Baseline == nil || pair.Baseline.Verdict != baseline.VerdictRegressed || len(pair.Added) != 1 || pair.Added[0].AppValue != "16px" {
		t.Errorf("Run JSON = verdict %v, added %+v, want regressed with one line carrying app value 16px", pair.Baseline, pair.Added)
	}
}

func TestRun_summaryRegions(t *testing.T) {
	run := homePairRunner(t)
	clean := filepath.Join(t.TempDir(), "clean.json")
	if _, err := run(button("30px", "20px"), check.Options{WriteBaseline: clean}); err != nil {
		t.Fatal(err)
	}
	drifted := button("40px", "20px")
	n := drifted.Nodes["btn"]
	n.Region = "panel"
	drifted.Nodes["btn"] = n

	var out bytes.Buffer
	if _, err := run(drifted, check.Options{Summary: true, Baseline: clean, Out: &out}); err != nil {
		t.Fatal(err)
	}
	if want := "  regions: panel 0 -> 1 (regressed)\n"; !strings.Contains(out.String(), want) {
		t.Errorf("Run summary = %q, want it to contain %q", out.String(), want)
	}
}

func TestRun_contextDiffCounts(t *testing.T) {
	run := homePairRunner(t)
	inRail := button("30px", "20px")
	n := inRail.Nodes["btn"]
	n.Context = "rail"
	inRail.Nodes["btn"] = n

	t.Run("json", func(t *testing.T) {
		var out bytes.Buffer
		if _, err := run(inRail, check.Options{JSON: true, Out: &out}); err != nil {
			t.Fatal(err)
		}
		var got check.Report
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("decode %q: %v", out.String(), err)
		}
		if got.Exit != check.ExitMismatch || len(got.Pairs) != 1 {
			t.Fatalf("Run JSON exit = %d with %d pairs, want %d with 1", got.Exit, len(got.Pairs), check.ExitMismatch)
		}
		if diff := cmp.Diff(check.Counts{ContextDiffs: 1}, got.Pairs[0].Counts); diff != "" {
			t.Errorf("Run JSON counts mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("summary", func(t *testing.T) {
		var out bytes.Buffer
		if _, err := run(inRail, check.Options{Summary: true, Out: &out}); err != nil {
			t.Fatal(err)
		}
		const want = "home: 0 mismatches, 0 missing, 0 unmapped, 0 unserved, 0 data-mismatch, 1 context-differs\n"
		if !strings.HasPrefix(out.String(), want) {
			t.Errorf("Run summary = %q, want prefix %q", out.String(), want)
		}
	})
}
