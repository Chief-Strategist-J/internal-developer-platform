#!/usr/bin/env bash
# Docker host API (kubernetes-workload-provisioning): positive lifecycle of every /api/v1/docker/hosts* operation.
# Settings and negative/RBAC cases live in docker-hosts.curl.sh.
# Positive flow needs the socket listed in kubernetes.docker.allowed_unix_sockets (config, empty by default) and
# DOCKER_ALLOWED_UNIX_SOCKET set to the same path; otherwise every operation is asserted fail-closed.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init kubernetes-workload-provisioning-docker

SOCK="${DOCKER_ALLOWED_UNIX_SOCKET:-/var/run/docker.sock}"
IMG_REPO="${DOCKER_TEST_IMAGE_REPOSITORY:-busybox}"
IMG_TAG="${DOCKER_TEST_IMAGE_TAG:-1.36}"
IMAGE="{\"repository\":\"${IMG_REPO}\",\"tag\":\"${IMG_TAG}\"}"
NAME="kwp-curl-${RUN}"
H="/api/v1/docker/hosts"
HID="" CNAME="" NNAME="" VNAME="" OWNED_IMAGE=""

quiet() { curl -s --noproxy "*" --max-time 30 -K "${WORK}/auth" -H "X-Tenant-Id: ${TENANT_ID}" "$@" || true; }

# Removes only what this run created; names carry ${RUN}.
cleanup() {
  if [[ -n "${HID}" ]]; then
    local base="${CC_URL}${H}/${HID}" etag
    [[ -z "${CNAME}" ]] || quiet -o /dev/null -X DELETE "${base}/containers/${CNAME}?force=true" -H "Idempotency-Key: ${NAME}-rm-c"
    [[ -z "${NNAME}" ]] || quiet -o /dev/null -X DELETE "${base}/networks/${NNAME}" -H "Idempotency-Key: ${NAME}-rm-n"
    [[ -z "${OWNED_IMAGE}" ]] || quiet -o /dev/null -X DELETE "${base}/images/${OWNED_IMAGE}" -H "Idempotency-Key: ${NAME}-rm-i"
    etag="$(quiet -D - -o /dev/null "${base}" | tr -d '\r' | sed -n 's/^etag: //Ip')"
    [[ -z "${etag}" ]] || quiet -o /dev/null -X DELETE "${base}" -H "If-Match: ${etag}" -H "Idempotency-Key: ${NAME}-rm-h"
  fi
  # The API refuses volume deletion (no approval port is wired), so the suite's own volume is removed on the daemon.
  if [[ -n "${VNAME}" ]]; then
    docker -H "unix://${SOCK}" volume rm "${VNAME}" >/dev/null 2>&1 || echo "NOTE: remove leftover volume by hand: ${VNAME}"
  fi
  rm -rf "${WORK}"
}
trap cleanup EXIT

# need <value> <label>: later paths depend on it, so stop (and clean up) when a create did not return it.
need() { [[ -n "$1" && "$1" != "null" ]] || { fail "no $2 returned; stopping"; cc_finish; exit 1; }; }

echo "== 0. operations of this spec that no other suite calls"
call 200 GET /api/v1/workloads
expect_envelope
# The timeline event has no delete operation, so this row stays behind under the run's own tenant.
call 201 POST /api/v1/workloads/timeline "{\"id\":\"${NAME}-inc\",\"workloadId\":\"${NAME}\",\"eventType\":\"CANARY_ANALYSIS_ABORTED\",\"description\":\"error rate above threshold\",\"actor\":\"curl-suite\"}"
call 200 GET "/api/v1/workloads/timeline?workloadId=${NAME}"
expect "any(.data[]; .id == \"${NAME}-inc\")" "timeline event listed"
# Only an unknown id: the local cluster refuses deletion and no API registers a disposable one.
call 404 DELETE "/api/v1/clusters/missing-${RUN}"

echo "== 1. register host"
call 200 GET "${H}?limit=200"
expect_page
call "201 422" POST "${H}" "{\"name\":\"${NAME}\",\"endpoint\":{\"type\":\"UNIX_SOCKET\",\"address\":\"unix://${SOCK}\"},\"labels\":{\"env\":\"dev\"}}"

