#!/usr/bin/env bash
# Applications, builds, application deployments, compose projects and build settings.
# Contract: src/api/contracts/openapi/deployment-orchestrator/v1/openapi.yaml
# Application deployments use KUBERNETES targets and digest-only images, so no workload or container is created.
# Compose positive checks need DOCKER_ALLOWED_UNIX_SOCKET to be in the server allowlist, else the fail-closed result is asserted.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
# Always a fresh tenant: the suite writes tenant build settings.
unset TENANT_ID
cc_init deployment-orchestrator-apps

A=/api/v1/apps
B=/api/v1/builds
D=/api/v1/deployments
C=/api/v1/compose/projects
ZEROS=00000000000000000000000000
IMAGE_REPO="${DO_IMAGE_REPOSITORY:-ghcr.io/scaibu/platform-api}"

echo "== 1. build options, settings, workloads"
call 200 GET "${D}/build-options"
expect '(.data.options|length) == 2 and (.data.options|all((.available|type) == "boolean" and (.available or (.reason|length) > 0)))' "two build options, each available or explained"

call 200 GET "${D}/settings"
expect '.data.version == 0 and (.data.items|map(.key)|index("image_repository_prefix")) != null' "fresh tenant settings"
PREFIX="$(field '.data.items[]|select(.key=="image_repository_prefix")|.options[0].value')"
call 400 PUT "${D}/settings" '{"image_repository_prefix":"","version":0}'
expect_problem
call 200 PUT "${D}/settings" "{\"image_repository_prefix\":\"${PREFIX}\",\"version\":0}"
expect ".data.version > 0 and (.data.items|any(.key == \"image_repository_prefix\" and .value == \"${PREFIX}\" and .source == \"tenant\"))" "prefix saved for tenant"
call 409 PUT "${D}/settings" "{\"image_repository_prefix\":\"${PREFIX}\",\"version\":0}"
expect_problem

call 200 GET "${D}/workloads"
expect '(.data|has("workloads")) and (.data.scanned_at|type=="string")' "workload inventory"

echo "== 2. applications"
unauth GET "${A}"
NAME="cc-app-${RUN}"
CREATE="{\"name\":\"${NAME}\",\"displayName\":\"Payments API\",\"ownerTeam\":\"payments\",\"source\":{\"repositoryId\":\"payments/repo\",\"branch\":\"main\",\"dockerfilePath\":\"Dockerfile\",\"imageRepository\":\"${IMAGE_REPO}\"}}"
call 201 POST "${A}" "${CREATE}"
expect ".data.name == \"${NAME}\" and .data.status == \"ACTIVE\" and .data.version == 1" "application created"
APP="$(field '.data.id')"
call 409 POST "${A}" "${CREATE}"
expect_problem

call 200 GET "${A}?limit=10"
expect ".data.items|any(.id == \"${APP}\")" "application listed"
call 200 GET "${A}/${APP}"
expect ".data.id == \"${APP}\"" "application read"
call 428 PATCH "${A}/${APP}" '{"displayName":"Payments API v2"}'
expect_problem
call 200 PATCH "${A}/${APP}" '{"displayName":"Payments API v2"}' '"1"'
expect '.data.displayName == "Payments API v2" and .data.version == 2' "application updated"
call 412 PATCH "${A}/${APP}" '{"displayName":"stale"}' '"1"'
expect_problem

call 201 POST "${A}/${APP}/environments" "{\"name\":\"staging\",\"target\":{\"type\":\"KUBERNETES\",\"clusterId\":\"cls-${RUN}\",\"namespace\":\"cc-${RUN}\"}}"
expect '.data.name == "staging" and .data.status == "ACTIVE"' "environment created"
call 200 GET "${A}/${APP}/environments"
expect '.data.items|any(.name == "staging")' "environment listed"
call 200 GET "${A}/${APP}/configuration"
expect ".data.appId == \"${APP}\" and (.data.environments|any(.name == \"staging\"))" "configuration"
call 200 GET "${A}/${APP}/storage"
expect ".data.appId == \"${APP}\" and (.data.volumes|type==\"array\")" "storage"

echo "== 3. builds"
call 400 POST "${A}/${APP}/builds" '{"repositoryId":"payments/repo","ref":""}'
expect_problem
# No application build runner exists, so a trigger fails closed and only the missing-build paths are reachable.
call 503 POST "${A}/${APP}/builds" '{"repositoryId":"payments/repo","ref":"refs/heads/main","tags":["v1"]}'
expect_problem
call 200 GET "${A}/${APP}/builds"
expect '.data.items|length == 0' "no build recorded"
call 200 GET "${A}/${APP}/overview"
expect ".data.application.id == \"${APP}\" and (.data.environments|length) == 1" "overview"
for sub in "" /logs /artifacts; do
  call 404 GET "${B}/bld_${ZEROS}${sub}"
  expect_problem
done
for action in cancel retry; do
  call 404 POST "${B}/bld_${ZEROS}/${action}"
  expect_problem
done

