#!/usr/bin/env bash
# Self-service provisioning cloud discovery, operations, posture (GET+POST), and cluster-from-infrastructure.
# Contract: src/api/contracts/openapi/self-service-provisioning/v1/openapi.yaml (43+ cloud & cluster-infra operations).
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init self-service-cloud

echo "== 1. cloud-resources collection, validation, and subresources"
unauth GET /api/v1/cloud-resources
call 400 GET "/api/v1/cloud-resources?provider=AZURE"
expect_problem
call 400 GET "/api/v1/cloud-resources?limit=999"
expect_problem
call 200 GET /api/v1/cloud-resources
expect_envelope
expect_keys .data items truncated partial
expect '.meta.page.hasMore | type == "boolean"' "cloud-resources pagination meta"

WI_BODY="{\"project_id\":\"proj-${RUN}\",\"ksa_name\":\"app-sa-${RUN}\",\"namespace\":\"orders-prod\",\"gsa_email\":\"app@proj.iam.gserviceaccount.com\",\"role_bindings\":[\"roles/storage.objectViewer\"],\"metadata\":{\"request_id\":\"req-${RUN}\",\"owner\":\"platform@acme.io\",\"cost_center\":\"CC-100\",\"workload_id\":\"orders-api\",\"environment\":\"production\"}}"
unauth POST /api/v1/cloud-resources "${WI_BODY}"
forbidden POST /api/v1/cloud-resources "${WI_BODY}"
call "201 503" POST /api/v1/cloud-resources "${WI_BODY}"
call 200 POST /api/v1/cloud-resources/reconcile '{"activeWorkloadIds":["orders-api"]}'
expect_envelope

MISSING_RES="cres_missing_${RUN}"
unauth DELETE "/api/v1/cloud-resources/${MISSING_RES}"
forbidden DELETE "/api/v1/cloud-resources/${MISSING_RES}"
call 400 GET "/api/v1/cloud-resources/bad!id"
expect_problem
call 404 GET "/api/v1/cloud-resources/${MISSING_RES}"
expect_problem
call 404 DELETE "/api/v1/cloud-resources/${MISSING_RES}" "" '"1"'
expect_problem
for sub in relationships history tags terraform; do
  call 404 GET "/api/v1/cloud-resources/${MISSING_RES}/${sub}"
  expect_problem
done
call 400 GET "/api/v1/cloud-resources/${MISSING_RES}/metrics?window=INVALID"
expect_problem
call 404 GET "/api/v1/cloud-resources/${MISSING_RES}/metrics?window=PT1H"
expect_problem
call 404 POST "/api/v1/cloud-resources/${MISSING_RES}/refresh"
expect_problem
call 404 GET "/api/v1/cloud-operations/cop_missing_${RUN}"
expect_problem

echo "== 2. AWS discovery and EC2 power actions (14 endpoints)"
unauth GET /api/v1/cloud/aws/accounts
for aws_ep in \
  /api/v1/cloud/aws/accounts \
  /api/v1/cloud/aws/regions \
  /api/v1/cloud/aws/ec2/instances \
  /api/v1/cloud/aws/ecs/clusters \
  /api/v1/cloud/aws/ecs/clusters/default/services \
  /api/v1/cloud/aws/eks/clusters \
  /api/v1/cloud/aws/rds/instances \
  /api/v1/cloud/aws/s3/buckets \
  /api/v1/cloud/aws/ecr/repositories \
  /api/v1/cloud/aws/vpcs \
  /api/v1/cloud/aws/load-balancers; do
  call 200 GET "${aws_ep}"
  expect_envelope
  expect_keys .data items truncated partial
done
call 200 GET /api/v1/cloud/aws/regions
expect '.data.items | length > 0' "AWS configured regions returned"
call 404 GET "/api/v1/cloud/aws/ec2/instances/i-missing-${RUN}"
expect_problem
AWS_PWR="{\"connectionId\":\"conn-aws-${RUN}\",\"region\":\"us-east-1\"}"
forbidden POST "/api/v1/cloud/aws/ec2/instances/i-${RUN}/start" "${AWS_PWR}"
call 400 POST "/api/v1/cloud/aws/ec2/instances/i-${RUN}/start" '{"connectionId":"c1","region":""}'
expect_problem
external "AWS EC2" "AWS_STS_ENDPOINT" POST "/api/v1/cloud/aws/ec2/instances/i-${RUN}/start" "202 503" "${AWS_PWR}"
if [[ "${CODE}" == "202" ]]; then
  OP_ID="$(field '.data.operationId')"
  call 200 GET "/api/v1/cloud-operations/${OP_ID}"
  expect_envelope
fi
external "AWS EC2" "AWS_STS_ENDPOINT" POST "/api/v1/cloud/aws/ec2/instances/i-${RUN}/stop" "202 503" "${AWS_PWR}"

