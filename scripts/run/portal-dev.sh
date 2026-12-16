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
# Tool logins for the portal's Dev tools menu, read from the cluster so nothing is stored in the repo.
ARGOCD_NAMESPACE="${ARGOCD_NAMESPACE:-argocd}"
GRAFANA_DEPLOYMENT="${GRAFANA_DEPLOYMENT:-grafana}"
grafana_env() { kubectl -n "${NAMESPACE}" get "deployment/${GRAFANA_DEPLOYMENT}" -o "jsonpath={.spec.template.spec.containers[0].env[?(@.name==\"$1\")].value}" 2>/dev/null || true; }
export DEV_TOOL_GRAFANA_URL="${DEV_TOOL_GRAFANA_URL:-http://localhost:3000}"
export DEV_TOOL_GRAFANA_USER="${DEV_TOOL_GRAFANA_USER:-$(grafana_env GF_SECURITY_ADMIN_USER)}"
export DEV_TOOL_GRAFANA_USER="${DEV_TOOL_GRAFANA_USER:-admin}" # Grafana's built-in default account
export DEV_TOOL_GRAFANA_PASSWORD="${DEV_TOOL_GRAFANA_PASSWORD:-$(grafana_env GF_SECURITY_ADMIN_PASSWORD)}"
export DEV_TOOL_ARGOCD_URL="${DEV_TOOL_ARGOCD_URL:-https://127.0.0.1:8085}"
export DEV_TOOL_ARGOCD_USER="${DEV_TOOL_ARGOCD_USER:-admin}" # Argo CD's built-in account
export DEV_TOOL_ARGOCD_PASSWORD="${DEV_TOOL_ARGOCD_PASSWORD:-$(kubectl -n "${ARGOCD_NAMESPACE}" get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' 2>/dev/null | base64 -d || true)}"
if kubectl -n "${NAMESPACE}" get service temporal >/dev/null 2>&1; then
  export DEV_TOOL_TEMPORAL_URL="${DEV_TOOL_TEMPORAL_URL:-temporal.${NAMESPACE}.svc:7233}"
  export DEV_TOOL_TEMPORAL_NOTE="${DEV_TOOL_TEMPORAL_NOTE:-gRPC address; no login. No web UI is deployed.}"
fi
# Empty means the browser uses the portal's own /api proxy; the backend allows no cross-origin calls from it.
export NEXT_PUBLIC_BACKEND_URL=""

PF_PID=""
cleanup_portal_forward() {
  if [[ -n "${PF_PID}" ]]; then
    kill "${PF_PID}" 2>/dev/null || true
  fi
}
trap cleanup_portal_forward EXIT INT TERM

port_listening() {
  (exec 3<>"/dev/tcp/127.0.0.1/$1") >/dev/null 2>&1
}

if [[ -z "${BACKEND_URL:-}" ]]; then
  if port_listening 8080; then
    export BACKEND_URL="http://127.0.0.1:8080"
  elif port_listening 8090; then
    export BACKEND_URL="http://127.0.0.1:8090"
  elif kubectl -n "${NAMESPACE}" get svc platform-api >/dev/null 2>&1; then
    echo "[INFO] Port-forwarding svc/platform-api (${NAMESPACE}) to 127.0.0.1:8080 for BACKEND_URL..."
    kubectl -n "${NAMESPACE}" port-forward svc/platform-api 8080:8080 >/dev/null 2>&1 &
    PF_PID=$!
    i=0
    while (( i < 20 )); do
      if port_listening 8080 || ! kill -0 "${PF_PID}" 2>/dev/null; then
        break
      fi
      sleep 0.5
      i=$((i + 1))
    done
    export BACKEND_URL="http://127.0.0.1:8080"
  fi
fi

cd "${REPO_ROOT}/typescript-modules"
if [[ -n "${PF_PID}" ]]; then
  npm run dev
else
  exec npm run dev
fi