if [[ "${CODE}" == "422" ]]; then
  expect 'any(.errors[]?; .rule == "DOCKER_ENDPOINT_NOT_ALLOWED")' "socket is not on the server allow-list"
  note "NOT TESTED POSITIVELY: add ${SOCK} to kubernetes.docker.allowed_unix_sockets; asserting 404 on a missing host"
  M="${H}/host_00000000000000000000000000"
  # miss <method> <path suffix> [body] [If-Match]
  miss() {
    call 404 "$1" "${M}$2" "${3:-}" "${4:-}"
    expect '.code and .detail' "problem body"
  }
  miss GET ""
  miss PATCH "" '{"labels":{"env":"prod"}}' '"1"'
  miss DELETE "" "" '"1"'
  miss POST /connect '{}'
  miss GET /info
  miss GET /version
  miss GET /stats
  miss GET /events
  miss GET /containers
  miss POST /containers "{\"name\":\"${NAME}\",\"image\":${IMAGE}}"
  miss GET "/containers/${NAME}"
  miss DELETE "/containers/${NAME}"
  miss POST "/containers/${NAME}/start" '{}'
  miss POST "/containers/${NAME}/stop" '{}'
  miss POST "/containers/${NAME}/restart" '{}'
  miss POST "/containers/${NAME}/kill" '{}'
  miss POST "/containers/${NAME}/rename" "{\"name\":\"${NAME}-b\"}"
  miss GET "/containers/${NAME}/logs"
  miss GET "/containers/${NAME}/stats"
  miss GET "/containers/${NAME}/top"
  miss GET "/containers/${NAME}/inspect"
  miss GET /networks
  miss POST /networks "{\"name\":\"${NAME}\"}"
  miss GET "/networks/${NAME}"
  miss DELETE "/networks/${NAME}"
  miss POST "/networks/${NAME}/connect" "{\"containerId\":\"${NAME}\"}"
  miss POST "/networks/${NAME}/disconnect" "{\"containerId\":\"${NAME}\"}"
  miss GET /volumes
  miss POST /volumes "{\"name\":\"${NAME}\"}"
  miss GET "/volumes/${NAME}"
  miss DELETE "/volumes/${NAME}?confirmName=${NAME}"
  miss GET /images
  miss POST /images/pull "{\"image\":${IMAGE}}"
  miss DELETE "/images/sha256:$(printf '0%.0s' {1..64})"
  cc_finish
  exit
fi

HID="$(field '.data.id')"
need "${HID}" "host id"
expect ".data.name == \"${NAME}\" and .data.status == \"REGISTERED\"" "host registered"
B="${H}/${HID}"

echo "== 2. host read, update, connect, engine views"
call 200 GET "${B}"
expect ".data.id == \"${HID}\"" "host read back"
ETAG="$(hdr ETag)"
call 409 GET "${B}/info"
call 200 PATCH "${B}" '{"labels":{"env":"staging"}}' "${ETAG}"
expect '.data.labels.env == "staging"' "labels updated"
call 200 POST "${B}/connect" '{"timeoutSeconds":20}'
expect '.data.status == "CONNECTED" and (.data.engine.apiVersion|length > 0)' "host connected"
need "$(field 'select(.data.status == "CONNECTED") | .data.id')" "connected host"
call 200 GET "${B}/info"
expect ".data.hostId == \"${HID}\" and (.data.images|type == \"number\")" "engine info"
call 200 GET "${B}/version"
expect '.data.engineVersion|length > 0' "engine version"
call 200 GET "${B}/stats"
expect ".data.hostId == \"${HID}\" and (.data.containerCount|type == \"number\")" "host stats"

