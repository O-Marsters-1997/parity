# CI adoption: parity as a regression gate for other apps

> Source: this file (grilling session, 2026-12-12)
> Label: project:ci-adoption
> Feature branch: feat/ci-adoption

**Date:** 2026-12-12 · **First adopter:** command-center · **Decision record:**
[ADR 0002](../adr/0002-pinned-browser-container.md)

## Goal

Any app with an HTML prototype adds one job and one action step and gets a required CI check that
fails only when the app drifts further from the prototype. When it fails, the job log alone tells
an agent what kind of failure it is and what to run next.

## Decisions

| Area | Decision |
| --- | --- |
| Prototype in CI | The prototype lives in its own GitHub repo. The action checks it out at the SHA in `design/prototype-ref`, into the manifest's `prototype` path. A private repo needs a PAT. The repo and token are action inputs; the CLI stays local-path only. |
| CI surface | A composite action at the parity repo root, `uses: O-Marsters-1997/parity@vX.Y.Z`. It downloads the release binary of the same version. |
| Rendering env | `--browser docker`: a pinned Playwright run-server container, with parity on the host (ADR 0002). |
| Prototype loading | Loopback HTTP in every mode, not `file://`. |
| Env guard | The baseline stamps the browser env. A mismatch reports `environment_differs` and exits 2. The baseline already stores `prototype_commit`. |
| App startup | The action's `start` (backgrounded) and `wait-on` (defaults to `app-url`) inputs, mirroring Playwright's `webServer`. The action kills the server when it finishes. |
| App URL in CI | A new `--app-url` flag on `check` and `shots` overrides the manifest. |
| Baseline file | The action defaults to `design/parity/baseline.json` and passes it explicitly. The CLI has no default. |
| Bootstrap | Strict from the start. The first run goes red, and you commit its baseline artifact. |
| Rebaseline | Every run uploads fresh baselines as `parity-baselines`. Accept with `gh run download <id> -n parity-baselines -D design/parity`, or write locally with `--browser docker`. |
| Reporting | Verdicts go to `$GITHUB_STEP_SUMMARY`. `--json` goes up as an artifact, and shots are uploaded on failure. No PR comments. |
| Version pin | An exact action tag, with Dependabot (`github-actions`). A bump that changes the driver is rebaselined in its own PR. |
| Prototype bump | A PR that moves `prototype-ref` rebaselines in that PR, and `/design-sync to-app` files the app work. |
| Trigger | Path-filtered (`apps/web/**`, `packages/ui/**`, `design/**`, the workflow), plus push to main. An always-run gate job keeps the check required. Mark it required after bootstrap. |

## Making failures actionable for agents

| `reason` | Next step | Who decides |
| --- | --- | --- |
| `regressed` | Fix the app from `added_lines` and the PR diff. Rebaseline only if the PR carries a `parity-accept` label or a `Parity-Accept: <pair>` line. | skill, by rule |
| `prototype_moved` | Rebaseline, then `/design-sync to-app` | mechanical |
| `environment_differs` | Rebaseline from the artifact | mechanical |
| `no_baseline` | Rebaseline from the artifact | mechanical |
| `data_mismatch` | Report: the fixture is wrong | human |
| `unserved` | Report: the fixture misses a URL | human |
| `setup/<step>` | Report, with a hint and the server log tail | human |

- The CLI classifies. `--json` carries `reason` per failing pair, and the delta gains
  `added_lines`/`resolved_lines` with measured prototype and app values. Values never affect
  baseline equality.
- The action routes. Its last log lines and the step summary hold one routing block: the reason
  per pair, the run id, `/design-sync ci <run-url>`, and the exact local repro command. Failures in
  the action's own steps (`prototype-checkout`, `docker`, `start`, `wait`) print the same block.
- The skill acts. `/design-sync ci <run-url>` downloads `report.json` and follows the table.
  Before pushing a fix it runs the local repro with `--browser docker`. Without Docker it pushes
  and reads the next run.

## Work

### 0. Spike: arm64 vs amd64 layout (parity, by hand)

Run command-center's pairs through `playwright run-server` in both image arches and diff the
`--json`. The result decides whether the env stamp includes the arch (ADR 0002).

### 1. parity

Each item is a contract change. `e2e/tests/commands.txtar`, the README and the skill change with
it.

1. Serve the prototype over loopback HTTP in place of `file://`.
2. `--app-url` on `check` and `shots`.
3. `--browser docker`: start, connect with `ExposeNetwork`, stop. Tag from the compiled-in
   driver version.
4. Env stamp in the baseline. A mismatch gives `environment_differs`, exit 2.
5. A `reason` per failing pair in `--json`, and `prototype_moved` from `prototype_commit`.
6. `added_lines`/`resolved_lines` with values in the delta.
7. `action.yml`: binary download, prototype checkout, start/wait/kill, check, the routing block,
   step summary, and artifacts (`parity-baselines`, `parity-report`, `parity-shots`).
8. A README section, "Use in CI", with a copy-paste workflow. CONTEXT.md gains the terms
   `reason` and `environment stamp`. Then cut a release.

### 2. `/design-sync` skill (skills repo)

Add the `ci` subcommand and its direction file (`ci.md`), which follows the table above.

### 3. command-center

1. Push `~/Documents/coding/designs/command-center` to GitHub, and add the `PROTOTYPE_TOKEN`
   secret.
2. Add `just parity-serve`: `just assets`, build `cmd/cc` with `-tags=demo`, run
   `cc demo --seed 3 --port 7790`.
3. Add a `parity` job parallel to `e2e-browser`, with toolchain setup, then the action with
   `start: just parity-serve`, `app-url: http://127.0.0.1:7790` and `wait-on: …/api/rail`.
   Add the path filter, the gate job and Dependabot. `.github/**` is human-pushed, as ADR 0033
   records.
