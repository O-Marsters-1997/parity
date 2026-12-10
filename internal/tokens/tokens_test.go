package tokens_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/O-Marsters-1997/parity/internal/manifest"
	"github.com/O-Marsters-1997/parity/internal/tokens"
)

func setup(t *testing.T, old string) (root, path string) {
	t.Helper()
	root = t.TempDir()
	path = filepath.Join(root, "proto", "tokens.css")
	if old != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, path
}

func TestWrite(t *testing.T) {
	tests := []struct {
		name, old, out string
		want           []tokens.Change
	}{
		{"no previous file", "", ":root{--a:1;--b:2}", []tokens.Change{{Token: "--a", New: "1"}, {Token: "--b", New: "2"}}},
		{"added removed changed", ":root{--a:1;--b:2;--c:3}", ":root{--a:1;--b: 9 ;--d:4}",
			[]tokens.Change{{Token: "--b", Old: "2", New: "9"}, {Token: "--c", Old: "3"}, {Token: "--d", New: "4"}}},
		{"unchanged", ":root{--a:1}", ":root{--a:1}", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, path := setup(t, tt.old)
			got, err := tokens.Write(context.Background(), root, manifest.Settings{Prototype: "proto", TokensCommand: "printf '%s' '" + tt.out + "'"})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("Write changes = %v, want %v", got, tt.want)
			}
			if b, _ := os.ReadFile(path); string(b) != tt.out {
				t.Errorf("tokens.css = %q, want %q", b, tt.out)
			}
		})
	}
}

func TestWrite_errors(t *testing.T) {
	tests := []struct{ name, command, wantMsg string }{
		{"empty setting", "", "tokens_command"},
		{"failing command", "echo boom >&2; exit 1", "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, path := setup(t, ":root{--a:1}")
			_, err := tokens.Write(context.Background(), root, manifest.Settings{Prototype: "proto", TokensCommand: tt.command})
			if err == nil || !strings.Contains(err.Error(), tt.wantMsg) {
				t.Errorf("Write error = %v, want one containing %q", err, tt.wantMsg)
			}
			if b, _ := os.ReadFile(path); string(b) != ":root{--a:1}" {
				t.Errorf("tokens.css = %q, want untouched", b)
			}
		})
	}
}
