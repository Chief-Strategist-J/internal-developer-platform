#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(git -C "${SCRIPT_DIR}" rev-parse --show-toplevel)"
SHARED_HOOKS_PATH="$(git -C "${REPO_ROOT}" config --get core.hooksPath || true)"
if [[ -n "${SHARED_HOOKS_PATH}" ]]; then
  echo "[HOOK FAIL] Git config 'core.hooksPath' is set to '${SHARED_HOOKS_PATH}'." >&2
  echo "            Unset it or manage shared hooks explicitly so other repositories are not overwritten:" >&2
  echo "              git config --unset core.hooksPath" >&2
  exit 1
fi

HOOKS_DIR="$(git -C "${REPO_ROOT}" rev-parse --git-path hooks)"
if [[ "${HOOKS_DIR}" != /* ]]; then
  HOOKS_DIR="${REPO_ROOT}/${HOOKS_DIR}"
fi

mkdir -p "${HOOKS_DIR}"
for hook in pre-commit pre-push; do
  src="${SCRIPT_DIR}/${hook}"
  dst="${HOOKS_DIR}/${hook}"
  chmod +x "${src}"
  if [[ -L "${dst}" ]]; then
    current_target="$(readlink -f "${dst}" 2>/dev/null || true)"
    expected_target="$(readlink -f "${src}")"
    if [[ "${current_target}" == "${expected_target}" ]]; then
      echo "[OK] ${dst} already linked -> ${src}"
      continue
    fi
  fi
  if [[ -e "${dst}" || -L "${dst}" ]]; then
    backup="${dst}.pre-idp.$(date +%s).bak"
    mv "${dst}" "${backup}"
    echo "[BACKUP] Preserved existing hook at ${backup}"
  fi
  ln -s "${src}" "${dst}"
  echo "[INSTALLED] ${dst} -> ${src}"
done
