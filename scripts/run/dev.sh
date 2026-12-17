#!/usr/bin/env bash
# Single unified script to run the platform locally (backend, portal, or both).
# Usage: scripts/run/dev.sh   (asks what to run; an optional all|backend|portal argument skips the question for automation; optional env: DEV_NAMESPACE, ARGOCD_NAMESPACE, IDP_AUTO_YES=1)
set -Eeuo pipefail

choose_mode() {
  local answer=""
  if [[ -n "${1:-}" || ! -t 0 ]]; then
    echo "${1:-all}"
    return 0
  fi
  read -r -p "What do you want to run? [1] backend  [2] portal  [3] both (default): " answer
  case "${answer,,}" in
    1|backend) echo "backend" ;;
    2|portal) echo "portal" ;;
    ""|3|all|both) echo "all" ;;
    *) echo "invalid" ;;
  esac
}

MODE="$(choose_mode "${1:-}")"
case "${MODE}" in
  all|backend|portal) ;;
  *)
    echo "Choose 1 (backend), 2 (portal) or 3 (both)." >&2
    exit 2
    ;;
esac

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
NAMESPACE="${DEV_NAMESPACE:-dev}"
ARGOCD_NAMESPACE="${ARGOCD_NAMESPACE:-argocd}"
BINARY="${REPO_ROOT}/bin/idp-dev"
CHILD_PIDS=()

cleanup_children() {
  local pid
  for pid in "${CHILD_PIDS[@]}"; do
    kill "${pid}" 2>/dev/null || true
  done
}
trap cleanup_children EXIT INT TERM

port_listening() {
  (exec 3<>"/dev/tcp/127.0.0.1/$1") >/dev/null 2>&1
}

ask_yes_no() {
  local prompt="$1" reply=""
  if [[ "${IDP_AUTO_YES:-0}" == "1" ]]; then
    return 0
  fi
  if [[ ! -t 0 ]]; then
    return 1
  fi
  read -r -p "${prompt} [y/N]: " reply
  [[ "${reply}" =~ ^[Yy]([Ee][Ss])?$ ]]
}

start_port_forward() {
  local ns="$1" svc="$2" local_port="$3" remote_port="$4" i=0 pf_pid
  echo "[INFO] Port-forwarding ${ns}/svc/${svc} to 127.0.0.1:${local_port}..."
  kubectl -n "${ns}" port-forward "svc/${svc}" "${local_port}:${remote_port}" >/dev/null 2>&1 &
  pf_pid=$!
  CHILD_PIDS+=("${pf_pid}")
  while (( i < 20 )); do
    if port_listening "${local_port}"; then
      return 0
    fi
    if ! kill -0 "${pf_pid}" 2>/dev/null; then
      break
    fi
    sleep 0.5
    i=$((i + 1))
  done
  echo "[ERROR] Timed out waiting for port-forward ${ns}/svc/${svc} on 127.0.0.1:${local_port}." >&2
  return 1
}

prompt_external_or_install() {
  local name="$1" ns="$2" required="$3" install_hint="$4" choice=""
  if [[ ! -t 0 ]]; then
    if [[ "${required}" == "1" ]]; then
      echo "[ERROR] ${name} is required and not available. Install it (${install_hint}) or provide its env configuration." >&2
      return 1
    fi
    return 0
  fi
  read -r -p "${name} is not running or installed in ${ns}. Choose [install / external / skip]: " choice
  case "${choice}" in
    install|INSTALL)
      echo "[INFO] Install command for ${name}: ${install_hint}"
      if ask_yes_no "Run install command now?"; then
        eval "${install_hint}"
      else
        echo "[ERROR] Please install ${name} and re-run." >&2
        return 1
      fi
      ;;
    external|EXTERNAL)
      return 0
      ;;
    *)
      if [[ "${required}" == "1" ]]; then
        echo "[ERROR] ${name} is required to run the platform." >&2
        return 1
      fi
      return 0
      ;;
  esac
}

