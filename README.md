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

`--summary` also prints a `regions:` line, the line count per region before and after the baseline,
with `(regressed)` on a region that gained a line. A region is the outermost mapped ancestor of an
element, so `panel 80 -> 20, rail 30 -> 45 (regressed), header 12 -> 3` shows where a whole-screen
pass went wrong. Without a baseline it shows the current counts alone. Causes are listed outside-in:
a container offset comes before a leaf's font-size.

`check` exits 1 on any mismatch, missing element, context difference, unserved URL, data-mismatch or
unmapped `required` class, 2 on a setup error, and 0 otherwise. The baseline verdict is printed and does not change the exit code.

Before measuring or taking a screenshot, on both the app and the prototype, `check` and `shots` wait until the page's DOM has had no mutation for 500 ms. A page that is
still mutating after about 10 s is a setup error (exit 2): `<url> never settled: the DOM kept changing for 10s`.

`--write-baseline` stamps the browser environment into the file as `env` (`native:<os>/<chromium version>` or
`docker:<driver version>/amd64`). `--baseline` against a file whose `env` differs exits 2, prints
`baseline: measured in <old>, this is <now>; rebaseline`, and gives every failing pair the reason
`environment_differs`. A baseline with no `env` is judged as before.

A baseline line for a style property (padding, colour, font and the like) carries the app's value, so a
mismatch that gets worse, such as padding 12px to 16px, judges as `regressed`. Box properties (`top`, `left`,
`width`, `height`) stay value-free because they follow content. A baseline written before this change still
loads, and its style lines without a value match any value; run `parity check --write-baseline <file>` again to
record values.

A baseline also records which elements it measured in each cell. A mismatch at an element and cell the
baseline never measured, such as a new mapping's first lines, is newly measured: the verdict line adds
`, newly measured N`, `--json` lists the lines as `newly_measured_lines`, and they never judge as
`regressed`. A baseline written without that record judges every site as measured, so rewrite it with `--write-baseline` once to get the bucket.

To gate CI on an app that still has known mismatches, add `--fail-on-regression`. Then `check`
exits 1 only when a pair regressed, a pair shows a data-mismatch, or a pair with no entry in the
baseline has any failing line:

```sh
parity check --baseline design/parity/session.json --fail-on-regression
```

A page can settle differently from one measurement to the next. `--repeat N` measures each state N times
and takes the first measurement's result, except that a mismatch line that is not identical in every
repeat is dropped from the verdict and printed as `<pair>: unstable <element> [<state>@<width>] <property> app <v>, prototype <v>`.
Unstable lines never fail the run and never enter a baseline. In `--json` they count under `unstable` and are listed, with both values, under the pair's `unstable`. Every `lines` entry carries `app_value` and `prototype_value` too, so a shifted box line can be diagnosed from the artifact. The
GitHub action runs `--repeat 2`.

For tools, add `--json`. `check` then prints one JSON object in place of the text report. It holds
the exit code and, for each pair, its counts, causes, regions and lines, plus its verdict when a baseline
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
| `parity shots`     | screenshots both sides of each pair into `design/shots`, plus an overlay     |
| `parity direction` | reports which side of each pair is behind the prototype ref                  |
| `parity map`       | drafts `[[pair.element]]` TOML from unmapped elements with matching text     |

For each state and width, `shots` also writes `<state>-<width>-overlay.png` beside the two
screenshots: app on the left, prototype on the right, with every mismatched or missing element's box
outlined in red. Every instance of a flagged element is outlined. A failed overlay is reported at the end with exit 2, after all screenshots are written. The CI action uploads the folder as `parity-shots` when a check fails.

## Use in CI

The action `O-Marsters-1997/parity` runs `parity check` in the pinned browser container (ADR 0002) and fails the job only when the app drifts further from the prototype. It downloads the release binary of the tag you pin, checks out the prototype repo at the SHA in `design/prototype-ref`, starts your app, and uploads `parity-baselines`, `parity-report` and, on failure, `parity-shots`. The last lines of the log, and the step summary, hold one routing block:

```text
parity: regressed session; no_baseline settings | run 123 | next: /design-sync ci <run-url>
repro: just parity-serve & parity check --browser docker --app-url http://127.0.0.1:7790 --pair session --baseline design/parity/baseline.json
```

A failure before the check prints `setup/<step>` instead, with a hint and the server log tail. The steps are `binary`, `prototype-checkout`, `docker`, `start` and `wait`. `setup/check` means `parity` exited before measuring, with its stderr tail.

```yaml
name: parity
on:
  push:
    branches: [main]
  pull_request:

jobs:
  changes:
    runs-on: ubuntu-latest
    outputs:
      parity: ${{ github.event_name == 'push' || steps.filter.outputs.parity == 'true' }}
    steps:
      - uses: actions/checkout@v4
      - id: filter
        uses: dorny/paths-filter@v3
        with:
          filters: |
            parity:
              - apps/web/**
              - packages/ui/**
              - design/**
              - .github/workflows/parity.yml

  parity:
    needs: changes
    if: needs.changes.outputs.parity == 'true'
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      # set up your toolchain here
      - uses: O-Marsters-1997/parity@v0.1.0
        with:
          prototype-repo: your-org/your-designs
          prototype-token: ${{ secrets.PROTOTYPE_TOKEN }}   # only if the repo is private
          prototype-path: my-app                            # only if the prototype is a folder of that repo
          start: just parity-serve
          app-url: http://127.0.0.1:7790
          wait-on: http://127.0.0.1:7790/api/health         # defaults to app-url

  # Always runs, so a path-filtered skip still reports. Mark this check required.
  parity-gate:
    if: always()
    needs: parity
    runs-on: ubuntu-latest
    steps:
      - run: test "${{ needs.parity.result }}" != failure && test "${{ needs.parity.result }}" != cancelled
```

Pin an exact tag and let Dependabot move it:

```yaml
# .github/dependabot.yml
version: 2
updates:
  - package-ecosystem: github-actions
    directory: /
    schedule: { interval: weekly }
```

A bump that changes the driver version changes the environment stamp, so rebaseline in the same PR.

**Bootstrap.** The first run has no baseline, so it goes red with `no_baseline`. Download its baseline and commit it, then mark `parity-gate` required:

```sh
gh run download <id> -n parity-baselines -D design/parity
```

**Rebaseline.** Every run uploads a fresh baseline as `parity-baselines`. Accept it with the same `gh run download <id> -n parity-baselines -D design/parity`, or write one locally with `--browser docker`. A PR that moves `prototype-ref` rebaselines in that PR.

Inputs: `prototype-repo`, `start` and `app-url` are required. `prototype-token`, `prototype-path` (default `.`, the folder of `prototype-repo` that holds the prototype), `wait-on`, `baseline` (default `design/parity/baseline.json`), `pair` (check one pair id; its `parity-baselines` artifact then holds only that pair, so merge it into the committed file) and `working-directory` (default `.`) are optional.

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
