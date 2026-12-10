#!/usr/bin/env bash
set -u
command -v jq >/dev/null || { echo "Blocked: jq is required by this guard." >&2; exit 2; }
input=$(cat)
cmd=$(jq -r '.tool_input.command // empty' <<<"$input")
dir=$(jq -r '.cwd // empty' <<<"$input")
printf '%s' "$cmd" | grep -Eq '(^|[[:space:];&|])git ([^;&|]* )?push([[:space:];&|]|$)' || exit 0
target=$(printf '%s' "$cmd" | sed -nE 's/.*git[[:space:]]+-C[[:space:]]+"?([^"[:space:];&|]+)"?[^;&|]*push.*/\1/p')
[ -n "$target" ] || target=$(printf '%s' "$cmd" | sed -nE 's/^[[:space:]]*cd[[:space:]]+"?([^"[:space:];&|]+)"?[[:space:]]*(&&|;).*/\1/p')
case $target in
  '') ;;
  /*) dir=$target ;;
  *) dir=${dir:-.}/$target ;;
esac
branch=$(git -C "${dir:-.}" branch --show-current 2>/dev/null)
if printf '%s' "$cmd" | grep -Eq '[[:space:]:/+'"'"'"](main|master)(['"'"'"[:space:];&|]|$)' ||
  [ "$branch" = main ] || [ "$branch" = master ]; then
  echo "Blocked: push to main. Push a branch and open a pull request." >&2
  exit 2
fi
