#!/usr/bin/env bash
# Single unified script to run the platform locally (backend, portal, or both).
# Usage: scripts/run/dev.sh   (asks what to run; an optional all|backend|portal argument skips the question for automation; optional env: DEV_NAMESPACE, ARGOCD_NAMESPACE, DEPS_MODE=local|cloud)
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
PROBE_POSTGRES='\x00\x00\x00\x08\x04\xd2\x16\x2f'
PROBE_REDIS='PING\r\n'
PROBE_HTTP='GET / HTTP/1.0\r\n\r\n'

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

port_responds() {
  local port="$1" probe="$2"
  timeout 4 bash -c 'exec 3<>"/dev/tcp/127.0.0.1/$1"; printf "$2" >&3; read -r -t 3 -n 1 -u 3 _' _ "${port}" "${probe}" >/dev/null 2>&1
}

stop_stale_forward() {
  local port="$1" pid cmd i=0
  pid="$(ss -ltnpH "sport = :${port}" 2>/dev/null | sed -n 's/.*pid=\([0-9]\+\).*/\1/p' | head -n 1)"
  [[ -n "${pid}" ]] || return 1
  cmd="$(tr '\0' ' ' < "/proc/${pid}/cmdline" 2>/dev/null || true)"
  [[ "${cmd}" == *kubectl*port-forward* ]] || return 1
  kill -CONT "${pid}" 2>/dev/null || true
  kill -KILL "${pid}" 2>/dev/null || true
  while port_listening "${port}" && (( i < 10 )); do
    sleep 0.3
    i=$((i + 1))
  done
  ! port_listening "${port}"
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

credential() {
  local secret_name="${2:-platform-credentials}"
  kubectl -n "${NAMESPACE}" get secret "${secret_name}" -o "jsonpath={.data.$1}" | base64 -d
}

grafana_env() {
  kubectl -n "${NAMESPACE}" get "deployment/${GRAFANA_DEPLOYMENT:-grafana}" -o "jsonpath={.spec.template.spec.containers[0].env[?(@.name==\"$1\")].value}" 2>/dev/null || true
}

choose_deps() {
  local answer=""
  case "${DEPS_MODE:-}" in
    local|cloud) echo "${DEPS_MODE}"; return 0 ;;
  esac
  if [[ ! -t 0 ]]; then
    echo "local"
    return 0
  fi
  read -r -p "Use local or cloud dependencies? [1] local (default)  [2] cloud: " answer
  case "${answer,,}" in
    ""|1|local) echo "local" ;;
    2|cloud) echo "cloud" ;;
    *) echo "invalid" ;;
  esac
}

require_external() {
  local name="$1" var="$2" hint="$3" required="$4" secret="${5:-0}" value="" flags="-r"
  if [[ -n "${!var:-}" ]]; then
    return 0
  fi
  [[ "${secret}" == "1" ]] && flags="-r -s"
  # shellcheck disable=SC2086
  read ${flags} -p "Enter ${name} (${hint}): " value
  [[ "${secret}" == "1" ]] && echo ""
  if [[ -z "${value}" && "${required}" == "1" ]]; then
    echo "[ERROR] ${name} is required for cloud dependencies." >&2
    return 1
  fi
  if [[ -n "${value}" ]]; then
    export "${var}=${value}"
  fi
}

local_dependency() {
  local name="$1" ns="$2" svc="$3" local_port="$4" remote_port="$5" required="$6" probe="$7"
  if port_listening "${local_port}"; then
    if port_responds "${local_port}" "${probe}"; then
      return 0
    fi
    echo "[WARN] 127.0.0.1:${local_port} accepts connections but ${name} does not answer (stale or suspended port-forward). Restarting it..." >&2
    if ! stop_stale_forward "${local_port}"; then
      echo "[ERROR] Something other than a kubectl port-forward holds 127.0.0.1:${local_port} and ${name} does not answer. Stop it and retry." >&2
      return 1
    fi
  fi
  if kubectl -n "${ns}" get svc "${svc}" >/dev/null 2>&1; then
    start_port_forward "${ns}" "${svc}" "${local_port}" "${remote_port}"
    return $?
  fi
  if [[ "${required}" == "1" ]]; then
    echo "[ERROR] ${name} is not available locally (no ${ns}/svc/${svc} and nothing on 127.0.0.1:${local_port}). Start it with 'idp start' or choose cloud." >&2
    return 1
  fi
  return 0
}

