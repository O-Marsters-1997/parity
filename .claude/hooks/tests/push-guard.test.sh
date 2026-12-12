#!/usr/bin/env bash
hook="$(dirname "$0")/../PreToolUse.d/10-block-push-to-main.sh"
fail=0
check() {
  printf '{"cwd":"/tmp","tool_input":{"command":"%s"}}' "$2" | bash "$hook" >/dev/null 2>&1
  [ $? -eq "$1" ] || { echo "FAIL (want $1): $2"; fail=1; }
}
check 2 "git push"
check 2 "git push origin"
check 2 "git push origin HEAD"
check 2 "git push origin HEAD:main"
check 2 "git push origin main"
check 2 "git push --all origin"
check 0 "git push origin issue-1/foo"
check 0 "git push -u origin feat/x"
check 0 "git -C /tmp/wt push origin issue-1/foo"
check 0 "git status"
exit $fail
