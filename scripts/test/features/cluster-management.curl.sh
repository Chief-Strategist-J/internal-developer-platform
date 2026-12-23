#!/usr/bin/env bash
# Cluster management (kubernetes-workload-provisioning): /api/v1/cluster/* (legacy), /api/v1/clusters/{clusterId}/*.
# Contract: src/api/contracts/openapi/kubernetes-workload-provisioning/v1/openapi.yaml + json-schema/kubernetes-workload-provisioning/v1.
# Creates a throwaway namespace acme-orders-<run> on the target cluster and removes it at the end.
# Optional env: CLUSTER_ID (default "default"), CLUSTER_ALLOW_NODE_MUTATION=1 to cordon/uncordon the first node.
# Docker host APIs under /api/v1/docker/* are in the contract but have no backend yet: no checks here.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init cluster-management

CL="${CLUSTER_ID:-default}"
B="/api/v1/clusters/${CL}"
NS="acme-orders-${RUN}"
APP="orders-api"
IMAGE="ghcr.io/stefanprodan/podinfo:6.7.1"

echo "== 1. unauthenticated, forbidden, wrong tenant, unknown cluster"
unauth GET /api/v1/clusters
unauth GET /api/v1/cluster/overview
unauth GET "${B}/health"
unauth POST "${B}/namespaces" "{\"name\":\"${NS}\"}"
call 200 GET /api/v1/clusters
expect_envelope
call 403 GET "${B}/health" "" "" auth "" "X-Tenant-Id: some-other-tenant"
expect '.code == "TENANT_MISMATCH"' "tenant header differing from the credential is TENANT_MISMATCH"
call "403" POST "${B}/namespaces" "{\"name\":\"${NS}\"}" "" developer
expect_problem
call 404 GET "/api/v1/clusters/does-not-exist-${RUN}/health"
expect_problem

echo "== 2. connectivity (live Kubernetes API)"
call "200 503" POST "${B}/connect"
READ="200"
if [[ "${CODE}" == "200" ]] && [[ "$(field '.data.reachable')" == "true" ]]; then
  expect_envelope
  expect_keys .data clusterId connected reachable serverVersion platform provider latencyMs checkedAt
else
  note "cluster ${CL} is not reachable from the API; read operations are expected to fail closed with 503 and the write flows are skipped"
  READ="503"
fi
call "200 $READ" POST "${B}/refresh"

echo "== 3. cluster-wide reads"
legacy=(overview nodes namespaces network/services network/ingresses network/policies volumes/claims volumes/persistent-volumes volumes/storage-classes workloads pods autoscalers events)
for r in "${legacy[@]}"; do
  call "${READ}" GET "/api/v1/cluster/${r}?limit=5"
  [[ "${CODE}" != "200" ]] || expect_envelope
done
call "${READ} 404" GET "/api/v1/cluster/apps/footprint?service=${APP}&namespace=${NS}"
call 400 GET "/api/v1/cluster/nodes?limit=0"
expect_problem
call 400 GET "/api/v1/cluster/nodes?cursor=forged.cursor"
expect_problem
call "${READ}" GET "/api/v1/cluster/overview"
[[ "${CODE}" != "200" ]] || expect_keys .data identity health partial
etag="$(hdr ETag)"
[[ "${CODE}" != "200" || -z "${etag}" ]] || call 304 GET /api/v1/cluster/overview "" "" auth "" "If-None-Match: ${etag}"

for r in health version capabilities events nodes namespaces workloads pods services ingresses network-policies endpoints storage/classes storage/persistent-volumes storage/persistent-volume-claims config-maps secrets; do
  call "${READ}" GET "${B}/${r}?limit=5"
  if [[ "${CODE}" == "200" ]]; then expect_envelope; fi
done
call "${READ}" GET "${B}/health"
[[ "${CODE}" != "200" ]] || expect_keys .data clusterId status reachable nodesReady nodesNotReady podsByPhase warningEvents components partial checkedAt
etag="$(hdr ETag)"
[[ "${CODE}" != "200" || -z "${etag}" ]] || call "200 304" GET "${B}/health" "" "" auth "" "If-None-Match: ${etag}"
call "${READ}" GET "${B}/capabilities"
[[ "${CODE}" != "200" ]] || expect_keys .data clusterId groups truncated partial
call "${READ}" GET "${B}/nodes?limit=1"
[[ "${CODE}" != "200" ]] || expect_keys .data.items name roles ready schedulable kubeletVersion capacity allocatable taints
call "${READ}" GET "${B}/storage/classes"
[[ "${CODE}" != "200" ]] || expect_keys .data.items name provisioner reclaimPolicy volumeBindingMode allowVolumeExpansion isDefault
SC="$(field '[.data.items[]? | select(.isDefault == true)][0].name // .data.items[0].name // empty' 2>/dev/null || true)"
call 400 GET "${B}/pods?phase=Exploded"
expect_problem
call 400 GET "${B}/workloads?kind=Sandwich"
expect_problem

