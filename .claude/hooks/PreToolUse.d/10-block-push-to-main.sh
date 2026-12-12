#!/usr/bin/env bash
set -u
command -v jq >/dev/null || { echo "Blocked: jq is required by this guard." >&2; exit 2; }
input=$(cat)
cmd=$(jq -r '.tool_input.command // empty' <<<"$input")
printf '%s' "$cmd" | grep -Eq '(^|[[:space:];&|])git ([^;&|]* )?push([[:space:];&|]|$)' || exit 0
block() { echo "Blocked: push to main. Name a feature branch and open a pull request." >&2; exit 2; }

args=$(printf '%s' "$cmd" | sed -nE 's/.*[[:space:]]push([[:space:]]+([^;&|]*))?([;&|].*)?$/\2/p')

set -f
pos=()
for a in $args; do
  case $a in
    --all|--mirror) block ;;
    -*) ;;
    *) pos+=("$a") ;;
  esac
done
set +f

implicit=0
[ "${#pos[@]}" -le 1 ] && implicit=1
for r in "${pos[@]:1}"; do
  r=${r//[\"\']/}
  dst=${r#+}
  dst=${dst##*:}
  dst=${dst#refs/heads/}
  case $dst in main|master) block ;; esac
  [ "$dst" = HEAD ] && implicit=1
done

if [ "$implicit" -eq 1 ]; then
  echo "Blocked: name the branch. Use: git -C <worktree> push origin <branch>. Never a bare push or HEAD." >&2
  exit 2
fi
