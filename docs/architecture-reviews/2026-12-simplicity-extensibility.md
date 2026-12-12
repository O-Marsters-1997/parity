# Architecture pass: simplicity and extensibility (2026-12-11)

Scope: every package under `internal/` at 2e4e064, judged only on how easy it is to read and
to extend. Pure refactors keep `check`, `shots`, `tokens` and `map` output byte-identical.

## Verdict

The leaf packages (`fixture`, `draft`, `tokens`, `locate`, `manifest`, `browser`) are small and
mostly fine. The cost sits in two places. First, `compare.Result` is turned into output by two
parallel translations that must stay in step: the warn-ladder in `check.report.pair` and
`baseline.Lines`. Second, "where does this element live in source" is worked out in two places
that disagree, and the copy in `direction` is wrong.

## Bug found on the way

`direction.Pairs` passes `e.App` (`[data-component="button"]`) to `locate.App` and `e.Prototype`
(`.btn`) to `locate.Prototype`. Both functions expect bare names (`button`, `btn`), and
`check.mismatch` strips the selector first. The direction needles become
`data-component="[data-component=\"button\"]"` and `\.\.btn`, so they never match. Real manifests
get only the page file in `PrototypeFiles` and no `AppFiles` at all. The tests pass because the
fixture in `direction_test.go:65` uses bare names (`App: "card"`), which the README format never
produces. Fixing this changes `direction`'s output, so it is a contract change, not a refactor.

## Candidates, ranked

### 1. One list of findings per cell (check + baseline + compare)

**Friction.** A new kind of difference touches 7 places: a `compare.Result` field, a `baseline.Class`,
a case in `baseline.Lines`, a `warn` call in `check.report.pair`, a counter on `pairStats`, a field on
`Counts`, and the summary format string (plus `compareLines`' exhaustive switch). The text line
and the baseline line for the same finding come from different code, so they can drift.
`pairStats` holds 7 parallel counters bumped through `warn(fails, &counter, …)`.

**Interface.** `compare.Result` (or a function next to it) yields `[]Finding`, where a finding has a
kind, element, cell and the values it needs. One table keyed by kind says whether it fails the
check, its count bucket, its baseline `Class`, and how its text line is formatted. `check` loops
once; `baseline.Lines` becomes a map over findings.

**Behind it.** The warn-ladder, `baseline.Lines`' switch, the counters, and the de-dup map `seen`.

**Dependencies.** In-process. Tests at the new interface replace `baseline.Lines` tests.

### 2. `locate.Element`: one answer to "where is this element defined"

**Friction.** `check.mismatch` turns an element into needles (`cmp.Or(el.Class, TrimPrefix(.))`,
`componentRE`). `direction` skips that step, which causes the bug above. `componentRE` is also
declared twice (`check.go:58`, `draft.go:12`).

**Interface.** `locate.Element(root, protoDir string, e manifest.Element) (app, proto []Location, err error)`.

**Behind it.** Selector→class and selector→component parsing, the variant `Class` override, and `componentRE`.

**Dependencies.** Local filesystem; tests already use `t.TempDir`. Fixes the bug as a separate,
first ticket, then `check` moves onto the same call.

### 3. Measured properties in one table

**Friction.** A new property means a `compare.Prop…` constant, an entry in
`browser.measuredProps` (or it is never measured, silently), and a case in `compare.equal` if it is
a colour. `boxProps` is a fourth list.

**Interface.** `compare.Properties` lists each property with its kind (length, colour, keyword).
`equal` dispatches on kind; `browser` sends `compare.Properties` to `measure.js`.

**Behind it.** The colour switch and the separate list in `browser`.

**Dependencies.** In-process.

### 4. Render a run from one value

**Friction.** `report.finish` has an order dependency: `baselineLines` must run before `writeJSON`
because it fills `s.delta` and `r.regressed` as side effects. Text, summary and JSON each read
`pairStats` in their own way. The exported `Report`/`PairReport` already describe the run but are
built only for `--json`.

**Interface.** The measurement loop produces a `Report`; text, summary and JSON are three pure
renderers of it; the exit code is a function of `Report` and the options.

**Behind it.** `pairStats`, `finish`, `baselineLines`' side effects. Pairs well after #1.

**Dependencies.** In-process; `Measurer` already has a fake.

### 5. Split `check.Options` by command

**Friction.** `Run`, `Shots` and `MeasureDefault` share one 14-field `Options`. Each reads a
subset and silently ignores the rest (`Run` ignores `State`; `Shots` ignores `Summary`).
`MeasureDefault` checks the pair exists, then `prepare` checks again.

**Interface.** `check.Open(ctx, root, manifest, pair) ([]Page, error)` does `prepare`, and a
`Page.Cells(width)` iterator gives targets. `Run`, `Shots` and `map` each take only their own options.

**Dependencies.** In-process plus `ping`; the existing fakes cover it.

## Looked at and left alone

- `commands`: the `root` flag and `load` boilerplate repeat five times. That is cheap and plain to read.
- Prototype ref reading and `git` calls appear in both `check/protoref.go` and `direction`. They overlap
  only a little and serve different questions.
- `browser`, `fixture`, `tokens`, `draft`, `manifest`: deep enough for their size.

## Decisions (2026-12-12)

- `tokens` is removed. `direction`, `map`, `shots` and the baseline flags stay.
- Candidate 1 is cut back: one place builds both lines, with no findings table (#30). Candidate 5 is dropped.
- Tickets: #28, #29, #30, #31, #32, plus the `tokens` removal, under `project:extensibility-pass`.

## Method

I read every non-test file directly (about 2,600 lines) and did not fan out the seven
per-lens reviewers. With the scope narrowed to two lenses and code this small, reading it
myself was cheaper. No measurement tooling was run.
