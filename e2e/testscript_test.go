//go:build e2e

package e2e_test

import (
	"os"
	"os/exec"
	"path/filepath"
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
			env.Vars = append(env.Vars,
				"HOME="+env.WorkDir,
				"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
			)
			return nil
		},
	})
}