ensure_dependency() {
  local name="$1" ns="$2" svc="$3" local_port="$4" remote_port="$5" required="$6" install_hint="$7"
  if port_listening "${local_port}"; then
    return 0
  fi
  if kubectl -n "${ns}" get svc "${svc}" >/dev/null 2>&1; then
    if ask_yes_no "${name} (${ns}/svc/${svc}) is in your cluster. Start/port-forward ${name} to 127.0.0.1:${local_port} now?"; then
      start_port_forward "${ns}" "${svc}" "${local_port}" "${remote_port}"
      return $?
    fi
  fi
  prompt_external_or_install "${name}" "${ns}" "${required}" "${install_hint}"
}

credential() {
  kubectl -n "${NAMESPACE}" get secret platform-credentials -o "jsonpath={.data.$1}" | base64 -d
}

grafana_env() {
  kubectl -n "${NAMESPACE}" get "deployment/${GRAFANA_DEPLOYMENT:-grafana}" -o "jsonpath={.spec.template.spec.containers[0].env[?(@.name==\"$1\")].value}" 2>/dev/null || true
}

prepare_backend() {
  if [[ -z "${DATABASE_URL:-}" ]]; then
    ensure_dependency "PostgreSQL" "${NAMESPACE}" "postgres" 5432 5432 1 "kubectl apply -k ${REPO_ROOT}/deploy/k8s/base/storage"
    if ! port_listening 5432 && [[ -t 0 ]]; then
      read -r -p "Enter external DATABASE_URL (postgres://...): " DATABASE_URL
      export DATABASE_URL
    fi
  fi

  if [[ -z "${REDIS_ADDR:-}" ]]; then
    ensure_dependency "Redis" "${NAMESPACE}" "redis" 6379 6379 1 "kubectl apply -k ${REPO_ROOT}/deploy/k8s/base/storage"
    if port_listening 6379; then
      export REDIS_ADDR="127.0.0.1:6379"
    elif [[ -t 0 ]]; then
      read -r -p "Enter external REDIS_ADDR (host:port): " REDIS_ADDR
      export REDIS_ADDR
    fi
  fi

  local local_argocd_port="${LOCAL_ARGOCD_PORT:-8082}"
  if [[ -z "${ARGOCD_SERVER_URL:-}" ]]; then
    ensure_dependency "ArgoCD" "${ARGOCD_NAMESPACE}" "argocd-server" "${local_argocd_port}" 80 1 "kubectl create namespace ${ARGOCD_NAMESPACE} --dry-run=client -o yaml | kubectl apply -f - && kubectl apply -n ${ARGOCD_NAMESPACE} -f https://raw.githubusercontent.com/argoproj/argo-cd/stable/manifests/install.yaml"
    if port_listening "${local_argocd_port}"; then
      export ARGOCD_SERVER_URL="http://127.0.0.1:${local_argocd_port}"
    elif [[ -t 0 ]]; then
      read -r -p "Enter external ARGOCD_SERVER_URL (https://...): " ARGOCD_SERVER_URL
      export ARGOCD_SERVER_URL
    fi
  fi
  if [[ -n "${ARGOCD_SERVER_URL:-}" && -z "${ARGOCD_TOKEN:-}" && -t 0 ]]; then
    read -r -s -p "Enter ARGOCD_TOKEN (leave blank to run ArgoCD unconfigured): " ARGOCD_TOKEN
    echo ""
    export ARGOCD_TOKEN
  fi

  if [[ -z "${OTEL_EXPORTER_OTLP_ENDPOINT:-}" ]]; then
    ensure_dependency "OTel Collector" "${NAMESPACE}" "otel-collector" 4318 4318 0 "kubectl apply -k ${REPO_ROOT}/deploy/k8s/base/observability"
    if port_listening 4318; then
      export OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:4318"
    fi
  fi

  if [[ -z "${DATABASE_URL:-}" ]]; then
    local db_pw
    db_pw="$(credential POSTGRES_PASSWORD)"
    export DATABASE_PASSWORD="${db_pw}"
    export DB_PASSWORD="${db_pw}"
    export DATABASE_URL="postgres://postgres:${db_pw}@127.0.0.1:5432/idp_db?sslmode=disable"
  fi
  if [[ -z "${JWT_SECRET:-}" ]]; then
    JWT_SECRET="$(credential JWT_SECRET)"
    RBAC_BOOTSTRAP_SECRET="$(credential RBAC_BOOTSTRAP_SECRET)"
    API_PAGE_CURSOR_SECRET="$(credential API_PAGE_CURSOR_SECRET)"
    export JWT_SECRET RBAC_BOOTSTRAP_SECRET API_PAGE_CURSOR_SECRET
  fi

  "${REPO_ROOT}/scripts/migrate/migrate.sh"
  export APP_ENV=development
  export PORT="${LOCAL_API_PORT:-8090}"
  export ADMIN_PORT="${LOCAL_ADMIN_PORT:-8091}"
  export METRICS_PORT="${LOCAL_METRICS_PORT:-9091}"

  cd "${REPO_ROOT}"
  rm -f "${BINARY}"
  go build -o "${BINARY}" ./src
}

