# Go CLI

Built on urfave/cli v3. `cmd/<bin>/main.go` stays thin: it wires flags, logging and
`signal.NotifyContext`, then runs `commands.Router(m, s)` with the Chromium measurer and shooter.
Add commands under `internal/commands`.

The command names and flags are a contract: command-center's `justfile` and the `design-sync`
skills call `parity check|shots|direction|tokens`. `e2e/tests/commands.txtar` pins them.

## Version

`Version`, `Commit` and `Date` in `main` are set by goreleaser ldflags and default to `dev`.
`check` writes `Version` into baselines and warns when it differs from the running binary.

## e2e

Scripts in `e2e/tests/*.txtar` run the binary built with `-tags=e2e`. They cover what needs no
browser. `internal/browser` tests drive real Chromium (`just install-browser`) and CI skips them
until #2; the rest of `internal/` uses a fake `Measurer` and `Shooter`.

## Release

`.goreleaser.yml` builds darwin and linux for amd64 and arm64 and publishes a Homebrew cask.
`release.yml` runs it on a tag and needs the `HOMEBREW_TAP_GITHUB_TOKEN` secret. Check it with
`just release-check`.
