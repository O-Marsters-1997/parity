#!/usr/bin/env bash
set -u
command -v jq >/dev/null || { echo "Blocked: jq is required by this guard." >&2; exit 2; }
cmd=$(jq -r '.tool_input.command // empty')
printf '%s' "$cmd" | grep -Eq 'gh pr (merge|ready)' || exit 0
pr=$(printf '%s' "$cmd" | grep -Eo 'gh pr (merge|ready)[[:space:]]+[^-[:space:]][^[:space:]]*' | awk '{print $4}')
out=$(gh pr checks $pr 2>&1)
if printf '%s' "$out" | grep -Eqi '(^|[[:space:]])(fail|failure|cancel|cancelled|timed_out|pending)([[:space:]]|$)'; then
  printf 'Blocked: CI is red or unfinished.\n%s\n' "$out" >&2
  exit 2
fi
