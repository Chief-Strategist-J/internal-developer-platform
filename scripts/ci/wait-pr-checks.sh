#!/usr/bin/env bash
# Usage: scripts/ci/wait-pr-checks.sh <pr-number> [interval-seconds]
# Polls GitHub until no check on the PR is pending, prints the final tally, and
# exits 0 only if every check passed or was skipped.
set -euo pipefail
pr="${1:?pr number required}"
interval="${2:-30}"
while :; do
  out="$(gh pr checks "${pr}" 2>&1 || true)"
  pending="$(printf '%s\n' "${out}" | awk -F'\t' '$2=="pending"' | wc -l)"
  [[ "${pending}" -eq 0 ]] && break
  sleep "${interval}"
done
printf '%s\n' "${out}" | awk -F'\t' '{print $2"\t"$1}' | sort
! printf '%s\n' "${out}" | awk -F'\t' '$2=="fail" || $2=="cancel"' | grep -q .
