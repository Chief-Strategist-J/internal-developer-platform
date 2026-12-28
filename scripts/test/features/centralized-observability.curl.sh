#!/usr/bin/env bash
# Centralized observability: GET /api/v1/observability/logs and /api/v1/observability/traces/{traceId}.
# Contract: src/api/contracts/openapi/centralized-observability/v1/openapi.yaml.
# The per-application endpoints (/apps/{appId}/health|metrics|logs|alerts, /docker/hosts/{hostId}/metrics) belong to the Docker
# application program and have no backend yet: not exercised.
# Loki and Tempo are external systems; when they are not reachable the contract answers 503 and the check says so.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init centralized-observability

O=/api/v1/observability
FROM="$(iso_ago 1h)"
TO="$(iso_in 0s)"

echo "== unauthenticated and validation"
unauth GET "${O}/logs"
unauth GET "${O}/traces/$(printf '%032x' "${RUN}")"
call 400 GET "${O}/logs?traceId=not-a-trace-id"
expect_problem
call 400 GET "${O}/logs?unknownParam=1"
expect_problem
call 400 GET "${O}/logs?service=orders-api&service=payments-api"
call 400 GET "${O}/logs?from=yesterday"
call 400 GET "${O}/logs?from=${TO}&to=${FROM}"
call 400 GET "${O}/logs?limit=0"
call 400 GET "${O}/logs?cursor=forged.cursor"
call 400 GET "${O}/traces/not-hex"
expect_problem

echo "== logs (Loki)"
external "Loki" "log backend not reachable from the API" GET "${O}/logs?service=orders-api&level=error&q=timeout&from=${FROM}&to=${TO}&limit=20" "200 503"
if [[ "${CODE}" == "200" ]]; then
  expect_envelope
  expect_page
fi

echo "== traces (Tempo): look up the trace of an API call made by this run"
call 200 GET /api/v1/auth/me
TRACE="$(hdr X-Trace-Id)"
sleep 3
external "Tempo" "trace backend not reachable from the API" GET "${O}/traces/${TRACE}" "200 404 503"
if [[ "${CODE}" == "200" ]]; then
  expect_envelope
  expect '.data | length > 0' "trace has spans"
fi
call 404 GET "${O}/traces/$(printf '%032x' $((RUN + 7)))"

echo "== per-application observability & docker host metrics"
OBS_APP_ID="app_$(printf '%s' "${RUN}" | sha256sum | cut -c1-26)"
OBS_HOST_ID="host_$(printf '%s' "${RUN}" | sha256sum | cut -c1-26)"
unauth GET "/api/v1/apps/${OBS_APP_ID}/health"
unauth GET "/api/v1/apps/${OBS_APP_ID}/metrics"
unauth GET "/api/v1/apps/${OBS_APP_ID}/logs"
unauth GET "/api/v1/apps/${OBS_APP_ID}/alerts"
unauth GET "/api/v1/docker/hosts/${OBS_HOST_ID}/metrics"

call "400 503" GET "/api/v1/apps/not-an-app-id/health"
call "400 503" GET "/api/v1/docker/hosts/not-a-host-id/metrics"

external "Prometheus / App Health" "centralized_observability.enabled=false or Prometheus/appLookup unavailable" GET "/api/v1/apps/${OBS_APP_ID}/health" "200 404 503"
if [[ "${CODE}" == "200" ]]; then
  expect_envelope
  expect_keys '.data' appId status environments observedAt
fi

external "Prometheus / App Metrics" "centralized_observability.enabled=false or Prometheus/appLookup unavailable" GET "/api/v1/apps/${OBS_APP_ID}/metrics?stepSeconds=60" "200 404 503"
if [[ "${CODE}" == "200" ]]; then
  expect_envelope
  expect_keys '.data' appId window series
fi

external "Loki / App Logs" "centralized_observability.enabled=false or Loki/appLookup unavailable" GET "/api/v1/apps/${OBS_APP_ID}/logs" "200 404 503"
if [[ "${CODE}" == "200" ]]; then
  expect_envelope
  expect '.data.items | type == "array"' "app logs returns items array"
fi

external "Prometheus / App Alerts" "centralized_observability.enabled=false or Prometheus/appLookup unavailable" GET "/api/v1/apps/${OBS_APP_ID}/alerts" "200 404 503"
if [[ "${CODE}" == "200" ]]; then
  expect_envelope
  expect '.data.items | type == "array"' "app alerts returns items array"
fi

external "Docker Host Metrics" "centralized_observability.enabled=false or Docker host metrics unavailable" GET "/api/v1/docker/hosts/${OBS_HOST_ID}/metrics?stepSeconds=60" "200 404 503"
if [[ "${CODE}" == "200" ]]; then
  expect_envelope
  expect_keys '.data' hostId window series
fi
echo "== mesh telemetry (Prometheus, Tempo, Loki)"
MC=/api/v1/clusters/local/mesh
W="from=${FROM}&to=${TO}"
SVC="$(printf 'istio-system/istiod' | base64 -w0 | tr '+/' '-_' | tr -d '=')"
MESH_SERIES="observability/overview observability/traffic observability/latency observability/errors observability/throughput observability/connections observability/services/${SVC}/metrics services/${SVC}/metrics"
MESH_LISTS="observability/traces observability/services/${SVC}/versions services/${SVC}/traces services/${SVC}/logs"
for p in ${MESH_SERIES} ${MESH_LISTS} observability/topology; do
  unauth GET "${MC}/${p}?${W}"
  call 400 GET "${MC}/${p}"
  expect_problem
  call 404 GET "/api/v1/clusters/no-such-cluster/mesh/${p}?${W}"
  call 400 GET "${MC}/${p}?${W}&unknownParam=1"
done
call 400 GET "${MC}/observability/traffic?from=${TO}&to=${FROM}"
call 404 GET "${MC}/services/not-an-id/metrics?${W}"
call 400 GET "${MC}/observability/traffic?${W}&stepSeconds=0"
for p in ${MESH_SERIES}; do
  external "Prometheus" "Prometheus not reachable from the API" GET "${MC}/${p}?${W}" "200 503"
  if [[ "${CODE}" == "200" ]]; then
    expect_envelope
    expect '.data.series | type == "array"' "series array"
  fi
done
external "Prometheus" "Prometheus not reachable from the API" GET "${MC}/observability/topology?${W}" "200 503"
if [[ "${CODE}" == "200" ]]; then
  expect '(.data.nodes | type == "array") and (.data.edges | type == "array")' "topology arrays"
fi
for p in ${MESH_LISTS}; do
  external "Prometheus, Tempo or Loki" "telemetry store not reachable from the API" GET "${MC}/${p}?${W}" "200 503"
  if [[ "${CODE}" == "200" ]]; then
    expect_envelope
    expect_page
  fi
done
call 404 GET "${MC}/observability/traces/$(printf '%032x' $((RUN + 9)))"
cc_finish
