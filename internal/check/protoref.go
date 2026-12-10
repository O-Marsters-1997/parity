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
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return "", false
	}
	head = strings.TrimSpace(string(out))
	out, err = exec.CommandContext(ctx, "git", "-C", dir, "status", "--porcelain").Output()
	return head, err == nil && len(strings.TrimSpace(string(out))) > 0
}

func (r *report) refWarning(ctx context.Context) string {
	p := r.o.Manifest.Parity
	r.protoHead, r.protoDirty = prototypeState(ctx, filepath.Join(r.o.Root, p.Prototype))
	data, err := os.ReadFile(filepath.Join(r.o.Root, p.Ref))
	ref := strings.TrimSpace(string(data))
	if r.protoHead == "" || err != nil || ref == "" || (r.protoHead == ref && !r.protoDirty) {
		return ""
	}
	state := r.protoHead
	if r.protoDirty {
		state += " (dirty)"
	}
	return fmt.Sprintf("prototype: at %s, %s names %s", state, p.Ref, ref)
}
