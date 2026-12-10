package direction

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/O-Marsters-1997/parity/internal/locate"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

type Status string

const (
	StatusInSync          Status = "in-sync"
	StatusAppBehind       Status = "app-behind"
	StatusPrototypeBehind Status = "prototype-behind"
	StatusBoth            Status = "both"
)

type Report struct {
	Pair           string
	Status         Status
	AppFiles       []string
	PrototypeFiles []string
}

var shaRe = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

func Pairs(ctx context.Context, root string, m manifest.Manifest) ([]Report, error) {
	refPath := filepath.Join(root, m.Parity.Ref)
	data, err := os.ReadFile(refPath)
	if err != nil {
		return nil, fmt.Errorf("read ref %s: %w", refPath, err)
	}
	sha := strings.TrimSpace(string(data))
	if !shaRe.MatchString(sha) {
		return nil, fmt.Errorf("parse ref %s: %q is not a commit SHA", refPath, sha)
	}
	protoDir := filepath.Join(root, m.Parity.Prototype)
	sf, hasSync, err := ReadSyncFile(protoDir)
	if err != nil {
		return nil, err
	}
	if hasSync && sf.AppRef == "" {
		return nil, fmt.Errorf("parse sync file in %s: app_ref is empty", protoDir)
	}
	appBase := sf.AppRef
	if !hasSync {
		appBase, err = git(ctx, root, "log", "-1", "--format=%H", "--", m.Parity.Ref)
		if err != nil {
			return nil, err
		}
		if appBase = strings.TrimSpace(appBase); appBase == "" {
			return nil, fmt.Errorf("find ref %s: no commit in the app repo", refPath)
		}
	}
	appChanged, err := changed(ctx, root, appBase)
	if err != nil {
		return nil, err
	}
	protoFiles, err := protoChanged(ctx, protoDir, sha)
	if err != nil {
		return nil, err
	}

	var reports []Report
	for _, p := range m.Pairs {
		var appHits, protoHits []string
		if page, _, _ := strings.Cut(p.Prototype, "?"); page != "" {
			protoHits = append(protoHits, filepath.Clean(page))
		}
		for _, e := range p.Elements {
			if e.App != "" {
				locs, err := locate.App(root, e.App)
				if err != nil {
					return nil, fmt.Errorf("pair %q element %q: %w", p.ID, e.Name, err)
				}
				appHits = append(appHits, rel(root, locs)...)
			}
			if e.Prototype != "" {
				locs, err := locate.Prototype(protoDir, e.Prototype)
				if err != nil {
					return nil, fmt.Errorf("pair %q element %q: %w", p.ID, e.Name, err)
				}
				protoHits = append(protoHits, rel(protoDir, locs)...)
			}
		}
		r := Report{Pair: p.ID, AppFiles: keep(appHits, appChanged), PrototypeFiles: keep(protoHits, protoFiles)}
		switch {
		case len(r.AppFiles) > 0 && len(r.PrototypeFiles) > 0:
			r.Status = StatusBoth
		case len(r.PrototypeFiles) > 0:
			r.Status = StatusAppBehind
		case len(r.AppFiles) > 0:
			r.Status = StatusPrototypeBehind
		default:
			r.Status = StatusInSync
		}
		reports = append(reports, r)
	}
	return reports, nil
}

func rel(root string, locs []locate.Location) []string {
	var out []string
	for _, l := range locs {
		if r, err := filepath.Rel(root, l.File); err == nil {
			out = append(out, r)
		}
	}
	return out
}

func keep(hits []string, changed map[string]bool) []string {
	var out []string
	for _, h := range hits {
		if changed[h] && !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	slices.Sort(out)
	return out
}

func changed(ctx context.Context, dir, base string) (map[string]bool, error) {
	return collect(ctx, dir, [][]string{
		{"diff", "--name-only", "--relative", base},
		{"ls-files", "--others", "--exclude-standard"},
	})
}

func protoChanged(ctx context.Context, dir, base string) (map[string]bool, error) {
	return collect(ctx, dir, [][]string{
		{"log", "--name-only", "--relative", "--format=", "--invert-grep", "--grep=^" + SyncTrailer + ":", base + "..HEAD"},
		{"diff", "--name-only", "--relative", "HEAD"},
		{"ls-files", "--others", "--exclude-standard"},
	})
}

func collect(ctx context.Context, dir string, cmds [][]string) (map[string]bool, error) {
	set := map[string]bool{}
	for _, args := range cmds {
		out, err := git(ctx, dir, args...)
		if err != nil {
			return nil, err
		}
		for _, f := range strings.Split(out, "\n") {
			if f != "" {
				set[filepath.Clean(f)] = true
			}
		}
	}
	return set, nil
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("run git %s in %s: %w: %s", strings.Join(args, " "), dir, err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}
