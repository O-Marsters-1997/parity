package tokens

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/O-Marsters-1997/parity/internal/manifest"
)

type Change struct {
	Token string
	Old   string // empty when added
	New   string // empty when removed
}

var property = regexp.MustCompile(`(--[\w-]+)\s*:\s*([^;}]*)`)

func Write(ctx context.Context, root string, s manifest.Settings) ([]Change, error) {
	if s.TokensCommand == "" {
		return nil, errors.New("tokens_command is not set in design/manifest.toml")
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "sh", "-c", s.TokensCommand)
	cmd.Dir = root
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("run tokens command %q: %w: %s", s.TokensCommand, err, strings.TrimSpace(stderr.String()))
	}
	path := filepath.Join(root, s.Prototype, "tokens.css")
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, stdout.Bytes(), 0o644); err != nil {
		return nil, fmt.Errorf("write %s: %w", path, err)
	}
	return diff(parse(old), parse(stdout.Bytes())), nil
}

func parse(css []byte) map[string]string {
	m := map[string]string{}
	for _, sub := range property.FindAllSubmatch(css, -1) {
		m[string(sub[1])] = strings.TrimSpace(string(sub[2]))
	}
	return m
}

func diff(old, cur map[string]string) []Change {
	var changes []Change
	for k, v := range cur {
		if o, ok := old[k]; !ok || o != v {
			changes = append(changes, Change{k, old[k], v})
		}
	}
	for k, o := range old {
		if _, ok := cur[k]; !ok {
			changes = append(changes, Change{k, o, ""})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Token < changes[j].Token })
	return changes
}
