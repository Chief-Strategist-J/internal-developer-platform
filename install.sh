#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
mkdir -p "${HOME}/.local/bin"

echo "Building global Go CLI binary: ${HOME}/.local/bin/idp"
(cd "${ROOT_DIR}" && go build -o "${HOME}/.local/bin/idp" ./src/cmd/idp)

if [[ -w /usr/local/bin ]]; then
    cp "${HOME}/.local/bin/idp" /usr/local/bin/idp
    echo "Installed system-wide binary: /usr/local/bin/idp"
fi
echo "Installed: ${HOME}/.local/bin/idp"
