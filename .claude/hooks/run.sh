#!/usr/bin/env bash
set -u
event=${1:?usage: run.sh <event>}
dir=$(dirname "$0")/$event.d
input=$(cat)
[ -d "$dir" ] || exit 0
for script in "$dir"/*; do
  [ -x "$script" ] || continue
  printf '%s' "$input" | "$script"
  code=$?
  [ "$code" -eq 0 ] || exit "$code"
done
