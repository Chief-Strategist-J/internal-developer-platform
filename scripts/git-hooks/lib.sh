#!/usr/bin/env bash

fail_hook() {
  local message="$1"
  local hint="${2:-}"
  echo "[HOOK FAIL] ${message}" >&2
  if [[ -n "${hint}" ]]; then
    printf '%b\n' "${hint}" >&2
  fi
  return 1
}

require_tool() {
  local tool="$1"
  local install_hint="$2"
  if ! command -v "${tool}" >/dev/null 2>&1; then
    fail_hook "Required tool '${tool}' is not installed." "            ${install_hint}"
    return 1
  fi
}

expand_tilde() {
  local path="$1"
  echo "${path/#\~/$HOME}"
}

is_protected_branch() {
  local branch="$1"
  [[ "${branch}" == "main" || "${branch}" == "master" ]]
}

matches_any_file() {
  local file_list="$1"
  local pattern="$2"
  [[ -n "${file_list}" ]] && printf '%s\n' "${file_list}" | grep -E "${pattern}" >/dev/null
}

ensure_ssh_allowed_signers() {
  local signers_file
  signers_file="$(git config gpg.ssh.allowedSignersFile 2>/dev/null || true)"
  signers_file="$(expand_tilde "${signers_file}")"
  if [[ -z "${signers_file}" || ! -f "${signers_file}" ]]; then
    fail_hook "gpg.ssh.allowedSignersFile must be configured and exist for SSH signature verification."
    return 1
  fi
}

ensure_local_signing_configured() {
  local gpgsign signkey gpgfmt expanded_key
  gpgsign="$(git config --bool commit.gpgsign 2>/dev/null || echo "false")"
  signkey="$(git config user.signingkey 2>/dev/null || true)"
  gpgfmt="$(git config gpg.format 2>/dev/null || echo "openpgp")"

  if [[ "${gpgsign}" != "true" || -z "${signkey}" ]]; then
    fail_hook "Signed commits are required (protect-main: required_signatures)." \
      "            git config --global gpg.format ssh\n            git config --global user.signingkey ~/.ssh/id_ed25519.pub\n            git config --global commit.gpgsign true"
    return 1
  fi

  if [[ "${gpgfmt}" == "ssh" ]]; then
    expanded_key="$(expand_tilde "${signkey}")"
    [[ -f "${expanded_key}" ]] || { fail_hook "SSH signing key file not found: ${expanded_key}"; return 1; }
    return 0
  fi

  gpg --list-secret-keys "${signkey}" >/dev/null 2>&1 || {
    fail_hook "GPG secret key '${signkey}' not found in keyring."
    return 1
  }
}

run_go_contracts_gate() {
  local snapshot_dir="$1"
  (
    cd "${snapshot_dir}"
    bash scripts/check/check-all-contracts.sh
  )
}

run_go_full_suite() {
  local snapshot_dir="$1"
  (
    cd "${snapshot_dir}"
    go mod verify
    go test -vet=all -race -timeout 300s ./...
  )
}

# Tests the packages holding the changed .go files, plus every package that depends on them.
run_go_targeted_tests() {
  local snapshot_dir="$1"
  shift
  (
    cd "${snapshot_dir}"
    local dir changed="" packages
    for dir in "$@"; do
      compgen -G "${dir}/*.go" >/dev/null || continue
      changed+=" $(go list "./${dir}")"
    done
    [[ -n "${changed}" ]] || return 0
    packages="$(go list -f '{{.ImportPath}} {{join .Deps " "}} {{join .TestImports " "}} {{join .XTestImports " "}}' ./... |
      awk -v changed="${changed}" 'BEGIN { split(changed, c, " "); for (i in c) want[c[i]] = 1 } { for (i = 1; i <= NF; i++) if ($i in want) { print $1; next } }')"
    echo "[HOOK] Testing $(wc -l <<< "${packages}") affected Go package(s)..."
    # shellcheck disable=SC2086
    go test -vet=all -race -timeout 300s ${packages}
  )
}

run_kustomize_checks() {
  local snapshot_dir="$1"
  require_tool kubectl "Install kubectl and ensure kustomize validation is available."
  (
    cd "${snapshot_dir}"
    kubectl kustomize deploy/k8s/base/observability >/dev/null
    kubectl kustomize deploy/k8s/base/apps >/dev/null
    kubectl kustomize deploy/k8s/overlays/dev >/dev/null
  )
}
