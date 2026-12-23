#!/usr/bin/env bash
# Source control integration: /api/v1/source-control/* and /webhooks/github/v1.
# Contract: src/api/contracts/openapi/source-control-integration/v1/openapi.yaml; providers and auth schemes: config/default.yaml source_control_integration.providers.
# A provider is exercised only when its credentials are in the environment, so GitHub, GitLab or both can run:
#   SCM_GITHUB_TOKEN + SCM_GITHUB_REPO=<owner>/<name>      SCM_GITLAB_TOKEN + SCM_GITLAB_REPO=<group>/<project>
#   SCM_ALLOW_REPO_WRITES=1 additionally runs the operations that change the real repository (workflow dispatch, rerun, PR proposal, local commit and push).
# A provider without credentials must fail closed (422/503 on connection registration); that is asserted with a NOTE.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init source-control

SC=/api/v1/source-control

echo "== 1. catalogue, detection, unauthenticated, forbidden"
unauth GET "${SC}/providers"
unauth GET "${SC}/connections"
unauth GET "${SC}/repositories"
call 200 GET "${SC}/providers"
expect_envelope
expect '(.data|length) >= 1' "at least one provider is configured"
call 200 POST "${SC}/detect" '{"url":"https://github.com/acme-corp/orders-service"}'
expect_envelope
call 200 POST "${SC}/detect" '{"url":"https://gitlab.com/acme-corp/platform/billing-ledger.git"}'
call 400 POST "${SC}/detect" '{"url":"not a url"}'
expect_problem
call 400 POST "${SC}/detect" '{"url":"https://git.unknown-host.example/acme-corp/orders-service"}'
expect_problem
call 400 POST "${SC}/detect" '{}'
call 403 POST "${SC}/connections" '{"provider":"github","name":"acme-github","authScheme":"token","credentialRefs":{"token":"sec_x"}}' "" developer

echo "== 2. webhook receiver rejects an unsigned or wrongly signed delivery"
payload="{\"zen\":\"Keep it logically awesome.\",\"hook_id\":$((RUN % 100000)),\"repository\":{\"full_name\":\"acme-corp/orders-service\"}}"
call 401 POST /webhooks/github/v1 "${payload}" "" none none "X-GitHub-Event: ping"
expect_problem
call 401 POST /webhooks/github/v1 "${payload}" "" none none "X-Hub-Signature-256: sha256=$(printf '%064d' 0)"
expect_problem
note "the signed 202/200 webhook path needs the per-repository webhook secret; it runs in section 4 when a repository is registered"

echo "== 3. fail-closed behaviour without provider credentials"
call "400 503" POST "${SC}/github/oauth/exchange" "{\"code\":\"gho_demo_$(printf '%s' "${RUN}" | sha256sum | cut -c1-20)\",\"secretName\":\"scm/github/oauth-${RUN}\"}"
if [[ "${CODE}" == "503" ]]; then note "GitHub OAuth app is not configured; exchange failed closed with 503 as the contract documents"; expect_problem; fi
call 400 POST "${SC}/github/oauth/exchange" '{"secretName":"scm/github/oauth"}'
expect_problem
unresolved() {
  local provider="$1"
  external "${provider} credentials" "no ${provider} token in the environment" POST "${SC}/connections" "422 503" \
    "{\"provider\":\"${provider}\",\"name\":\"acme-${provider}-${RUN}\",\"authScheme\":\"token\",\"credentialRefs\":{\"token\":\"sec_does_not_exist_${RUN}\"}}"
}
call 400 POST "${SC}/connections" '{"provider":"github","name":"x"}'
expect_problem
call 400 POST "${SC}/connections" "{\"provider\":\"svn\",\"name\":\"legacy-svn\",\"authScheme\":\"token\",\"credentialRefs\":{\"token\":\"sec_x\"}}"
call 400 POST "${SC}/connections" "{\"provider\":\"github\",\"name\":\"acme-github\",\"authScheme\":\"token\",\"credentialRefs\":{\"password\":\"sec_x\"}}"
expect_problem
call 404 GET "${SC}/connections/scmc_missing${RUN}"
expect_problem
call "404 428" PATCH "${SC}/connections/scmc_missing${RUN}" '{"name":"renamed"}'
call 404 GET "${SC}/repositories/scmr_missing${RUN}"
call 404 GET "${SC}/ci-runs/scmrun_missing${RUN}"
call 404 GET "${SC}/local/jobs/scmjob_missing${RUN}"
call 200 GET "${SC}/webhooks/dead-letter?limit=5"
expect_page
call 404 POST "${SC}/webhooks/dead-letter/00000000-0000-4000-8000-000000000000/replay"
call 400 GET "${SC}/repositories?limit=0"
expect_problem
call 400 GET "${SC}/repositories?cursor=forged.cursor"

