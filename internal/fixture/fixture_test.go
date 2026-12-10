package fixture_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/O-Marsters-1997/parity/internal/fixture"
)

func TestRun(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "f.json"), []byte(`{"/api/a?x=1":{"n":1}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := fixture.Run(context.Background(), root, "cat f.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := string(f["/api/a?x=1"]); got != `{"n":1}` {
		t.Errorf("body = %s, want {\"n\":1}", got)
	}
}

func TestRun_errors(t *testing.T) {
	for name, cmd := range map[string]string{
		"non-zero exit": "echo boom >&2; exit 3",
		"invalid json":  "echo boom >&2; echo nope",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := fixture.Run(context.Background(), t.TempDir(), cmd)
			if err == nil || !strings.Contains(err.Error(), "boom") {
				t.Errorf("Run error = %v, want one carrying stderr", err)
			}
		})
	}
}
