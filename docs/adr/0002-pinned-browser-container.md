# ADR 0002 — Baselines are measured in a pinned browser container

**Date:** 2026-12-12 · **Status:** accepted · **Amends:** [ADR 0001](0001-deterministic-cli-judgment-in-skill.md)

## Context

parity is about to gate CI for other apps (command-center first), using `--fail-on-regression`
against a committed baseline. Both sides of a pair render in the same browser, but font metrics
come from the platform: macOS CoreText and Linux FreeType give different glyph advances, so line
wraps and box sizes differ. A baseline written on a Mac would show spurious regressions on a
Linux runner. Without a fix, baselines could only come from CI, and agents and people could not
check a fix locally before pushing.

Containerising the whole CLI fails for a different reason. Fixtures run on the app's toolchain
(command-center's is `bun design/fixtures/views.ts`), so every app would need its own derived
image.

## Decision

- **Only the browser runs in the container.** `--browser docker` starts
  `mcr.microsoft.com/playwright:v<driver>` running `playwright run-server`, connects to it with
  `ExposeNetwork` tunnelling loopback, and stops it on exit. The tag comes from the playwright-go
  driver version compiled into the binary, so adopters never sync versions. Fixtures, files and the
  app on localhost stay on the host. Without `--browser`, parity launches Chromium natively, as it
  does today.
- **The prototype is served over loopback HTTP in every mode.** It is no longer loaded from
  `file://`, so the container needs no mounts, and native and docker runs share one code path.
- **Baselines record the environment.** `--write-baseline` stamps the browser identity
  (`docker:<tag>[/<arch>]` or `native:<os>/<chromium>`). `--baseline` against a different stamp
  reports `environment_differs` and exits 2. A Mac-native run therefore cannot pass or fail
  against a docker-written baseline by accident.
- **Architecture is settled by a spike.** The same pairs run in the arm64 and amd64 images, and
  the `--json` outputs are diffed. If they are identical, the stamp omits the arch and each machine
  uses its native image. If not, parity forces `linux/amd64` and the stamp records it.

## Amendment to ADR 0001

The CLI's network and process reach grows by exactly this much. It may start the pinned Playwright
container, connect to it, and serve the prototype on loopback. Nothing else changes. There are
still no model calls, no API keys and no network beyond `app_url`, the container and its loopback
tunnel. The run stays deterministic: same inputs, same image, same output.

## Consequences

- Baselines can be written on any machine with Docker and match CI. CI artifacts remain a way to
  get a baseline, but no longer the only way.
- A parity release that bumps playwright-go invalidates every baseline (`environment_differs`).
  Adopters pin an exact version, and the bump PR rebaselines.
- Moving from `file://` to HTTP may shift measurements on prototypes that relied on `file://`
  behaviour. No adopter has committed baselines yet, so this is the cheap moment.
- Writing a baseline locally now requires Docker.

## Spike result: the architectures differ

Run 2026-12-12 on command-center's 12 pairs, `parity check --browser docker --json`, image
`playwright:v1.64.1-noble`, once native arm64 and once with `DOCKER_DEFAULT_PLATFORM=linux/amd64`
(emulated). Two arm64 runs were identical, so the difference is the architecture, not noise.

| Pair | arm64 mismatches | amd64 mismatches |
| --- | --- | --- |
| home | 207 | 25 |
| tickets | 285 | 13 |
| factory | 261 | 26 |
| feature-health | 310 | 124 |
| feature-health-board | 213 | 143 |
| feature-health-launch | 159 | 124 |
| launch | 108 | 40 |
| session | 143 | 13 |
| session-changes | 127 | 13 |
| activity | 175 | 111 |
| insights | 358 | 13 |
| repos | 185 | 26 |

Every pair differs, so the stamp must carry the arch and docker mode forces `linux/amd64`
(follow-up ticket). Which side is closer to Chrome on Linux CI was not judged here; amd64 matches
the CI runner, which is why it is the one to force.
