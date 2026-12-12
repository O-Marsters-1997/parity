package check_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/O-Marsters-1997/parity/internal/browser"
	"github.com/O-Marsters-1997/parity/internal/check"
	"github.com/O-Marsters-1997/parity/internal/compare"
)

type flakyMeasurer struct {
	apps  []compare.Snapshot
	proto compare.Snapshot
	calls int
}

func (f *flakyMeasurer) Measure(_ context.Context, t browser.Target) (compare.Snapshot, error) {
	if !t.App {
		return f.proto, nil
	}
	s := f.apps[min(f.calls, len(f.apps)-1)]
	f.calls++
	return s, nil
}

func TestRun_repeat(t *testing.T) {
	run := func(t *testing.T, repeat int, apps ...compare.Snapshot) (int, string) {
		t.Helper()
		run := homePairRunner(t)
		var out bytes.Buffer
		code, err := run(apps[0], check.Options{Repeat: repeat, Out: &out, Measurer: &flakyMeasurer{apps: apps, proto: protoButton}})
		if err != nil {
			t.Fatal(err)
		}
		return code, out.String()
	}

	t.Run("a mismatch that differs between repeats is unstable and passes", func(t *testing.T) {
		code, out := run(t, 2, button("40px", "20px"), button("41px", "20px"))
		if code != check.ExitPass {
			t.Errorf("Run = %d, want %d\n%s", code, check.ExitPass, out)
		}
		if want := "home: unstable btn [default@800] width app 40px, prototype 30px"; !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	})

	t.Run("a mismatch identical in every repeat still fails", func(t *testing.T) {
		code, _ := run(t, 2, button("40px", "20px"), button("40px", "20px"))
		if code != check.ExitMismatch {
			t.Errorf("Run = %d, want %d", code, check.ExitMismatch)
		}
	})

	t.Run("one repeat reports every mismatch", func(t *testing.T) {
		code, _ := run(t, 1, button("40px", "20px"), button("41px", "20px"))
		if code != check.ExitMismatch {
			t.Errorf("Run = %d, want %d", code, check.ExitMismatch)
		}
	})
}
