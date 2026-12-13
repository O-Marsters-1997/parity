# parity context

Glossary of the terms this project uses. Add an entry when a word acquires a specific meaning here.

| Term | Meaning |
| ---- | ------- |
| prototype | The HTML design source under `design/prototype`, the side the app is measured against. Avoid "mockup". |
| pair | One `[[pair]]` in `design/manifest.toml`: a prototype page matched to an app route. |
| element | A named mapping (`[[parity.element]]` or `[[pair.element]]`) from a prototype selector to an app selector. |
| state | An interactive condition (clicks, hovers, localStorage) driven on both sides before measuring. |
| cell | One state at one width within a pair (`default@1280`). `parity` loads each side once per cell and compares every element in that load. |
| fixture | A pair's command whose JSON stdout `parity` serves to the app's `/api/*` requests, so both sides show the same data. |
| mismatch | A mapped element whose measured property (layout, spacing, type, colour) differs between the two sides. |
| missing | A mapped element that one side does not render. An element clipped out of an `overflow: hidden` or `clip` box, or inside a closed `<details>` outside its summary, is not rendered; one scrolled out of a scroll box is. An element neither side renders in a state is not missing there; one neither side renders in any state is reported once as `missing <name> [every state]`. |
| context-differs | Instances of a mapped element that match by box but sit under differently named contexts on each side. Counted apart from missing. |
| unmapped | A class on one side with no element mapping. It fails the check only when listed in `required`. |
| unserved | An `/api/*` URL the app requested that the fixture did not answer. |
| data-mismatch | The two sides show different visible text, so they show different data and the other lines can't be trusted. Text clipped out of an `overflow: hidden` or `clip` box, such as a collapsed fold, is not visible; text scrolled out of a scroll box is. |
| cause | A group of mismatch lines traced to one root difference, so one fix clears them all. |
| region | The outermost mapped ancestor of an element (the element itself when it has none). `--summary` counts lines and judges a verdict per region. |
| baseline | A JSON file of a run's lines and causes, written by `--write-baseline`. |
| verdict | A pair's result against a baseline: `pass`, `progress`, `stalled` or `regressed` (a line was added). It sets the exit code only under `--fail-on-regression`. |
| reason | Why one pair failed, in `--json`: `regressed`, `prototype_moved`, `environment_differs`, `no_baseline`, `data_mismatch` or `unserved`. The CI action routes on it. |
| environment stamp | The `env` a baseline records (`native:<os>/<chromium version>` or `docker:<driver version>/amd64`). A baseline whose stamp differs from the run's gives `environment_differs`. |
| direction | Which side of a pair changed since the last recorded sync: `in-sync`, `app-behind`, `prototype-behind` or `both`. |
| token file | The `tokens.css` each side commits: one `:root` block of custom properties in Tailwind v4 namespaces, the only place a design value is written (ADR 0003). Avoid "theme file" (that is the emitted `@theme`). |
| token base | The prototype's token file at `design/prototype-ref`, the last state both sides agreed. |
| token conflict | A token both sides changed since the token base, to different values. `merge` reports it and the owner picks. |
| literal | A colour or length written outside the token file. `tokens lint` reports it, and its baseline only shrinks. |