local_build_settings() {
  local node
  node="$(docker ps --format '{{.Names}}' 2>/dev/null | grep -m1 -- '-control-plane$' || true)"
  export BUILD_SERVER_ENABLED="${BUILD_SERVER_ENABLED:-true}"
  export BUILD_SERVER_EXECUTOR="${BUILD_SERVER_EXECUTOR:-host}"
  export BUILD_HOST_ALLOWED_ENVIRONMENTS="${BUILD_HOST_ALLOWED_ENVIRONMENTS:-development}"
  export BUILD_IMAGE_REPOSITORY_PREFIX="${BUILD_IMAGE_REPOSITORY_PREFIX:-idp-local}"
  export BUILD_CLUSTER_NODE_CONTAINER="${BUILD_CLUSTER_NODE_CONTAINER:-${node}}"
  # snap Docker cannot read /tmp or dot-folders, so unpack builds in a plain folder inside the repo
  export BUILD_WORKSPACE_ROOT="${BUILD_WORKSPACE_ROOT:-${REPO_ROOT}/build-workspace}"
  mkdir -p "${BUILD_WORKSPACE_ROOT}"
  echo "[INFO] Local build on this machine is on: images are built with Docker here and loaded into '${BUILD_CLUSTER_NODE_CONTAINER:-no cluster node found}' (prefix ${BUILD_IMAGE_REPOSITORY_PREFIX}). Set BUILD_SERVER_ENABLED=false to turn it off."
}

TOOLS_CHOSEN=""

choose_tools() {
  [[ -z "${TOOLS_CHOSEN}" ]] || return 0
  local answer="" n
  if [[ -n "${DEV_TOOLS:-}" || ! -t 0 ]]; then
    TOOLS_CHOSEN=" ${DEV_TOOLS:-all} "
    TOOLS_CHOSEN="${TOOLS_CHOSEN//,/ }"
    return 0
  fi
  echo "Which tools do you want to see while it runs?"
  echo "  [1] Grafana      logs, traces and dashboards"
  echo "  [2] Prometheus   metrics"
  echo "  [3] Argo CD      GitOps sync status"
  read -r -p "Numbers separated by spaces, Enter for all, 0 for none: " answer
  TOOLS_CHOSEN=" none "
  [[ -z "${answer}" ]] && TOOLS_CHOSEN=" all "
  for n in ${answer//,/ }; do
    case "${n}" in
      1) TOOLS_CHOSEN+="grafana " ;;
      2) TOOLS_CHOSEN+="prometheus " ;;
      3) TOOLS_CHOSEN+="argocd " ;;
    esac
  done
}

tool_wanted() {
  choose_tools
  [[ "${TOOLS_CHOSEN}" == *" all "* || "${TOOLS_CHOSEN}" == *" $1 "* ]]
}

forward_observability() {
  local grafana_port="${LOCAL_GRAFANA_PORT:-3000}" prometheus_port="${LOCAL_PROMETHEUS_PORT:-9090}"
  if tool_wanted grafana; then
    local_dependency "Grafana" "${NAMESPACE}" "grafana" "${grafana_port}" 3000 0 "${PROBE_HTTP}" || true
    if port_listening "${grafana_port}"; then
      export DEV_TOOL_GRAFANA_URL="${DEV_TOOL_GRAFANA_URL:-http://localhost:${grafana_port}}"
      echo "[INFO] Grafana:    http://localhost:${grafana_port}  (logs, traces and dashboards)"
    else
      echo "[WARN] Grafana is not running in namespace '${NAMESPACE}'. Deploy the observability stack with 'idp start'." >&2
    fi
  fi
  if tool_wanted prometheus; then
    local_dependency "Prometheus" "${NAMESPACE}" "prometheus" "${prometheus_port}" 9090 0 "${PROBE_HTTP}" || true
    if port_listening "${prometheus_port}"; then
      echo "[INFO] Prometheus: http://localhost:${prometheus_port}"
    else
      echo "[WARN] Prometheus is not running in namespace '${NAMESPACE}'." >&2
    fi
  fi
}

