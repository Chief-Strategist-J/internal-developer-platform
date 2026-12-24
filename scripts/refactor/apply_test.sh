#!/usr/bin/env bash
# Self-check for apply.py: dry run writes nothing, apply is exact and repeatable, rollback restores.
set -euo pipefail
runner="$(cd "$(dirname "$0")" && pwd)/apply.py"
cd "$(mktemp -d)"
printf 'a old b\n' > f.txt
echo '[{"file":"f.txt","old":"old","new":"new"}]' > plan.json
hash=$(python3 "$runner" plan.json | sed -n 's/.*manifest=//p')
[ "$(cat f.txt)" = "a old b" ]
! python3 "$runner" plan.json --apply wrong 2>/dev/null
python3 "$runner" plan.json --apply "$hash" | grep -q 'second_run_edits=0'
[ "$(cat f.txt)" = "a new b" ]
python3 "$runner" plan.json --rollback >/dev/null
[ "$(cat f.txt)" = "a old b" ]
echo '[{"file":"f.txt","old":"a","new":"a plus"}]' > ins.json
hash=$(python3 "$runner" ins.json | sed -n 's/.*manifest=//p')
python3 "$runner" ins.json --apply "$hash" | grep -q 'second_run_edits=0'
echo ok
