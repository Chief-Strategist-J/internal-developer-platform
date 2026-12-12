#!/usr/bin/env bash
# Run the local backend and portal together; Ctrl-C stops both.
set -Eeuo pipefail

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export BACKEND_URL="http://127.0.0.1:${LOCAL_API_PORT:-8090}"

"${DIR}/backend-dev.sh" &
BACKEND_PID=$!
trap 'kill "${BACKEND_PID}" 2>/dev/null || true' EXIT

"${DIR}/portal-dev.sh"