echo "== 4. cluster metadata (optimistic concurrency)"
call "${READ} 200" GET "${B}"
if [[ "${CODE}" == "200" ]]; then
  expect_envelope
  expect_keys .data id name displayName environment provider serverVersion reachable status labels annotations version createdAt updatedAt
  etag="$(hdr ETag)"
  patch="{\"annotations\":{\"platform.acme-corp.io/last-verified\":\"$(iso_ago 0s)\"}}"
  call 428 PATCH "${B}" "${patch}"
  expect_problem
  call 412 PATCH "${B}" "${patch}" '"0"'
  expect_problem
  call 200 PATCH "${B}" "${patch}" "${etag}"
  expect_keys .data id version
  call 400 PATCH "${B}" '{"labels":"not-a-map"}' "$(hdr ETag)"
  expect_problem
fi

echo "== 5. namespaces"
call "${READ}" GET "${B}/namespaces"
if [[ "${READ}" == "200" ]]; then
  call 400 POST "${B}/namespaces" '{"name":"Orders_Prod"}'
  expect_problem
  call 400 POST "${B}/namespaces" '{"name":"acme-dry-run","unknownField":true}'
  call "200 201" POST "${B}/namespaces?dryRun=true" "{\"name\":\"${NS}\",\"labels\":{\"team\":\"orders\"}}"
  call 400 POST "${B}/namespaces?dryRun=maybe" "{\"name\":\"${NS}\"}"
  replay 201 POST "${B}/namespaces" "{\"name\":\"${NS}\",\"labels\":{\"team\":\"orders\",\"cost-center\":\"cc-4821\",\"environment\":\"staging\"},\"annotations\":{\"platform.acme-corp.io/owner\":\"orders-platform@acme-corp.io\"}}"
  expect_envelope
  # An existing namespace gives the same 400 as a reserved one, so other tenants' names are not revealed.
  call 400 POST "${B}/namespaces" "{\"name\":\"${NS}\"}"
  expect_problem
  call 200 GET "${B}/namespaces/${NS}"
  expect_keys .data name status labels quotas limitRanges createdAt
  etag="$(hdr ETag)"
  call 428 PATCH "${B}/namespaces/${NS}" '{"labels":{"tier":"backend"}}'
  call 412 PATCH "${B}/namespaces/${NS}" '{"labels":{"tier":"backend"}}' '"0"'
  call 200 PATCH "${B}/namespaces/${NS}" '{"labels":{"tier":"backend"}}' "${etag}"
  call 404 GET "${B}/namespaces/missing-${RUN}"
  expect_problem
  for r in quotas limits events; do call 200 GET "${B}/namespaces/${NS}/${r}"; done
  call 200 GET "/api/v1/cluster/namespaces"
  expect "[.data.items[]?.name] | index(\"${NS}\") != null" "new namespace is visible in the legacy list"

  echo "== 6. config maps and secrets"
  CM="{\"namespace\":\"${NS}\",\"name\":\"${APP}-config\",\"data\":{\"LOG_LEVEL\":\"info\",\"PAYMENT_PROVIDER_URL\":\"https://api.stripe.com\",\"MAX_ORDER_LINES\":\"250\"},\"labels\":{\"app\":\"${APP}\"}}"
  call 400 POST "${B}/config-maps" "{\"namespace\":\"${NS}\"}"
  replay 201 POST "${B}/config-maps" "${CM}"
  call 409 POST "${B}/config-maps" "${CM}"
  call 200 GET "${B}/config-maps/${NS}/${APP}-config"
  expect_keys .data namespace name keys binaryKeys labels resourceVersion createdAt data
  etag="$(hdr ETag)"
  call 200 PATCH "${B}/config-maps/${NS}/${APP}-config" '{"data":{"LOG_LEVEL":"debug"}}' "${etag}"
  call 200 GET "${B}/config-maps?namespace=${NS}"
  SECRET_VALUE="whsec_$(printf '%s' "${RUN}" | sha256sum | cut -c1-32)"
  call 201 POST "${B}/secrets" "{\"namespace\":\"${NS}\",\"name\":\"${APP}-stripe\",\"type\":\"Opaque\",\"stringData\":{\"STRIPE_WEBHOOK_SECRET\":\"${SECRET_VALUE}\"},\"labels\":{\"app\":\"${APP}\"}}"
  call 200 GET "${B}/secrets/${NS}/${APP}-stripe"
  expect_keys .data namespace name type keys labels resourceVersion createdAt
  grep -q "${SECRET_VALUE}" "${WORK}/body" && fail "secret value was returned by GET (contract exposes key names only)" || ok "secret values are not returned"
  call 200 GET "${B}/secrets?namespace=${NS}"

  echo "== 7. storage"
  PVC="{\"namespace\":\"${NS}\",\"name\":\"${APP}-data\",\"size\":\"5Gi\",\"storageClass\":\"${SC:-standard}\",\"accessMode\":\"ReadWriteOnce\"}"
  call 400 POST "${B}/storage/persistent-volume-claims" "{\"namespace\":\"${NS}\",\"name\":\"bad\",\"size\":\"lots\",\"storageClass\":\"${SC:-standard}\",\"accessMode\":\"ReadWriteOnce\"}"
  call "200 201" POST "${B}/storage/persistent-volume-claims?dryRun=true" "${PVC}"
  call 201 POST "${B}/storage/persistent-volume-claims" "${PVC}"
  call 409 POST "${B}/storage/persistent-volume-claims" "${PVC}"
  call 200 GET "${B}/storage/persistent-volume-claims/${NS}/${APP}-data"
  expect_keys .data namespace name phase requested accessModes storageClass volumeMode usedByPods createdAt
  call 200 GET "/api/v1/cluster/volumes/claims?namespace=${NS}"

  echo "== 8. workloads"
  WL="{\"kind\":\"Deployment\",\"namespace\":\"${NS}\",\"name\":\"${APP}\",\"image\":\"${IMAGE}\",\"replicas\":1,\"port\":9898,\"containerName\":\"${APP}\",\"env\":[{\"name\":\"LOG_LEVEL\",\"configMapRef\":\"${APP}-config\",\"key\":\"LOG_LEVEL\"},{\"name\":\"STRIPE_WEBHOOK_SECRET\",\"secretRef\":\"${APP}-stripe\",\"key\":\"STRIPE_WEBHOOK_SECRET\"}],\"cpuRequest\":\"50m\",\"cpuLimit\":\"250m\",\"memoryRequest\":\"64Mi\",\"memoryLimit\":\"128Mi\",\"labels\":{\"app\":\"${APP}\",\"team\":\"orders\"}}"
  call 400 POST "${B}/workloads" "{\"namespace\":\"${NS}\",\"name\":\"${APP}\"}"
  expect_problem
  call 400 POST "${B}/workloads" "{\"kind\":\"Deployment\",\"namespace\":\"${NS}\",\"name\":\"UPPER_case\",\"image\":\"${IMAGE}\"}"
  call "200 201" POST "${B}/workloads?dryRun=true" "${WL}"
  replay 201 POST "${B}/workloads" "${WL}"
  expect_envelope
  call 409 POST "${B}/workloads" "${WL}"
  W="${B}/workloads/Deployment/${NS}/${APP}"
  call 200 GET "${W}"
  expect_keys .data kind namespace name desired ready images volumes labels createdAt available updated strategy selector conditions revision resourceVersion paused
  etag="$(hdr ETag)"
  call 304 GET "${W}" "" "" auth "" "If-None-Match: ${etag}"
  call 404 GET "${B}/workloads/Deployment/${NS}/missing-${RUN}"
  call 200 GET "${W}/status"
  expect_keys .data kind namespace name desired ready updated available observedGeneration healthy conditions
  call 200 GET "${W}/history"
  expect_keys .data.items revision name images replicas current createdAt
  call 200 GET "${B}/workloads?namespace=${NS}&kind=Deployment"
  call 400 POST "${W}/scale" '{"replicas":-1}'
  expect_problem
  call 400 POST "${W}/scale" '{}'
  call 200 POST "${W}/scale" '{"replicas":2}' "${etag}"
  call 200 PATCH "${W}" '{"memoryLimit":"192Mi","labels":{"release":"2026-12"}}'
  call 200 POST "${W}/restart"
  call "200 409 422" POST "${W}/rollback" '{"revision":null}'

  echo "== 9. pods"
  POD=""
  for _ in $(seq 1 24); do
    call 200 GET "${B}/pods?namespace=${NS}&limit=5"
    POD="$(field '.data.items[0].name // empty')"
    [[ -z "${POD}" ]] || break
    sleep 5
  done
  if [[ -n "${POD}" ]]; then
    expect_keys .data.items namespace name phase node ready restarts images owner
    P="${B}/pods/${NS}/${POD}"
    call 200 GET "${P}"
    expect_keys .data namespace name phase node ready podIp qosClass containers conditions resourceVersion createdAt
    CN="$(field '.data.containers[0].name')"
    call 200 GET "${P}/containers"
    call "200" GET "${P}/logs?container=${CN}&tailLines=50&timestamps=true"
    call 400 GET "${P}/logs?tailLines=-5"
    call 200 GET "${P}/events"
    call "200 503" GET "${P}/metrics"
    call 403 POST "${P}/exec" "{\"container\":\"${CN}\",\"command\":[\"/bin/sh\",\"-c\",\"id\"],\"tty\":false}"
    expect '.code == "FORBIDDEN"' "pod exec is the documented fail-closed 403"
    call 404 GET "${B}/pods/${NS}/missing-${RUN}"
    call 200 POST "${P}/delete"
  else
    fail "no pod appeared for ${APP} within 120s"
  fi

  echo "== 10. services and ingress"
  SVC="{\"namespace\":\"${NS}\",\"name\":\"${APP}\",\"type\":\"ClusterIP\",\"selector\":{\"app\":\"${APP}\"},\"ports\":[{\"name\":\"http\",\"port\":80,\"targetPort\":9898,\"protocol\":\"TCP\"}],\"labels\":{\"app\":\"${APP}\"}}"
  call 400 POST "${B}/services" "{\"namespace\":\"${NS}\",\"name\":\"${APP}\",\"ports\":[]}"
  replay 201 POST "${B}/services" "${SVC}"
  call 409 POST "${B}/services" "${SVC}"
  call 200 GET "${B}/services/${NS}/${APP}"
  expect_keys .data namespace name type clusterIp ports selector endpointsReady endpointsNotReady dnsName
  call 200 PATCH "${B}/services/${NS}/${APP}" '{"ports":[{"name":"http","port":8080,"targetPort":9898,"protocol":"TCP"}]}'
  call 200 GET "${B}/endpoints?namespace=${NS}&service=${APP}"
  call 200 GET "${B}/ingresses?namespace=${NS}"
  call 404 GET "${B}/ingresses/${NS}/${APP}"
  call 200 GET "${B}/network-policies?namespace=${NS}"
  call 200 GET "/api/v1/cluster/network/services?namespace=${NS}"

  echo "== 11. nodes"
  call 200 GET "${B}/nodes?limit=1"
  NODE="$(field '.data.items[0].name // empty')"
  if [[ -n "${NODE}" ]]; then
    for r in "" /pods /metrics /events; do call 200 GET "${B}/nodes/${NODE}${r}"; done
    call 404 GET "${B}/nodes/missing-node-${RUN}"
    call 200 POST "${B}/nodes/${NODE}/drain" '{"gracePeriodSeconds":30,"ignoreDaemonSets":true,"deleteEmptyDirData":false,"force":false,"dryRun":true}'
    call 400 POST "${B}/nodes/${NODE}/drain" '{"gracePeriodSeconds":-1,"dryRun":true}'
    if [[ "${CLUSTER_ALLOW_NODE_MUTATION:-0}" == "1" ]]; then
      call 200 POST "${B}/nodes/${NODE}/cordon"
      call 200 POST "${B}/nodes/${NODE}/uncordon"
    else
      note "cordon/uncordon of ${NODE} skipped: set CLUSTER_ALLOW_NODE_MUTATION=1 to run them against this cluster"
    fi
  fi

  echo "== 12. legacy cluster-wide create endpoints"
  LNS="acme-billing-${RUN}"
  call 400 POST /api/v1/cluster/namespaces '{"name":"Billing Prod"}'
  call "200 201" POST /api/v1/cluster/namespaces "{\"name\":\"${LNS}\",\"labels\":{\"team\":\"billing\"}}"
  call "200 201" POST /api/v1/cluster/volumes/claims "{\"namespace\":\"${LNS}\",\"name\":\"ledger-data\",\"size\":\"10Gi\",\"storageClass\":\"${SC:-standard}\",\"accessMode\":\"ReadWriteOnce\"}"

  echo "== 13. cleanup"
  for res in "services/${NS}/${APP}" "config-maps/${NS}/${APP}-config" "storage/persistent-volume-claims/${NS}/${APP}-data"; do
    call 200 DELETE "${B}/${res}"
  done
  call 200 DELETE "${W}"
  call 200 GET "${B}/namespaces/${NS}"
  call 200 DELETE "${B}/namespaces/${NS}"
  call "200 404" GET "${B}/namespaces/${LNS}"
  [[ "${CODE}" != "200" ]] || call 200 DELETE "${B}/namespaces/${LNS}" "" "$(hdr ETag)"
fi

cc_finish