echo "== 4. application deployments"
dep_body() { printf '{"environment":"staging","image":{"repository":"%s","digest":"%s"},"runtime":{"replicas":%s},"strategy":{"type":"ROLLING"}}' "${IMAGE_REPO}" "$(digest "$1")" "$2"; }
call 202 POST "${A}/${APP}/deployments" "$(dep_body first 1)"
expect '.data.kind == "DEPLOYMENT_CREATE" and .data.status == "ACCEPTED"' "first deployment accepted"
DEP1="$(field '.data.resource.id')"
call 202 POST "${A}/${APP}/deployments" "$(dep_body second 2)"
DEP2="$(field '.data.resource.id')"
call 200 GET "${A}/${APP}/deployments?environment=staging"
expect ".data.items|map(.id)|(index(\"${DEP1}\") != null and index(\"${DEP2}\") != null)" "both deployments listed"
call 200 GET "${D}/${DEP2}/status"
expect ".data.deploymentId == \"${DEP2}\" and .data.status == \"PENDING\" and .data.replicas.desired == 2" "status"
call 200 GET "${D}/${DEP2}/logs"
expect '.data.items|type=="array"' "deployment logs"
call 200 GET "${D}/${DEP2}/events"
expect '.data.items|type=="array"' "deployment events"
call 200 GET "${D}/${DEP2}/diff?against=${DEP1}"
expect ".data.fromDeploymentId == \"${DEP1}\" and .data.toDeploymentId == \"${DEP2}\" and (.data.changes|map(.path)|(index(\"image\") != null and index(\"runtime.replicas\") != null))" "diff"
call 200 GET "${A}/${APP}/activity"
expect ".data.items|any(.id == \"${DEP2}\" and .type == \"DEPLOYMENT\")" "activity"
for dep in "${DEP1}" "${DEP2}"; do
  call 202 POST "${D}/${dep}/cancel"
  expect ".data.kind == \"DEPLOYMENT_CANCEL\" and .data.resource.id == \"${dep}\"" "cancel accepted"
done
call 409 POST "${D}/${DEP2}/cancel"
expect_problem

echo "== 5. compose projects"
SOCK="${DOCKER_ALLOWED_UNIX_SOCKET:-/var/run/docker.sock}"
SECRET_VALUE="cc-secret-${RUN}"
compose_body() { printf '{"name":"cc-cmp-%s","hostId":"%s","appId":"%s","environment":"staging","file":{"type":"INLINE","content":"services:\\n  web:\\n    image: nginx:1.27\\n    environment:\\n      DB_PASSWORD: %s\\n"}}' "${RUN}" "$1" "${APP}" "${SECRET_VALUE}"; }

call 404 POST "${C}" "$(compose_body "host_${ZEROS}")"
expect_problem
call "201 422" POST /api/v1/docker/hosts "{\"name\":\"cc-host-${RUN}\",\"endpoint\":{\"type\":\"UNIX_SOCKET\",\"address\":\"unix://${SOCK}\"}}"
if [[ "${CODE}" == "201" ]]; then
  HOST="$(field '.data.id')"
  HOST_ETAG="$(hdr ETag)"
  call 201 POST "${C}" "$(compose_body "${HOST}")"
  expect ".data.hostId == \"${HOST}\" and .data.status == \"DEFINED\" and .data.services[0].name == \"web\"" "compose project created"
  CMP="$(field '.data.id')"
  call 200 GET "${C}?hostId=${HOST}"
  expect ".data.items|any(.id == \"${CMP}\")" "compose project listed"
  call 200 GET "${C}/${CMP}"
  expect ".data.id == \"${CMP}\"" "compose project read"
  call 200 POST "${C}/${CMP}/validate"
  expect '.data.valid == true' "compose file valid"
  call 200 GET "${C}/${CMP}/services"
  expect '.data.items|any(.name == "web")' "compose services"
  call 200 GET "${C}/${CMP}/logs?tail=10"
  expect '.data.items|type=="array"' "compose logs"
  call 200 GET "${C}/${CMP}/config"
  expect ".data.projectId == \"${CMP}\" and (.data.redactedKeys|index(\"web.DB_PASSWORD\")) != null and (.data.content|contains(\"${SECRET_VALUE}\")|not)" "secret redacted"
  # Nothing creates the project's containers, so only "down" has nothing left to do.
  for action in deploy up restart; do
    call 422 POST "${C}/${CMP}/${action}"
    expect_problem
  done
  call 202 POST "${C}/${CMP}/down"
  expect ".data.kind == \"COMPOSE_DOWN\" and .data.resource.id == \"${CMP}\"" "down accepted"
  call 204 DELETE "/api/v1/docker/hosts/${HOST}" "" "${HOST_ETAG}"
else
  expect 'any(.errors[]?; .rule == "DOCKER_ENDPOINT_NOT_ALLOWED")' "unix socket not allowlisted"
  note "Docker socket not allowlisted: compose create/read/actions are checked for 404 only"
  call 200 GET "${C}"
  expect '.data.items|length == 0' "no compose projects"
  MISSING="${C}/cmp_${ZEROS}"
  for sub in "" /services /logs /config; do
    call 404 GET "${MISSING}${sub}"
    expect_problem
  done
  for action in validate deploy up restart down; do
    call 404 POST "${MISSING}/${action}"
    expect_problem
  done
fi

echo "== 6. delete application"
call 428 DELETE "${A}/${APP}?confirmName=${NAME}"
expect_problem
call 422 DELETE "${A}/${APP}?confirmName=wrong" "" '"2"'
expect_problem
call 202 DELETE "${A}/${APP}?confirmName=${NAME}" "" '"2"'
expect ".data.kind == \"APP_DELETE\" and .data.resource.id == \"${APP}\"" "delete accepted"
call 200 GET "${A}/${APP}"
expect '.data.status == "DELETING" and .data.version == 3' "application marked deleting"
cc_finish
