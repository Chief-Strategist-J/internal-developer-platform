#!/usr/bin/env bash
# Run the developer portal from this checkout with hot reload, against the backend that `idp start` forwards.
# Usage: scripts/run/portal-dev.sh   (optional env: DEV_NAMESPACE, default dev)
set -Eeuo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
NAMESPACE="${DEV_NAMESPACE:-dev}"

# The in-cluster portal would compete for the same port.
kubectl -n "${NAMESPACE}" scale deployment/developer-portal --replicas=0

DEV_BOOTSTRAP_SECRET="$(kubectl -n "${NAMESPACE}" get secret platform-credentials -o jsonpath='{.data.RBAC_BOOTSTRAP_SECRET}' | base64 -d)"
export DEV_BOOTSTRAP_SECRET
# Empty means the browser uses the portal's own /api proxy; the backend allows no cross-origin calls from it.
export NEXT_PUBLIC_BACKEND_URL=""
cd "${REPO_ROOT}/typescript-modules"
exec npm run dev
