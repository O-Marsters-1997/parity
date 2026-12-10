# Go

Load the `go-idiomatic` skill before editing Go and `go-testing` before editing tests.

## Commands

- `just build`, `just test`, `just test-e2e`, `just lint`, `just fmt`, `just tidy`
- `just lint` runs golangci-lint in Docker at the version pinned in `just/go.just`. Keep it in
  step with `.github/workflows/ci.yml`.

## Layout

- `cmd/<bin>/` holds thin entrypoints, `internal/` holds the packages.
- `e2e/` drives built binaries with testscript. `e2e/tests/*.txtar` are the scripts and run under
  `-tags=e2e`. Every `cmd/*` is built with that tag first.

## Rules

- Tests compare with `cmp.Diff`, never `reflect.DeepEqual`, and never wait with `time.Sleep`.
- Imports are grouped stdlib, third party, then this module.
