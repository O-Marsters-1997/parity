# ADR 0003 — One token file, both sides read it, and `parity tokens` keeps the copies agreed

**Date:** 2026-12-13 · **Status:** accepted

## Context

An app and its prototype each define the design's values: colours, type, radii, spacing and the
sizes of named parts. The prototype is plain HTML and CSS edited in a design tool with no build
step. The app may be plain CSS or Tailwind. When each side writes its own values, someone copies
them across by hand and they drift. `parity check` then reports dozens of mismatch lines that all
come from one value, and an agent implementing from the prototype has to read numbers off computed
styles and guess which named value each one is.

Changes start on both sides. New screens and redesigns start in the design tool. Small tweaks
start in the app. Neither side may silently overwrite the other. The app and the prototype are
separate repos, and CI sees the prototype only at the commit the app pins in `design/prototype-ref`.

## Decision

- **The token file.** Each side commits one `tokens.css`: a `:root` block of custom properties and
  nothing else. Names follow the Tailwind v4 theme namespaces (`--color-*`, `--text-*` with its
  `--text-*--line-height` sub-properties, `--font-*`, `--radius-*`, `--spacing-*`, `--shadow-*`,
  `--ease-*`, `--breakpoint-*`), plus named roles for repeated component sizes. One theme, one
  block. A value may refer to another token with `var()`.
- **Consumers.** A plain-CSS side links `tokens.css` and uses it as it is. A Tailwind side imports the
  output of `parity tokens emit --tailwind`, which is the same declarations wrapped in
  `@theme static`. No mapping table exists: an agent sees the same name on both sides.
- **The base.** The last agreed state is the prototype's `tokens.css` at `design/prototype-ref`. No
  other sync state is stored.
- **`parity tokens merge`** reads the app copy, the prototype copy and the base, and does a 3-way
  merge per token. A token changed on one side takes that side's value. A token changed on both
  sides to different values is a conflict. It prints the merged file and a list of conflicts with the
  base, app and prototype values, and exits 1 when there is any conflict. It writes nothing.
- **`parity tokens check`** exits non-zero when the app copy differs from the base, or when the
  emitted file the app commits is not the current `emit` output. In CI the prototype is checked out
  at `prototype-ref`, so a PR that changes a token must carry the sync: the prototype commit and
  the `prototype-ref` bump.
- **`parity tokens lint`** reports literal colours and lengths outside `tokens.css`: arbitrary
  values in app source (`text-[15px]`, `rounded-[10px]`, a hex in a class) and literal declarations in
  the prototype's CSS. The manifest names the globs. A literals baseline ratchets: a literal already
  in it passes, a new one fails, and the count only goes down.
- **Component names.** The prototype tags components and parts with the app's `data-component`
  and `data-part` names, so a manifest element uses the same selector on both sides.
- **The skill decides and writes.** `/design-sync` runs `merge`, puts each conflict to the owner,
  writes both copies and the emitted file, and commits the prototype's `tokens.css`. During a sync
  it may commit that file and no other prototype file without asking. It then bumps
  `prototype-ref` in the app PR.

## Consequences

- The CLI keeps ADR 0001's boundary: it reads and prints, and only the skill or a recipe writes.
- A token edit in either repo is one line, and both sides pick it up after a sync. No value is
  overwritten unasked, because a conflicting edit stops the merge.
- An adopting prototype renames its variables to the Tailwind namespaces once, and keeps a short
  `AGENTS.md` telling its design tool to edit values only in `tokens.css`, use `var()` and never
  literals, and tag components with `data-component`. A pre-commit hook runs `parity tokens lint`.
- An app PR that only tweaks a token is red until the prototype commit exists, which is the cost
  of one agreed state.
- Tokens are flat and light only. Multiple themes would need `[data-theme]` blocks and a new
  decision.