prepare_local_dependencies() {
  local argocd_port="${LOCAL_ARGOCD_PORT:-8082}"
  local_build_settings
  forward_observability
  if [[ -z "${KUBECONFIG:-}" && -f "${HOME}/.kube/config" ]]; then
    export KUBECONFIG="${HOME}/.kube/config"
  fi
  if [[ -z "${KUBERNETES_API_URL:-}" ]] && command -v kubectl >/dev/null 2>&1; then
    local k8s_server
    k8s_server="$(kubectl config view --minify -o jsonpath='{.clusters[0].cluster.server}' 2>/dev/null || true)"
    if [[ -n "${k8s_server}" ]]; then
      export KUBERNETES_API_URL="${k8s_server}"
    fi
  fi
  if [[ -z "${DATABASE_URL:-}" ]]; then
    local_dependency "PostgreSQL" "${NAMESPACE}" "postgres" 5432 5432 1 "${PROBE_POSTGRES}"
  fi
  if [[ -z "${REDIS_ADDR:-}" ]]; then
    local_dependency "Redis" "${NAMESPACE}" "redis" 6379 6379 1 "${PROBE_REDIS}"
    export REDIS_ADDR="127.0.0.1:6379"
  fi
  if [[ -z "${ARGOCD_SERVER_URL:-}" ]] && tool_wanted argocd && local_dependency "ArgoCD" "${ARGOCD_NAMESPACE}" "argocd-server" "${argocd_port}" 80 0 "${PROBE_HTTP}" && port_listening "${argocd_port}"; then
    export ARGOCD_SERVER_URL="http://127.0.0.1:${argocd_port}"
  fi
  if [[ -z "${OTEL_EXPORTER_OTLP_ENDPOINT:-}" ]] && local_dependency "OTel Collector" "${NAMESPACE}" "otel-collector" 4318 4318 0 "${PROBE_HTTP}" && port_listening 4318; then
    export OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:4318"
  fi
}

prepare_cloud_dependencies() {
  require_external "DATABASE_URL" DATABASE_URL "postgres://..." 1
  require_external "REDIS_ADDR" REDIS_ADDR "host:port" 1
  require_external "JWT_SECRET" JWT_SECRET "secret" 1 1
  require_external "RBAC_BOOTSTRAP_SECRET" RBAC_BOOTSTRAP_SECRET "secret" 1 1
  require_external "API_PAGE_CURSOR_SECRET" API_PAGE_CURSOR_SECRET "secret" 1 1
  require_external "ARGOCD_SERVER_URL" ARGOCD_SERVER_URL "https://..., blank to skip ArgoCD" 0
  if [[ -n "${ARGOCD_SERVER_URL:-}" ]]; then
    require_external "ARGOCD_TOKEN" ARGOCD_TOKEN "blank to run ArgoCD unconfigured" 0 1
  fi
  require_external "OTEL_EXPORTER_OTLP_ENDPOINT" OTEL_EXPORTER_OTLP_ENDPOINT "blank to skip" 0
}

prepare_backend() {
  DEPS="$(choose_deps)"
  case "${DEPS}" in
    local) prepare_local_dependencies ;;
    cloud) prepare_cloud_dependencies ;;
    *)
      echo "Choose 1 (local) or 2 (cloud)." >&2
      exit 2
      ;;
  esac

  if [[ -z "${DATABASE_URL:-}" ]]; then
    local db_pw
    db_pw="$(credential POSTGRES_PASSWORD)"
    if [[ -z "${db_pw}" ]]; then
      db_pw="$(credential POSTGRES_PASSWORD postgres-credentials)"
    fi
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
  if [[ "${DEPS:-local}" == "local" ]]; then
    forward_observability
    if [[ -z "${OTEL_EXPORTER_OTLP_ENDPOINT:-}" ]] && local_dependency "OTel Collector" "${NAMESPACE}" "otel-collector" 4318 4318 0 "${PROBE_HTTP}" && port_listening 4318; then
      export OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:4318"
    fi
  fi
  export APP_BUILD_REVISION="${APP_BUILD_REVISION:-$(git -C "${REPO_ROOT}" rev-parse HEAD)}"
  export DEV_TOOL_GRAFANA_URL="${DEV_TOOL_GRAFANA_URL:-http://localhost:${LOCAL_GRAFANA_PORT:-3000}}"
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