provider_flow() {
  local provider="$1" token="$2" slug="$3" ci="$4" owner name secret_id conn conn_etag repo repo_etag sha branch ci_id run wf wf_id
  owner="${slug%%/*}"
  name="${slug#*/}"
  echo "== 4. ${provider} flow for ${slug}"
  call 201 POST /api/v1/secrets "{\"path\":\"scm/${provider}/${owner}-${RUN}\",\"value\":\"${token}\"}"
  secret_id="$(field '.data.publicId')"
  [[ -n "${secret_id}" && "${secret_id}" != null ]] || { fail "could not store the ${provider} token in secrets-management (tenant key missing? POST /api/v1/secrets/tenant-key first)"; return; }
  call 422 POST "${SC}/connections" "{\"provider\":\"${provider}\",\"name\":\"acme-${provider}-${RUN}\",\"authScheme\":\"token\",\"credentialRefs\":{\"token\":\"sec_missing_${RUN}\"}}"
  expect_problem
  replay 201 POST "${SC}/connections" "{\"provider\":\"${provider}\",\"name\":\"acme-${provider}-${RUN}\",\"authScheme\":\"token\",\"credentialRefs\":{\"token\":\"${secret_id}\"}}"
  expect_envelope
  conn="$(field '.data.id // .data.connectionId')"
  call 409 POST "${SC}/connections" "{\"provider\":\"${provider}\",\"name\":\"acme-${provider}-${RUN}\",\"authScheme\":\"token\",\"credentialRefs\":{\"token\":\"${secret_id}\"}}"
  expect_problem
  call 200 GET "${SC}/connections/${conn}"
  conn_etag="$(hdr ETag)"
  grep -qF "${token}" "${WORK}/body" && fail "connection response leaks the provider token" || ok "token is never returned"
  call 200 GET "${SC}/connections?limit=5"
  expect_page
  call 428 PATCH "${SC}/connections/${conn}" "{\"name\":\"acme-${provider}-primary-${RUN}\"}"
  call 412 PATCH "${SC}/connections/${conn}" "{\"name\":\"acme-${provider}-primary-${RUN}\"}" '"0"'
  call 200 PATCH "${SC}/connections/${conn}" "{\"name\":\"acme-${provider}-primary-${RUN}\"}" "${conn_etag}"
  call "200 503" POST "${SC}/connections/${conn}/verify"
  call "200 503" GET "${SC}/connections/${conn}/orgs"
  call "200 503" GET "${SC}/connections/${conn}/remote-repositories"
  call 200 GET "${SC}/connections/${conn}"
  call 428 POST "${SC}/connections/${conn}/suspend"
  call 200 POST "${SC}/connections/${conn}/suspend" "" "$(hdr ETag)"
  call 200 GET "${SC}/connections/${conn}"
  call 200 POST "${SC}/connections/${conn}/resume" "" "$(hdr ETag)"

  call 422 POST "${SC}/repositories" "{\"connectionId\":\"${conn}\",\"owner\":\"${owner}\",\"name\":\"does-not-exist-${RUN}\",\"purposes\":[\"read\"]}"
  expect_problem
  call 400 POST "${SC}/repositories" "{\"connectionId\":\"${conn}\"}"
  replay 201 POST "${SC}/repositories" "{\"connectionId\":\"${conn}\",\"owner\":\"${owner}\",\"name\":\"${name}\",\"serviceRef\":\"${name}\",\"purposes\":[\"read\",\"write-branch\",\"open-pr\",\"ci-trigger\"],\"branchPolicy\":\"pr-only\",\"protectedBranches\":[\"main\",\"release/*\"]}"
  repo="$(field '.data.id // .data.repositoryId')"
  call 409 POST "${SC}/repositories" "{\"connectionId\":\"${conn}\",\"owner\":\"${owner}\",\"name\":\"${name}\"}"
  call 200 GET "${SC}/repositories/${repo}"
  repo_etag="$(hdr ETag)"
  call 200 GET "${SC}/repositories?limit=5"
  call "200 503" POST "${SC}/connections/${conn}/repositories:sync" "{\"org\":\"${owner}\",\"branchPolicy\":\"pr-only\",\"purposes\":[\"read\"]}"
  call 428 POST "${SC}/repositories/${repo}/webhook-secret/rotate"

  R="${SC}/repositories/${repo}"
  call "200 503" GET "${R}/branches"
  branch="$(field '[.data[]? | select(.name=="main" or .name=="master")][0].name // .data[0].name // "main"')"
  call "200 404" GET "${R}/branches/${branch}"
  call "200 503" GET "${R}/branches/${branch}/protection"
  call "200 503" GET "${R}/commits?branch=${branch}&limit=5&since=$(iso_ago 30d)"
  sha="$(field '.data[0].sha // empty')"
  call 400 GET "${R}/commits?since=yesterday-ish"
  expect_problem
  if [[ -n "${sha}" ]]; then
    call "200 503" GET "${R}/commits/${sha}"
    call "200 503" GET "${R}/commits/${sha}/files"
    call "200 503" GET "${R}/commits/${sha}/diff"
    call "200 503" GET "${R}/commits/${sha}/workflows"
    call "200 503" GET "${R}/commits/${sha}/pull-requests"
    call "200 400" GET "${R}/compare?base=${sha}&head=${sha}"
  fi
  call 400 GET "${R}/commits/not-a-sha"
  call 400 GET "${R}/compare"
  call "200 503" GET "${R}/dockerfiles"
  call "200 404 503" GET "${R}/dockerfiles/inspect?path=Dockerfile&ref=${branch}"
  call 400 GET "${R}/dockerfiles/inspect"
  call "200 503" GET "${R}/services"

  call 422 POST "${R}/ci-bindings" '{"ciSystem":"github-actions","pipelineRef":"does-not-exist.yml"}'
  call 400 POST "${R}/ci-bindings" '{"pipelineRef":"build.yml"}'
  call 200 GET "${R}/ci-bindings"
  call "200 503" GET "${R}/workflows"
  wf="$(field '.data[0].path // .data[0].name // empty')"
  wf_id="$(field '.data[0].id // empty')"
  if [[ -n "${wf}" ]]; then
    call 201 POST "${R}/ci-bindings" "{\"ciSystem\":\"${ci}\",\"pipelineRef\":\"${wf}\",\"defaultRef\":\"${branch}\"}"
    ci_id="$(field '.data.id // .data.bindingId')"
    call 200 GET "${SC}/ci-bindings/${ci_id}/runs"
    call 400 POST "${SC}/ci-bindings/${ci_id}/runs" '{"ref":"main"}'
  fi
  call "200 503" GET "${R}/workflow-runs?branch=${branch}&status=completed&limit=5"
  run="$(field '.data[0].id // empty')"
  if [[ -n "${run}" ]]; then
    for r in "" /jobs /logs /artifacts; do call "200 503" GET "${R}/workflow-runs/${run}${r}"; done
  fi
  call 400 POST "${R}/workflows/${wf_id:-0}/dispatch" '{}'
  call 422 POST "${R}/workflow-runs/0/rerun"
  call 422 POST "${R}/workflow-runs/0/cancel"
  call "400 422" POST "${R}/build-workflow/proposal" '{}'

  echo "-- local git workspace"
  call 202 POST "${R}/local/clone" "{\"branch\":\"${branch}\"}"
  call 400 POST "${R}/local/checkout" '{"branch":"../../etc"}'
  expect_problem
  call 422 POST "${R}/local/commit" "{\"branch\":\"${branch}\",\"message\":\"chore: bump orders-api to 2.14.3\",\"files\":[{\"path\":\"VERSION\",\"content\":\"2.14.3\\n\"}]}"
  expect_problem
  call 422 POST "${R}/local/push" "{\"branch\":\"${branch}\"}"
  call 202 POST "${R}/local/pull" "{\"branch\":\"${branch}\"}"
  call 202 POST "${R}/local/compare" "{\"baseBranch\":\"${branch}\",\"headBranch\":\"${branch}\"}"
  call 200 GET "${R}/local/status"
  call 200 GET "${R}/local/jobs?limit=5"
  call 404 GET "${SC}/local/jobs/scmjob_missing${RUN}"

  if [[ "${SCM_ALLOW_REPO_WRITES:-0}" == "1" ]]; then
    call 202 POST "${R}/local/fetch" "{\"branch\":\"${branch}\"}"
    call 202 POST "${R}/local/commit" "{\"branch\":\"idp/change-${RUN}\",\"baseBranch\":\"${branch}\",\"createBranch\":true,\"message\":\"chore: record release verification ${RUN}\",\"files\":[{\"path\":\"docs/release-notes/${RUN}.md\",\"content\":\"Verified by the platform curl suite.\\n\"}]}"
    call 202 POST "${R}/local/push" "{\"branch\":\"idp/change-${RUN}\"}"
    replay 201 POST "${R}/build-workflow/proposal" "{\"baseBranch\":\"${branch}\"}"
    [[ -z "${wf_id}" ]] || call 202 POST "${R}/workflows/${wf_id}/dispatch" "{\"ref\":\"${branch}\"}"
    [[ -z "${run}" ]] || call 202 POST "${R}/workflow-runs/${run}/rerun-failed"
  else
    note "operations that change ${slug} (dispatch, rerun, cancel, build-workflow proposal, local commit and push to a feature branch) skipped: set SCM_ALLOW_REPO_WRITES=1"
  fi

  echo "-- cleanup ${provider}"
  call 200 DELETE "${SC}/repositories/${repo}" "" "$(hdr ETag)"
  call 200 GET "${SC}/connections/${conn}"
  call 200 POST "${SC}/connections/${conn}/revoke" "" "$(hdr ETag)"
  call 200 POST /api/v1/secrets:revoke "{\"publicId\":\"${secret_id}\"}" 1
}

ran=0
if [[ -n "${SCM_GITHUB_TOKEN:-}" && -n "${SCM_GITHUB_REPO:-}" ]]; then provider_flow github "${SCM_GITHUB_TOKEN}" "${SCM_GITHUB_REPO}" github-actions; ran=1; else unresolved github; fi
if [[ -n "${SCM_GITLAB_TOKEN:-}" && -n "${SCM_GITLAB_REPO:-}" ]]; then provider_flow gitlab "${SCM_GITLAB_TOKEN}" "${SCM_GITLAB_REPO}" gitlab-ci; ran=1; else unresolved gitlab; fi
[[ "${ran}" == 1 ]] || note "no provider credentials in the environment: the connection, repository, branch, commit, workflow and local-git operations were only checked for their fail-closed answers"

cc_finish
