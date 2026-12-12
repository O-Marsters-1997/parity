# Base

- Run `just ci` before pushing. `just` lists every recipe.
- Never push to `main`. Work on a branch and open a pull request.
- Push with `git -C <worktree> push origin <branch>`: name the remote and the branch, never a bare push or `HEAD`.
- Do not merge or mark a PR ready while its checks are red.
- Hooks live in `.claude/hooks/<event>.d/`. `.claude/hooks/run.sh <event>` runs each script in order and stops at the first failure.
- Project skills live under `.claude/skills/`; everything else under `.claude/` and `.agents/` is ignored.
- Terms are defined in `CONTEXT.md`; decisions are recorded in `docs/adr/`.
