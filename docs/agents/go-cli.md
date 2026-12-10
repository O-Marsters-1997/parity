# Go CLI

Built on urfave/cli v3. `cmd/<bin>/main.go` stays thin: it wires flags, logging and
`signal.NotifyContext`, then runs `commands.Router()`. Add commands under `internal/commands`.

## Version

`Version`, `Commit` and `Date` in `main` are set by goreleaser ldflags and default to `dev`.

## e2e seam

`cmd/<bin>/register_e2e.go` is built only with `-tags=e2e` and imports `e2e/register`, which swaps
package-level variables in `internal/commands` for deterministic ones. Scripts in
`e2e/tests/*.txtar` then run the built binary.

## Release

`.goreleaser.yml` builds darwin and linux for amd64 and arm64 and publishes a Homebrew cask.
`release.yml` runs it on a tag and needs the `HOMEBREW_TAP_GITHUB_TOKEN` secret. Check it with
`just release-check`.
