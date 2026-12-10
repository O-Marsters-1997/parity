package check

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func prototypeState(ctx context.Context, dir string) (head string, dirty bool) {
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--show-toplevel", "HEAD").Output()
	if err != nil {
		return "", false
	}
	top, head, ok := strings.Cut(strings.TrimSpace(string(out)), "\n")
	real, err := filepath.EvalSymlinks(dir)
	if !ok || err != nil {
		return "", false
	}
	if top, err = filepath.EvalSymlinks(top); err != nil || top != real {
		return "", false
	}
	out, err = exec.CommandContext(ctx, "git", "-C", dir, "status", "--porcelain").Output()
	return head, err == nil && len(strings.TrimSpace(string(out))) > 0
}

func (r *report) refWarning(ctx context.Context) string {
	p := r.o.Manifest.Parity
	r.protoHead, r.protoDirty = prototypeState(ctx, filepath.Join(r.o.Root, p.Prototype))
	data, err := os.ReadFile(filepath.Join(r.o.Root, p.Ref))
	ref := strings.TrimSpace(string(data))
	if r.protoHead == "" || err != nil || ref == "" || (strings.HasPrefix(r.protoHead, ref) && !r.protoDirty) {
		return ""
	}
	state := r.protoHead
	if r.protoDirty {
		state += " (dirty)"
	}
	return fmt.Sprintf("prototype: at %s, %s names %s", state, p.Ref, ref)
}
