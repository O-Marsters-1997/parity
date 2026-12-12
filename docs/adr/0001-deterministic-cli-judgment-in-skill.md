# ADR 0001 — The CLI measures, the design-sync skill decides

`parity` has two jobs: stop an app drifting from its HTML prototype, and show what has to change when the prototype moves on. The first runs in CI and must be free and repeatable. The second means editing app code, and the right edit depends on how each app is built (a Tailwind class, a component prop, a token, an override). So the CLI stays deterministic: no model calls, no network beyond pinging `app_url`, and it never edits app source. It may write only its own outputs: baselines and screenshots. The deciding work (which side to update, what each mismatch becomes in code, which tickets to file) lives in the `/design-sync` skill, which reads the CLI's output. A new command or flag belongs in the CLI only when it is mechanical and the skill or CI would otherwise repeat it by hand on every run, such as structured output or failing only on a regressed verdict. An "apply" or "sync" command that edits app code does not belong in the CLI.

Amended by [ADR 0002](0002-pinned-browser-container.md): the CLI may also start and connect to a pinned Playwright browser container.

2026-12-12: the `tokens` command was removed; `parity` no longer writes the prototype's `tokens.css`.