echo "== 3. GCP discovery and Compute Engine power actions (13 endpoints)"
unauth GET /api/v1/cloud/gcp/projects
for gcp_ep in \
  /api/v1/cloud/gcp/projects \
  /api/v1/cloud/gcp/regions \
  /api/v1/cloud/gcp/compute/instances \
  /api/v1/cloud/gcp/gke/clusters \
  /api/v1/cloud/gcp/cloud-run/services \
  /api/v1/cloud/gcp/cloud-sql/instances \
  /api/v1/cloud/gcp/storage/buckets \
  /api/v1/cloud/gcp/artifact-registry/repositories \
  /api/v1/cloud/gcp/networks \
  /api/v1/cloud/gcp/load-balancers; do
  call 200 GET "${gcp_ep}"
  expect_envelope
  expect_keys .data items truncated partial
done
call 200 GET /api/v1/cloud/gcp/regions
expect '.data.items | length > 0' "GCP configured regions returned"
call 404 GET "/api/v1/cloud/gcp/compute/instances/gce-missing-${RUN}"
expect_problem
GCP_PWR="{\"connectionId\":\"conn-gcp-${RUN}\",\"zone\":\"us-central1-a\"}"
forbidden POST "/api/v1/cloud/gcp/compute/instances/gce-${RUN}/start" "${GCP_PWR}"
call 400 POST "/api/v1/cloud/gcp/compute/instances/gce-${RUN}/start" '{"connectionId":"c1","zone":"bad-zone"}'
expect_problem
external "GCP Compute" "CLOUD_SQL_ADMIN_BASE_URL" POST "/api/v1/cloud/gcp/compute/instances/gce-${RUN}/start" "202 503" "${GCP_PWR}"
external "GCP Compute" "CLOUD_SQL_ADMIN_BASE_URL" POST "/api/v1/cloud/gcp/compute/instances/gce-${RUN}/stop" "202 503" "${GCP_PWR}"

echo "== 4. cluster posture GET + POST and cluster-from-infrastructure"
unauth GET "/api/v1/clusters/posture?clusterId=missing-${RUN}"
unauth POST "/api/v1/clusters/posture?clusterId=missing-${RUN}"
forbidden POST "/api/v1/clusters/posture?clusterId=missing-${RUN}"
call 400 POST "/api/v1/clusters/posture?clusterId=missing-${RUN}" "" "" auth none
expect_problem
call 404 GET "/api/v1/clusters/posture?clusterId=missing-${RUN}"
expect_problem
call 404 POST "/api/v1/clusters/posture?clusterId=missing-${RUN}"
expect_problem

REG_BODY="{\"infrastructureProjectId\":\"proj-${RUN}\",\"provider\":\"AWS\",\"clusterResourceId\":\"cres_eks_${RUN}\",\"clusterName\":\"eks-prod-${RUN}\",\"connectionMode\":\"DIRECT\"}"
unauth POST /api/v1/clusters/register-from-infrastructure "${REG_BODY}"
forbidden POST /api/v1/clusters/register-from-infrastructure "${REG_BODY}"
call 400 POST /api/v1/clusters/register-from-infrastructure "${REG_BODY}" "" auth none
expect_problem
call 400 POST /api/v1/clusters/register-from-infrastructure '{"infrastructureProjectId":"p1","provider":"AZURE","clusterResourceId":"r1","clusterName":"c1","connectionMode":"DIRECT"}'
expect_problem
replay 201 POST /api/v1/clusters/register-from-infrastructure "${REG_BODY}"
expect_envelope
expect_keys .data tenantId clusterId infrastructureProjectId provider clusterResourceId clusterName connectionMode connectionStatus registeredBy registeredAt
CID="$(field '.data.clusterId')"
call 200 GET "/api/v1/clusters/${CID}/infrastructure"
expect_envelope
expect ".data.clusterId == \"${CID}\"" "infrastructure link matches clusterId"
call 200 GET "/api/v1/clusters/${CID}/connection-status"
expect_envelope
expect_keys .data tenantId clusterId status connectionMode apiServerReachable
external "Cluster Reconnect" "AWS_STS_ENDPOINT" POST "/api/v1/clusters/${CID}/reconnect" "202 503"
if [[ "${CODE}" == "202" ]]; then
  RECON_OP="$(field '.data.operationId')"
  call 200 GET "/api/v1/cloud-operations/${RECON_OP}"
  expect_envelope
fi
call 404 GET "/api/v1/clusters/cls_missing_${RUN}/infrastructure"
expect_problem
call 404 GET "/api/v1/clusters/cls_missing_${RUN}/connection-status"
expect_problem
call 404 POST "/api/v1/clusters/cls_missing_${RUN}/reconnect"
expect_problem
cc_finish
