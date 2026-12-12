//go:build e2e

package e2e_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"
)

var binDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "e2e-bin-*")
	if err != nil {
		panic(err)
	}
	binDir = dir

	mains, err := filepath.Glob(filepath.Join("..", "cmd", "*"))
	if err != nil {
		panic(err)
	}
	for _, main := range mains {
		build := exec.Command("go", "build", "-tags=e2e", "-o", filepath.Join(dir, filepath.Base(main)), "./"+filepath.ToSlash(filepath.Join("cmd", filepath.Base(main))))
		build.Dir = ".."
		build.Stderr = os.Stderr
		build.Stdout = os.Stderr
		if err := build.Run(); err != nil {
			_ = os.RemoveAll(dir)
			panic("build " + main + ": " + err.Error())
		}
	}

	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func TestScripts(t *testing.T) {
	testscript.Run(t, testscript.Params{
		Dir: "tests",
		Setup: func(env *testscript.Env) error {
			cache, err := os.UserCacheDir()
			if err != nil {
				return err
			}
			link := filepath.Join(env.WorkDir, ".cache")
			if runtime.GOOS == "darwin" {
				link = filepath.Join(env.WorkDir, "Library", "Caches")
			}
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(cache, link); err != nil {
				return err
			}
			env.Vars = append(env.Vars,
				"HOME="+env.WorkDir,
				"XDG_CACHE_HOME="+cache,
				"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
			)
			return nil
		},
	})
}
