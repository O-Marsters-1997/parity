#!/usr/bin/env bash
set -u
command -v jq >/dev/null || { echo "Blocked: jq is required by this guard." >&2; exit 2; }
cmd=$(jq -r '.tool_input.command // empty')
printf '%s' "$cmd" | grep -Eq '(^|[[:space:];&|])git ([^;&|]* )?push([[:space:];&|]|$)' || exit 0
if printf '%s' "$cmd" | grep -Eq '[[:space:]:/+'"'"'"](main|master)(['"'"'"[:space:];&|]|$)' ||
  [ "$(git branch --show-current 2>/dev/null)" = main ]; then
  echo "Blocked: push to main. Push a branch and open a pull request." >&2
  exit 2
fi
