# parity

*Check that the app still looks like its HTML prototype, and stop it drifting further.*

`parity` loads each page of an HTML design prototype and the matching route of the running app in
headless Chromium, measures the elements a manifest maps between them, and prints every layout,
spacing, type and colour mismatch. It is for teams whose design source is an HTML prototype rather
than Figma. It drives interactive states (clicks, hovers, localStorage) on both sides, runs a
fixture command so the app shows known data, and records a baseline so each run reports whether
things got better or worse.

## What it is for

`parity` measures and reports. It is deterministic: no AI, no API keys, nothing beyond your CI
minutes, and it never edits app code. That makes it two things:

- A CI gate that catches the app drifting from the prototype.
- The worklist when the prototype changes: `direction` says which side is behind, and `check`
  lists what differs.

Turning that worklist into code changes or tickets is the `/design-sync` skill's job, because the
right edit depends on how each app is built. [ADR 0001](docs/adr/0001-deterministic-cli-judgment-in-skill.md)
records that split. [docs/how-parity-works.html](docs/how-parity-works.html) is a one-diagram
overview.

## Installation

```sh
go install github.com/O-Marsters-1997/parity/cmd/parity@latest
```

`parity` needs a Playwright Chromium. Install it once:

```sh
go run github.com/mxschmitt/playwright-go/cmd/playwright@v0.6401.0 install chromium
```

From a clone, `just install-browser` does the same. On a fresh Linux CI runner, add `--with-deps`
before `chromium` to install Chromium's system libraries too.

## Usage

Run it from the root of the app's repo, with the app's dev server running:

```sh
parity check --pair session --summary
```

```text
session: 138 mismatches, 46 missing, 152 unmapped, 0 unserved, 0 data-mismatch, 0 context-differs
```

`check` and `shots` take `--app-url <url>` (or `file:<path>`) to override the manifest's `app_url`, for CI or a local repro against another server:

```sh
parity check --app-url http://127.0.0.1:7790
```

Record a baseline, then compare later runs with it:

```sh
parity check --write-baseline design/parity/session.json
parity check --pair session --summary --baseline design/parity/session.json
```

```text
session: regressed: lines 262 -> 329 (+67), causes 15 -> 26, converted 0, added 82, resolved 15
```

`check` exits 1 on any mismatch, missing element, context difference, unserved URL, data-mismatch or
unmapped `required` class, 2 on a setup error, and 0 otherwise. The baseline verdict is printed and does not change the exit code.

`--write-baseline` stamps the browser environment into the file as `env` (`native:<os>/<chromium version>` or
`docker:<driver version>`). `--baseline` against a file whose `env` differs exits 2, prints
`baseline: measured in <old>, this is <now>; rebaseline`, and gives every failing pair the reason
`environment_differs`. A baseline with no `env` is judged as before.

To gate CI on an app that still has known mismatches, add `--fail-on-regression`. Then `check`
exits 1 only when a pair regressed, a pair shows a data-mismatch, or a pair with no entry in the
baseline has any failing line:

```sh
parity check --baseline design/parity/session.json --fail-on-regression
```

For tools, add `--json`. `check` then prints one JSON object in place of the text report. It holds
the exit code and, for each pair, its counts, causes and lines, plus its verdict when a baseline
was given. A failing pair also carries one `reason`: `data_mismatch`, `unserved`, `no_baseline`,
`prototype_moved` (regressed while the prototype commit changed), `regressed`, or
`environment_differs` (the baseline's `env` differs from this run's). Passing pairs carry none. A `context differs` line counts under `context_differs`, never under `missing`. The exit code is the same either way.

`check`, `shots` and `map` take `--browser native` (the default) or `--browser docker`. Docker mode
starts `mcr.microsoft.com/playwright:v<driver>-noble`, measures in it and removes it on exit, so a
baseline written on a Mac matches CI. The tag is the Playwright driver version built into the
binary. The prototype is served over loopback HTTP in both modes. Any other `--browser` value exits 2.

The other commands:

| Command            | Does                                                                         |
|--------------------|------------------------------------------------------------------------------|
| `parity shots`     | screenshots both sides of each pair into `design/shots`                      |
| `parity direction` | reports which side of each pair is behind the prototype ref                  |
| `parity tokens`    | runs `tokens_command`, writes `<prototype>/tokens.css`, prints token changes |
| `parity map`       | drafts `[[pair.element]]` TOML from unmapped elements with matching text     |

## Configuration

`parity` reads `design/manifest.toml`. `[parity]` holds the settings and the elements shared by
every page; each `[[pair]]` maps one prototype page to one app route.

```toml
[parity]
app_url = "file:apps/web/.web-dev-url"   # or "http://localhost:5173"
prototype = "design/prototype"           # default
widths = [1440, 390]                     # default
required = [".btn"]                      # unmapped prototype classes that fail the check

[[parity.element]]
name = "btn"
prototype = ".btn"
app = '[data-component="button"]'
variants = { primary = ".btn-primary", default = ".btn-secondary" }

[[pair]]
id = "session"
route = "/sessions/1"
prototype = "session.html"
fixture = "./scripts/seed-session"       # run from the repo root before measuring

[[pair.state]]
name = "menu-open"
app.steps = [{ kind = "click", selector = "[data-part='menu']" }]
prototype.steps = [{ kind = "click", selector = ".menu" }]
```

## Development

```sh
just install-browser   # once; the internal/browser tests drive real Chromium
just ci                # build, unit tests, e2e scripts, lint (Docker)
just build-bin         # ./parity with version ldflags
```

Releases are cut by tagging; goreleaser builds darwin and linux binaries and updates the Homebrew
cask in `O-Marsters-1997/homebrew-tap`.
