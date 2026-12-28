#!/usr/bin/env bash
# Docker hosts & settings (kubernetes-workload-provisioning): /api/v1/docker/hosts* and /api/v1/docker/settings.
# Contract: src/api/contracts/openapi/kubernetes-workload-provisioning/v1/openapi.yaml (37 Docker operations).
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init docker-hosts

echo "== 1. /api/v1/docker/settings GET, PUT, DELETE, ETag/If-Match, and ceilings"
unauth GET /api/v1/docker/settings
unauth PUT /api/v1/docker/settings '{"maxLogTail":2000}'
unauth DELETE /api/v1/docker/settings
forbidden PUT /api/v1/docker/settings '{"maxLogTail":2000}'
forbidden DELETE /api/v1/docker/settings

call 200 GET /api/v1/docker/settings
expect_envelope
expect_keys .data settings source ceilings version
expect '.data.version == 0' "fresh tenant starts with version 0"

call 400 PUT /api/v1/docker/settings '{"maxLogTail":2000}' "" auth none
expect_problem
call 400 PUT /api/v1/docker/settings '{"maxLogTail":999999}'
expect_problem
call 400 PUT /api/v1/docker/settings '{"unknownField":true}'
expect_problem
call 412 PUT /api/v1/docker/settings '{"maxLogTail":2000}' '"1"'
expect_problem

replay 200 PUT /api/v1/docker/settings '{"maxLogTail":2000,"appIdLabelKey":"acme.app"}'
expect_envelope
expect '.data.version == 1 and .data.settings.maxLogTail == 2000' "settings version 1 created"
DETAG="$(hdr ETag)"
[[ "${DETAG}" == '"1"' ]] && ok "settings ETag is \"1\"" || fail "expected ETag \"1\", got ${DETAG}"

call 428 PUT /api/v1/docker/settings '{"pullTimeoutSeconds":900}'
expect_problem
call 412 PUT /api/v1/docker/settings '{"pullTimeoutSeconds":900}' '"99"'
expect_problem
call 200 PUT /api/v1/docker/settings '{"pullTimeoutSeconds":900}' "${DETAG}"
expect_envelope
expect '.data.version == 2 and .data.settings.pullTimeoutSeconds == 900' "settings updated to version 2"
DETAG2="$(hdr ETag)"

call 428 DELETE /api/v1/docker/settings
expect_problem
call 412 DELETE /api/v1/docker/settings "" '"1"'
expect_problem
call 204 DELETE /api/v1/docker/settings "" "${DETAG2}"
call 200 GET /api/v1/docker/settings
expect '.data.version == 0' "settings reset back to defaults"

echo "== 2. /api/v1/docker/hosts collection, allowlist SSRF guard, and RBAC"
unauth GET /api/v1/docker/hosts
unauth POST /api/v1/docker/hosts '{"name":"edge","endpoint":{"type":"UNIX_SOCKET","address":"unix:///var/run/docker.sock"}}'
forbidden POST /api/v1/docker/hosts '{"name":"edge","endpoint":{"type":"UNIX_SOCKET","address":"unix:///var/run/docker.sock"}}'

call 200 GET /api/v1/docker/hosts
expect_envelope
expect_page
call 400 GET "/api/v1/docker/hosts?status=BROKEN"
expect_problem
call 400 GET "/api/v1/docker/hosts?limit=0"
expect_problem
call 400 POST /api/v1/docker/hosts '{"name":"Bad_Name","endpoint":{"type":"UNIX_SOCKET","address":"unix:///var/run/docker.sock"}}'
expect_problem
call 422 POST /api/v1/docker/hosts '{"name":"edge-ssh","endpoint":{"type":"SSH","address":"ssh://docker.internal:22"}}'
expect_problem

SOCK_PATH="${DOCKER_ALLOWED_UNIX_SOCKET:-/var/run/docker.sock}"
REG_PAYLOAD="{\"name\":\"edge-${RUN}\",\"endpoint\":{\"type\":\"UNIX_SOCKET\",\"address\":\"unix://${SOCK_PATH}\"},\"labels\":{\"env\":\"dev\"}}"
call "201 422" POST /api/v1/docker/hosts "${REG_PAYLOAD}"
if [[ "${CODE}" == "422" ]]; then
  expect 'any(.errors[]?; .rule == "DOCKER_ENDPOINT_NOT_ALLOWED")' "empty server allowlist rejects unix socket with 422"
  note "kubernetes.docker.allowed_unix_sockets is empty; host registration rejected by SSRF guard as documented"
