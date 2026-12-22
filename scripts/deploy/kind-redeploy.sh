#!/usr/bin/env bash
# Rebuild a service image from this checkout, load it into a kind cluster and roll the deployment.
# Usage: scripts/deploy/kind-redeploy.sh <kind-cluster> <namespace> <deployment>
# Optional env: DOCKERFILE (default deploy/docker/service/Dockerfile), ROLLOUT_TIMEOUT (default 240s)
set -Eeuo pipefail

if [ "$#" -ne 3 ]; then
  echo "usage: $0 <kind-cluster> <namespace> <deployment>" >&2
  exit 2
fi
CLUSTER="$1"
NAMESPACE="$2"
DEPLOYMENT="$3"
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
DOCKERFILE="${DOCKERFILE:-deploy/docker/service/Dockerfile}"
ROLLOUT_TIMEOUT="${ROLLOUT_TIMEOUT:-240s}"
NODE="${CLUSTER}-control-plane"
cd "${REPO_ROOT}"

IMG="$(kubectl -n "${NAMESPACE}" get deployment "${DEPLOYMENT}" -o jsonpath='{.spec.template.spec.containers[0].image}')"
[ -n "${IMG}" ] || { echo "DEPLOY_FAILED: no image found on deployment ${DEPLOYMENT}" >&2; exit 1; }

echo "== delete old local build of ${IMG}"
if docker image inspect "${IMG}" >/dev/null 2>&1; then docker image rm "${IMG}"; fi

echo "== build ${IMG}"
DOCKER_BUILDKIT=1 docker build -f "${DOCKERFILE}" -t "${IMG}" .
NEW_ID="$(docker image inspect "${IMG}" --format '{{.Id}}')"

echo "== kind load via stdin archive (snap docker cannot see kind's temp dir)"
docker save "${IMG}" | kind load image-archive /dev/stdin --name "${CLUSTER}"
if ! docker exec "${NODE}" crictl inspecti "${IMG}" | grep -q "${NEW_ID#sha256:}"; then
  echo "DEPLOY_FAILED: node ${NODE} does not hold the new image ${NEW_ID}" >&2
  exit 1
fi

echo "== rollout"
kubectl -n "${NAMESPACE}" rollout restart "deployment/${DEPLOYMENT}"
kubectl -n "${NAMESPACE}" rollout status "deployment/${DEPLOYMENT}" --timeout="${ROLLOUT_TIMEOUT}"

NODE_DIGEST="$(docker exec "${NODE}" crictl inspecti "${IMG}" | python3 -c "import sys,json; print(json.load(sys.stdin)['status']['repoDigests'][0])")"
POD_IMAGE_IDS="$(kubectl -n "${NAMESPACE}" get pods -l "app.kubernetes.io/name=${DEPLOYMENT}" --field-selector=status.phase=Running -o jsonpath='{range .items[*]}{.status.containerStatuses[0].imageID}{"\n"}{end}')"
if [ -z "${POD_IMAGE_IDS}" ] || [ "$(printf '%s\n' "${POD_IMAGE_IDS}" | grep -vc "${NODE_DIGEST}")" != "0" ]; then
  echo "DEPLOY_FAILED: a running pod is not on the image the node holds (${NODE_DIGEST})" >&2
  exit 1
fi
echo "DEPLOY_OK ${NODE_DIGEST}"