echo "== 3. images"
REF="${IMG_REPO}:${IMG_TAG}"
call 200 GET "${B}/images?limit=200"
expect_page
# Delete the image later only if it was provably absent before this run.
ABSENT="$(field "(.meta.page.hasMore == false) and ([.data[].repoTags[]] | index(\"${REF}\") == null)")"
call 202 POST "${B}/images/pull" "{\"image\":${IMAGE}}"
expect '.data.status == "SUCCEEDED" and .data.kind == "docker.image.pull"' "image pulled"
call 200 GET "${B}/images?limit=200"
expect "any(.data[]; .repoTags|index(\"${REF}\"))" "pulled image listed"
if [[ "${ABSENT}" == "true" ]]; then
  OWNED_IMAGE="$(field "first(.data[] | select(.repoTags == [\"${REF}\"]) | .id) // empty")"
fi

echo "== 4. network and volume"
NNAME="${NAME}-net"
call 201 POST "${B}/networks" "{\"name\":\"${NNAME}\",\"driver\":\"bridge\",\"labels\":{\"suite\":\"${NAME}\"}}"
NID="$(field '.data.id')"
need "${NID}" "network id"
expect ".data.name == \"${NNAME}\"" "network created"
call 200 GET "${B}/networks?limit=200"
expect_page
call 200 GET "${B}/networks/${NID}"
expect ".data.id == \"${NID}\" and .data.driver == \"bridge\"" "network read back"

VNAME="${NAME}-vol"
call 201 POST "${B}/volumes" "{\"name\":\"${VNAME}\",\"labels\":{\"suite\":\"${NAME}\"}}"
expect ".data.name == \"${VNAME}\"" "volume created"
call 200 GET "${B}/volumes?limit=200"
expect_page
call 200 GET "${B}/volumes/${VNAME}"
expect ".data.id == \"${VNAME}\" and .data.driver == \"local\"" "volume read back"

echo "== 5. container lifecycle"
CNAME="${NAME}-web"
call 201 POST "${B}/containers" "{\"name\":\"${CNAME}\",\"image\":${IMAGE},\"command\":[\"sh\",\"-c\",\"echo suite-ready; sleep 3600\"],\"env\":[{\"key\":\"APP_ENV\",\"value\":\"dev\"}],\"mounts\":[{\"type\":\"VOLUME\",\"source\":\"${VNAME}\",\"target\":\"/data\"}],\"resources\":{\"cpu\":\"250m\",\"memory\":\"64Mi\"},\"labels\":{\"io.idp.app-id\":\"${NAME}\"}}"
CID="$(field '.data.id')"
need "${CID}" "container id"
expect '.data.state == "RUNNING"' "container running"
C="${B}/containers/${CID}"
call 200 GET "${B}/containers?appId=${NAME}"
expect "[.data[].id] == [\"${CID}\"]" "container listed by appId"
call 200 GET "${C}"
expect ".data.name == \"${CNAME}\"" "container read back"
call 200 GET "${C}/inspect"
expect ".data.container.id == \"${CID}\" and (.data.environmentKeys|index(\"APP_ENV\") != null) and .data.privileged == false" "inspect"
call 200 GET "${C}/logs?tail=50"
expect 'any(.data[]; .message|contains("suite-ready"))' "container logs"
call 200 GET "${C}/stats"
expect ".data.containerId == \"${CID}\"" "container stats"
call 200 GET "${C}/top"
expect '(.data.titles|length > 0) and (.data.processes|length > 0)' "container processes"

call 200 POST "${B}/networks/${NID}/connect" "{\"containerId\":\"${CID}\",\"aliases\":[\"web\"]}"
expect "any(.data.containers[]; .containerId == \"${CID}\")" "container attached"
call 200 POST "${B}/networks/${NID}/disconnect" "{\"containerId\":\"${CID}\"}"
expect "all((.data.containers // [])[]; .containerId != \"${CID}\")" "container detached"

call 200 POST "${C}/stop" '{"timeoutSeconds":1}'
expect '.data.state == "EXITED"' "stopped"
call 200 POST "${C}/start" '{}'
expect '.data.state == "RUNNING"' "started"
call 200 POST "${C}/restart" '{"timeoutSeconds":1}'
expect '.data.state == "RUNNING"' "restarted"
call 200 POST "${C}/kill" '{"signal":"SIGKILL"}'
expect '.data.state == "EXITED"' "killed"
call 200 POST "${C}/rename" "{\"name\":\"${CNAME}-v2\"}"
expect ".data.name == \"${CNAME}-v2\"" "renamed"
CNAME="${CNAME}-v2"
call 200 GET "${B}/events?type=container"
expect_page
expect "any(.data[]; .actorId == \"${CID}\")" "container events"

echo "== 6. delete"
call 204 DELETE "${C}"
[[ "${CODE}" != "204" ]] || CNAME=""
call 404 GET "${C}"
call 204 DELETE "${B}/networks/${NID}"
[[ "${CODE}" != "204" ]] || NNAME=""
call 404 GET "${B}/networks/${NID}"
call 422 DELETE "${B}/volumes/${VNAME}?confirmName=${VNAME}&volumeDeletionApprovalId=${NAME}"
expect '.code == "VOLUME_DELETION_NOT_APPROVED"' "volume deletion fails closed without an approval port"
if [[ -n "${OWNED_IMAGE}" ]]; then
  call 204 DELETE "${B}/images/${OWNED_IMAGE}"
  [[ "${CODE}" != "204" ]] || OWNED_IMAGE=""
else
  note "${REF} existed before this run and is kept; asserting image DELETE on an absent id"
  call 404 DELETE "${B}/images/sha256:$(printf '0%.0s' {1..64})"
  expect '.code and .detail' "problem body"
fi
call 200 GET "${B}"
ETAG="$(hdr ETag)"
call 204 DELETE "${B}" "" "${ETAG}"
[[ "${CODE}" != "204" ]] || { call 404 GET "${B}"; HID=""; }
cc_finish