prepare_portal() {
  kubectl -n "${NAMESPACE}" scale deployment/developer-portal --replicas=0 >/dev/null 2>&1 || true
  export DEV_BOOTSTRAP_SECRET="${DEV_BOOTSTRAP_SECRET:-$(credential RBAC_BOOTSTRAP_SECRET 2>/dev/null || true)}"
  export DEV_TOOL_GRAFANA_URL="${DEV_TOOL_GRAFANA_URL:-http://localhost:3000}"
  export DEV_TOOL_GRAFANA_USER="${DEV_TOOL_GRAFANA_USER:-$(grafana_env GF_SECURITY_ADMIN_USER)}"
  export DEV_TOOL_GRAFANA_USER="${DEV_TOOL_GRAFANA_USER:-admin}"
  export DEV_TOOL_GRAFANA_PASSWORD="${DEV_TOOL_GRAFANA_PASSWORD:-$(grafana_env GF_SECURITY_ADMIN_PASSWORD)}"
  export DEV_TOOL_ARGOCD_URL="${DEV_TOOL_ARGOCD_URL:-${ARGOCD_SERVER_URL:-https://127.0.0.1:8085}}"
  export DEV_TOOL_ARGOCD_USER="${DEV_TOOL_ARGOCD_USER:-admin}"
  export DEV_TOOL_ARGOCD_PASSWORD="${DEV_TOOL_ARGOCD_PASSWORD:-$(kubectl -n "${ARGOCD_NAMESPACE}" get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' 2>/dev/null | base64 -d || true)}"
  if kubectl -n "${NAMESPACE}" get service temporal >/dev/null 2>&1; then
    export DEV_TOOL_TEMPORAL_URL="${DEV_TOOL_TEMPORAL_URL:-temporal.${NAMESPACE}.svc:7233}"
    export DEV_TOOL_TEMPORAL_NOTE="${DEV_TOOL_TEMPORAL_NOTE:-gRPC address; no login. No web UI is deployed.}"
  fi
  export NEXT_PUBLIC_BACKEND_URL=""
  if [[ -z "${BACKEND_URL:-}" ]]; then
    if port_listening "${LOCAL_API_PORT:-8090}"; then
      export BACKEND_URL="http://127.0.0.1:${LOCAL_API_PORT:-8090}"
    elif port_listening 8080; then
      export BACKEND_URL="http://127.0.0.1:8080"
    elif kubectl -n "${NAMESPACE}" get svc platform-api >/dev/null 2>&1; then
      start_port_forward "${NAMESPACE}" "platform-api" 8080 8080
      export BACKEND_URL="http://127.0.0.1:8080"
    fi
  fi
}

if [[ "${MODE}" == "backend" ]]; then
  prepare_backend
  exec "${BINARY}"
elif [[ "${MODE}" == "portal" ]]; then
  prepare_portal
  cd "${REPO_ROOT}/typescript-modules"
  exec npm run dev
else
  export BACKEND_URL="http://127.0.0.1:${LOCAL_API_PORT:-8090}"
  prepare_backend
  "${BINARY}" &
  CHILD_PIDS+=("$!")
  prepare_portal
  cd "${REPO_ROOT}/typescript-modules"
  npm run dev
fi
