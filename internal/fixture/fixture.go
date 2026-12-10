package fixture

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

type Fixture map[string]json.RawMessage // key: "/api/rail?current=%2F"

// Run executes command through sh from root and parses its stdout as {path: body}.
func Run(ctx context.Context, root, command string) (Fixture, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = root
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("run fixture command %q: %w: %s", command, err, strings.TrimSpace(stderr.String()))
	}
	var f Fixture
	if err := json.Unmarshal(stdout.Bytes(), &f); err != nil {
		return nil, fmt.Errorf("parse fixture output of %q: %w: %s", command, err, strings.TrimSpace(stderr.String()))
	}
	return f, nil
}