else
  expect_envelope
  HID="$(field '.data.id')"
  HETAG="$(hdr ETag)"
  call 200 GET "/api/v1/docker/hosts/${HID}"
  call 409 GET "/api/v1/docker/hosts/${HID}/info"
  call 428 PATCH "/api/v1/docker/hosts/${HID}" '{"labels":{"env":"prod"}}'
  call 200 PATCH "/api/v1/docker/hosts/${HID}" '{"labels":{"env":"prod"}}' "${HETAG}"
  HETAG2="$(hdr ETag)"
  call 204 DELETE "/api/v1/docker/hosts/${HID}" "" "${HETAG2}"
fi

echo "== 3. per-host, container, network, volume, and image subresource routes (missing host -> 404)"
HM="host_00000000000000000000000000"
call 400 GET /api/v1/docker/hosts/invalid-host-id
expect_problem
call 404 GET "/api/v1/docker/hosts/${HM}"
expect_problem
call 428 PATCH "/api/v1/docker/hosts/${HM}" '{"labels":{"a":"b"}}'
expect_problem
call 404 PATCH "/api/v1/docker/hosts/${HM}" '{"labels":{"a":"b"}}' '"1"'
expect_problem
call 428 DELETE "/api/v1/docker/hosts/${HM}"
expect_problem
call 404 DELETE "/api/v1/docker/hosts/${HM}" "" '"1"'
expect_problem
call 404 POST "/api/v1/docker/hosts/${HM}/connect" '{}'
expect_problem

for sub in info version stats events containers networks volumes images; do
  call 404 GET "/api/v1/docker/hosts/${HM}/${sub}"
  expect_problem
done

CID="c01"
call 404 POST "/api/v1/docker/hosts/${HM}/containers" '{"name":"web","image":{"repository":"nginx","tag":"1.27"}}'
expect_problem
for c_get in "" "/inspect" "/logs" "/stats" "/top"; do
  call 404 GET "/api/v1/docker/hosts/${HM}/containers/${CID}${c_get}"
  expect_problem
done
for c_post in start stop restart kill; do
  call 404 POST "/api/v1/docker/hosts/${HM}/containers/${CID}/${c_post}" '{}'
  expect_problem
done
call 404 POST "/api/v1/docker/hosts/${HM}/containers/${CID}/rename" '{"name":"web2"}'
expect_problem
call 404 DELETE "/api/v1/docker/hosts/${HM}/containers/${CID}"
expect_problem

NID="net01"
call 404 POST "/api/v1/docker/hosts/${HM}/networks" '{"name":"app-net"}'
expect_problem
call 404 GET "/api/v1/docker/hosts/${HM}/networks/${NID}"
expect_problem
call 404 POST "/api/v1/docker/hosts/${HM}/networks/${NID}/connect" "{\"containerId\":\"${CID}\"}"
expect_problem
call 404 POST "/api/v1/docker/hosts/${HM}/networks/${NID}/disconnect" "{\"containerId\":\"${CID}\"}"
expect_problem
call 404 DELETE "/api/v1/docker/hosts/${HM}/networks/${NID}"
expect_problem

VID="vol01"
call 404 POST "/api/v1/docker/hosts/${HM}/volumes" '{"name":"app-vol"}'
expect_problem
call 404 GET "/api/v1/docker/hosts/${HM}/volumes/${VID}"
expect_problem
call 404 DELETE "/api/v1/docker/hosts/${HM}/volumes/${VID}?confirmName=app-vol"
expect_problem

call 404 POST "/api/v1/docker/hosts/${HM}/images/pull" '{"image":{"repository":"nginx","tag":"1.27"}}'
expect_problem
call 404 DELETE "/api/v1/docker/hosts/${HM}/images/sha256:1111"
expect_problem
cc_finish
