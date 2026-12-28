#!/usr/bin/env bash
# Self-service provisioning: the 43 cloud, cloud-resource and cluster-infrastructure operations, each with one exact status.
# The other 7 operations of the spec are called by regime-rbac-ssp-policy, contract-gap-fill and cluster-management.
# Env: see ../lib/contract_curl.sh; also needs kubectl (KUBECONFIG); DATABASE_URL + psql enable row cleanup.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
command -v kubectl >/dev/null 2>&1 || { echo "kubectl is required" >&2; exit 2; }
cc_init ssp-all

# Mirrors defaultCloudResourceNamespace and cloudResourceManagedBy in src/infra/clients/cloudresource.
LEDGER_NS=default
LEDGER_SELECTOR=app.kubernetes.io/managed-by=idp-cloudresource
NS=orders-prod
KSA="ssp-all-${RUN}"
RES_ID="wi-${NS}-${KSA}"
MISSING="cres_missing_${RUN}"

cleanup() {
  kubectl -n "${LEDGER_NS}" delete configmap "${RES_ID}" --ignore-not-found >/dev/null 2>&1 || note "could not delete configmap ${LEDGER_NS}/${RES_ID}"
  if [[ -n "${DATABASE_URL:-}" ]] && command -v psql >/dev/null 2>&1; then
    psql "${DATABASE_URL}" -q -v t="${TENANT_ID}" >/dev/null 2>&1 <<'SQL' || note "could not delete the rows of tenant ${TENANT_ID}"
DELETE FROM self_service_provisioning.cluster_infrastructure_links WHERE tenant_id = :'t';
DELETE FROM self_service_provisioning.provisioning_reservations WHERE tenant_id = :'t';
DELETE FROM self_service_provisioning.provisioning_intents WHERE tenant_id = :'t';
SQL
  fi
  rm -rf "${WORK}"
}
trap cleanup EXIT

# get_ok <path> <jq assertion> <label>
get_ok() {
  call 200 GET "$1"
  expect_envelope
  expect "$2" "$3"
}
# refused <expected status> <method> <path> [body]
refused() {
  call "$1" "$2" "$3" "${4:-}"
  expect_problem
}

echo "== cloud resources"
call 201 POST /api/v1/cloud-resources "{\"project_id\":\"proj-${RUN}\",\"ksa_name\":\"${KSA}\",\"namespace\":\"${NS}\",\"gsa_email\":\"orders@proj-${RUN}.iam.gserviceaccount.com\",\"role_bindings\":[\"roles/storage.objectViewer\"],\"metadata\":{\"request_id\":\"req-${RUN}\",\"owner\":\"platform@acme.io\",\"cost_center\":\"CC-100\",\"workload_id\":\"${KSA}\",\"environment\":\"production\"}}"
expect_envelope
expect ".data.resource_id == \"${RES_ID}\"" "workload identity recorded"
get_ok /api/v1/cloud-resources '.data.items | type == "array"' "cloud resource list"

# Reconcile marks every ledger record whose workload is not listed as orphaned, so list all existing ones.
ACTIVE="$(kubectl -n "${LEDGER_NS}" get configmaps -l "${LEDGER_SELECTOR}" -o json | jq -c '[.items[].data["record.json"] | fromjson | .workload_id] | unique')"
call 200 POST /api/v1/cloud-resources/reconcile "{\"activeWorkloadIds\":${ACTIVE}}"
expect_envelope
expect '.data.total_managed >= 1 and .data.orphaned_count == 0' "reconcile report, nothing orphaned"

# Nothing writes the inventory table these read, so only the not-found paths are reachable.
refused 404 GET "/api/v1/cloud-resources/${MISSING}"
call 404 DELETE "/api/v1/cloud-resources/${MISSING}" "" '"1"'
expect_problem
for sub in relationships history tags terraform "metrics?window=PT1H"; do
  refused 404 GET "/api/v1/cloud-resources/${MISSING}/${sub}"
done
refused 404 POST "/api/v1/cloud-resources/${MISSING}/refresh"
refused 404 GET "/api/v1/cloud-operations/cop_missing_${RUN}"

echo "== AWS and GCP inventory"
for p in aws/accounts aws/ec2/instances aws/ecs/clusters aws/ecs/clusters/default/services aws/eks/clusters \
  aws/rds/instances aws/s3/buckets aws/ecr/repositories aws/vpcs aws/load-balancers \
  gcp/projects gcp/compute/instances gcp/gke/clusters gcp/cloud-run/services gcp/cloud-sql/instances \
  gcp/storage/buckets gcp/artifact-registry/repositories gcp/networks gcp/load-balancers; do
  get_ok "/api/v1/cloud/${p}" '.data.items | type == "array"' "${p} items"
done
get_ok /api/v1/cloud/aws/regions '.data.items | length > 0' "configured AWS regions"
get_ok /api/v1/cloud/gcp/regions '.data.items | length > 0' "configured GCP regions"
refused 404 GET "/api/v1/cloud/aws/ec2/instances/i-missing-${RUN}"
refused 404 GET "/api/v1/cloud/gcp/compute/instances/gce-missing-${RUN}"

# With default endpoints these POST to the real AWS and Google APIs, so they are opt-in.
if [[ "${ALLOW_EXTERNAL_CLOUD_CALLS:-}" == "1" ]]; then
echo "== power actions: no credentialed provider endpoint, must fail closed"
for action in start stop; do
  refused 503 POST "/api/v1/cloud/aws/ec2/instances/i-${RUN}/${action}" "{\"connectionId\":\"conn-aws-${RUN}\",\"region\":\"us-east-1\"}"
  refused 503 POST "/api/v1/cloud/gcp/compute/instances/gce-${RUN}/${action}" "{\"connectionId\":\"conn-gcp-${RUN}\",\"zone\":\"us-central1-a\"}"
done
else
  note "SKIPPED 4 power actions: set ALLOW_EXTERNAL_CLOUD_CALLS=1"
fi

echo "== cluster from infrastructure"
call 201 POST /api/v1/clusters/register-from-infrastructure "{\"infrastructureProjectId\":\"proj-${RUN}\",\"provider\":\"AWS\",\"clusterResourceId\":\"cres_eks_${RUN}\",\"clusterName\":\"eks-prod-${RUN}\",\"connectionMode\":\"DIRECT\"}"
expect_envelope
expect ".data.clusterName == \"eks-prod-${RUN}\"" "registered cluster name"
CID="$(field '.data.clusterId')"
get_ok "/api/v1/clusters/${CID}/infrastructure" ".data.clusterId == \"${CID}\"" "infrastructure link"
get_ok "/api/v1/clusters/${CID}/connection-status" ".data.clusterId == \"${CID}\" and .data.status == \"PENDING\"" "connection status"
if [[ "${ALLOW_EXTERNAL_CLOUD_CALLS:-}" == "1" ]]; then
  refused 503 POST "/api/v1/clusters/${CID}/reconnect"
else
  note "SKIPPED cluster reconnect: set ALLOW_EXTERNAL_CLOUD_CALLS=1"
fi

cc_finish