4. Bootstrap: let the first run go red, commit `design/parity/baseline.json` from its artifact,
   then make `parity-gate` required.

## Phases

Definitions are frozen once tickets are cut. Changing one is a `contract-change` issue that
blocks dependent work, never a quiet edit.

1. [App URL override](#phase-1-app-url-override)
2. [Browser in a pinned container](#phase-2-browser-in-a-pinned-container)
3. [Failure reasons](#phase-3-failure-reasons)
4. [Added and resolved lines with values](#phase-4-added-and-resolved-lines-with-values)
5. [Environment stamp](#phase-5-environment-stamp)
6. [CI action and routing block](#phase-6-ci-action-and-routing-block)
7. [Arch spike](#phase-7-arch-spike)

## Phase 1: App URL override

Journeys: CI points parity at the CI server, and the local repro does the same.

**Modified**

```go
// internal/check/check.go
type Options struct {
	// …existing fields
	AppURL string // overrides manifest app_url when set; same forms (http(s):// or file:<path>)
}
```

```go
// internal/commands/commands.go
// check and shots gain: &cli.StringFlag{Name: "app-url", Usage: "app URL, overriding the manifest's app_url"}
```

## Phase 2: Browser in a pinned container

Journeys: the same baseline is written on a Mac and in CI.

**Glossary**

- **docker mode**: parity connects to `mcr.microsoft.com/playwright:v<driver>-noble` running
  `playwright run-server`, with `ExposeNetwork: "<loopback>"`, in place of launching Chromium.

**New**

```go
// internal/check/protoserve.go
// serveDir serves dir on 127.0.0.1:<random>; prototype pages load from it in every mode.
func serveDir(dir string) (baseURL string, stop func() error, err error)
```

**Modified**

```go
// internal/browser/browser.go
type Chromium struct {
	Docker bool // set before first use; launch connects to the pinned container
	// …existing unexported fields, plus the container id to stop in Close
}

// Env names the rendering environment: "docker:<driver>" or "native:<GOOS>/<chromium version>".
func (c *Chromium) Env() (string, error)
```

```go
// internal/commands/commands.go
// check, shots and map gain: &cli.StringFlag{Name: "browser", Usage: "native (default) or docker"}
// newRoot sets Chromium.Docker from it before the first Measure or Screenshot.
```

## Phase 3: Failure reasons

Journeys: an agent reads one field to know why a pair failed.

**New**

```go
// internal/baseline/reason.go
type Reason string

const (
	ReasonRegressed          Reason = "regressed"
	ReasonPrototypeMoved     Reason = "prototype_moved"
	ReasonEnvironmentDiffers Reason = "environment_differs"
	ReasonNoBaseline         Reason = "no_baseline"
	ReasonDataMismatch       Reason = "data_mismatch"
	ReasonUnserved           Reason = "unserved"
)
```

**Modified**

```go
// internal/check/json.go
type PairReport struct {
	// …existing fields
	Reason baseline.Reason `json:"reason,omitempty"` // set only when Failed
}
```

## Phase 4: Added and resolved lines with values

Journeys: an agent sees exactly which lines its PR introduced, with both measured values.

**Modified**

```go
// internal/baseline/baseline.go
type Delta struct {
	// …existing fields
	AddedLines    []Line `json:"added_lines,omitempty"`
	ResolvedLines []Line `json:"resolved_lines,omitempty"`
}
```

**New**

```go
// internal/check/json.go
type LineReport struct {
	baseline.Line
	AppValue       string `json:"app_value,omitempty"`
	PrototypeValue string `json:"prototype_value,omitempty"`
}

// PairReport gains:
//	Added []LineReport `json:"added,omitempty"` // Delta.AddedLines with the values this run measured
```

## Phase 5: Environment stamp

Journeys: a Mac-native run can't be judged against a docker-written baseline.

**Modified**

```go
// internal/baseline/baseline.go
type Baseline struct {
	// …existing fields
	Env string `json:"env,omitempty"`
}

type Judgement struct {
	// …existing fields
	EnvDrift *Drift // set when both Env values are non-empty and differ
}
```

```go
// internal/check/check.go
type Options struct {
	// …existing fields
	Env string // from Chromium.Env; stamped into a written baseline, compared on --baseline
}
```

`EnvDrift` makes every pair's reason `environment_differs`, and the run exits `ExitSetup` (2).

## Phase 6: CI action and routing block

Journeys: an app adds one action step, and a failure tells an agent what to do next.

**New**

```yaml
# action.yml (repo root, composite)
inputs:
  prototype-repo:   { required: true }
  prototype-token:  { required: false }
  start:            { required: true }
  app-url:          { required: true }
  wait-on:          { required: false }  # defaults to app-url
  baseline:         { required: false, default: design/parity/baseline.json }
  working-directory:{ required: false, default: . }
# artifacts: parity-baselines, parity-report, parity-shots (on failure)
# routing block, last in the log and in $GITHUB_STEP_SUMMARY:
#   parity: <reason> <pair> … | run <id> | next: /design-sync ci <run-url>
#   repro: <start> & parity check --browser docker --app-url <app-url> --pair <id> --baseline <baseline>
#   setup failures print reason setup/<prototype-checkout|docker|start|wait> with a hint and server log tail
```

## Phase 7: Arch spike

Journeys: none. The result decides whether `Env` carries the arch (ADR 0002).

## Open risks

- The action has no self-test in parity's own CI, so command-center is its acceptance test.
- If the arch spike shows differences, local runs on Apple Silicon use amd64 emulation and get
  slower.
- An agent without Docker cannot reproduce locally.
