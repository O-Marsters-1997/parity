# parity

A Go CLI that measures an app against its HTML prototype in headless Chromium and reports every
difference. What it is for: [README § What it is for](README.md#what-it-is-for). Terms:
[CONTEXT.md](CONTEXT.md).

## The boundary

The CLI measures and the `/design-sync` skill decides ([ADR 0001](docs/adr/0001-deterministic-cli-judgment-in-skill.md)).

- No model calls, no API keys, no network beyond `app_url` and the pinned browser container
  ([ADR 0002](docs/adr/0002-pinned-browser-container.md)). Same inputs, same output.
- Never edit app source. Write only baselines, screenshots and the prototype's `tokens.css`.
- Add a command or flag only for a mechanical step the skill or CI repeats by hand. Judgment
  stays in the skill.
- Command names, flags, output lines and exit codes (0 pass, 1 mismatch, 2 setup) are a contract
  for the skill and for CI. `e2e/tests/commands.txtar` pins them. Change them on purpose, and
  update the README and the skill in the same change.

## Working here

- `just ci` before pushing. Never push to `main`.
- Browser tests need `just install-browser` once.
- Layer rules: [workflow](docs/agents/base.md), [Go](docs/agents/go.md), [CLI and release](docs/agents/go-cli.md).
