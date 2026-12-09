#!/usr/bin/env bash
set -euo pipefail

SCRIPT_PATH="$(readlink -f "${BASH_SOURCE[0]}")"
SCRIPT_DIR="$(cd "$(dirname "${SCRIPT_PATH}")" && pwd)"
# shellcheck source=./lib.sh
source "${SCRIPT_DIR}/lib.sh"

ensure_no_shared_hooks_path() {
  local repo_root="$1"
  local shared_hooks_path
  shared_hooks_path="$(git -C "${repo_root}" config --get core.hooksPath || true)"
  if [[ -n "${shared_hooks_path}" ]]; then
    fail_hook "Git config 'core.hooksPath' is set to '${shared_hooks_path}'." \
      "            Unset it so other repositories are not affected: git config --unset core.hooksPath"
    return 1
  fi
}

resolve_hooks_dir() {
  local repo_root="$1"
  local hooks_dir
  hooks_dir="$(git -C "${repo_root}" rev-parse --git-path hooks)"
  if [[ "${hooks_dir}" != /* ]]; then
    hooks_dir="${repo_root}/${hooks_dir}"
  fi
  echo "${hooks_dir}"
}

install_single_hook() {
  local script_dir="$1"
  local hooks_dir="$2"
  local hook_name="$3"
  local src dst current_target expected_target backup

  src="${script_dir}/${hook_name}"
  dst="${hooks_dir}/${hook_name}"
  chmod +x "${src}"

  if [[ -L "${dst}" ]]; then
    current_target="$(readlink -f "${dst}" 2>/dev/null || true)"
    expected_target="$(readlink -f "${src}")"
    if [[ "${current_target}" == "${expected_target}" ]]; then
      echo "[OK] ${dst} already linked -> ${src}"
      return 0
    fi
  fi

  if [[ -e "${dst}" || -L "${dst}" ]]; then
    backup="${dst}.pre-idp.$(date +%s).bak"
    mv "${dst}" "${backup}"
    echo "[BACKUP] Preserved existing hook at ${backup}"
  fi

  ln -s "${src}" "${dst}"
  echo "[INSTALLED] ${dst} -> ${src}"
}

main() {
  local repo_root hooks_dir hook_name
  repo_root="$(git -C "${SCRIPT_DIR}" rev-parse --show-toplevel)"
  ensure_no_shared_hooks_path "${repo_root}"
  hooks_dir="$(resolve_hooks_dir "${repo_root}")"

  mkdir -p "${hooks_dir}"
  chmod +x "${SCRIPT_DIR}/lib.sh"
  for hook_name in pre-commit pre-push; do
    install_single_hook "${SCRIPT_DIR}" "${hooks_dir}" "${hook_name}"
  done
}

main "$@"
