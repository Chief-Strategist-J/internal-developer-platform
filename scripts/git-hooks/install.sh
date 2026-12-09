#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(git -C "${SCRIPT_DIR}" rev-parse --show-toplevel)"
HOOKS_DIR="$(git -C "${REPO_ROOT}" rev-parse --git-path hooks)"
if [[ "${HOOKS_DIR}" != /* ]]; then
  HOOKS_DIR="${REPO_ROOT}/${HOOKS_DIR}"
fi

mkdir -p "${HOOKS_DIR}"
for hook in pre-commit pre-push; do
  chmod +x "${SCRIPT_DIR}/${hook}"
  ln -sfn "${SCRIPT_DIR}/${hook}" "${HOOKS_DIR}/${hook}"
  echo "[INSTALLED] ${HOOKS_DIR}/${hook} -> ${SCRIPT_DIR}/${hook}"
done
