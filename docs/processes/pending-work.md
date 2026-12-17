# Pending work — checkpoint 2026-12-12 (agents stopped on purpose)

Branch `feat/secrets-management-api-local-dev`, PR #200 (open, `CHANGES_REQUESTED` by CodeRabbit, 40+ inline comments, none from a human).
This checkpoint was committed **without a build, vet, test or contract run**, on the owner's instruction ("do not build, commit and push all"). Treat every item below as **unverified** unless it says "tested".

**The pre-commit hook was skipped (`--no-verify`) on the owner's explicit instruction.** The hook ran `go mod verify` (passed) and the contract gate, which **failed with 14 violations** (full list in section 4). The partly written files that cause them are committed as they were left: `src/features/source-control-integration/**` (no `context.yml`), `src/cmd/migrate/**`, `src/cmd/idp/installer_migrate.go`, `src/infra/db/db.migration-runner.go`, `src/features/centralized-observability/centralized-observability.module.go`. Do not push further work on top of this commit without fixing the gate first; CI will fail on it.

## Update 2026-12-14

Fixed and verified (build, vet, `go test -race` on infra, cmd, app, centralized-observability, source-control-integration; kustomize on the three overlays): the build and test compile errors, 13 of the 14 contract violations, the schema lock and the observability OpenAPI schemas. The build error and violation list in sections 0 and 4 are out of date. Not committed.

Remaining gate failure: `src/features/source-control-integration/context.yml` is missing (DC-10).

Owner decisions (2026-12-14):
1. Outbox naming: follow the contract (H-112). Not started.
2. Incident webhook: waiver recorded (incident-management-W001). I-51 is non-waivable per the Integration Contract.
3. `provisional` values: use industry-standard defaults, configurable through config and API. Not started.
4. Observability rule register: approved, not yet written. Raw metric retention 6h (set in Prometheus manifests, not deployed).
5. Source control: GitHub first, then GitLab and other providers.
6. Temporal: deploy it. Not started.

Still open: plaintext lease password response.

Checked later on 2026-12-14: the section 3A middleware items are done; secrets S1-3 is fixed with a guarded dialer (private ranges stay allowed for operator-allowlisted hosts, narrower than the review's ask); lease issue already sends `no-store`; the observability response cap already matches the 4 MiB policy.

Owner decisions, same day:
- Migration reviewers: Jaydeep Vagh and `platform-data` (pending; confirm in the pull request before merge).
- Secrets events go to a NATS JetStream broker. Done: `src/infra/messaging`, `deploy/k8s/base/messaging`.
- Lease password: redesigned to a one-time retrieval token (`POST /api/v1/secrets/leases:retrieve`). The second call still returns the password, so AP-21 is narrowed, not fully met.

Verified on the kind cluster: migration applied, NATS and Temporal running, lease issue/retrieve/renew/revoke, no unpublished secrets events (`check/dev-api-smoke write`, 27 calls). `idp run` now runs every script.

Secrets, later the same day: all 14 events have schemas registered in `contracts/asyncapi/v1.yaml` (with a test); orphaned leases raise `SecretsLeaseOrphaned` and have a runbook (manual retry is `leases:revoke`). Not yet deployed. Still open in secrets: grant-role allowlist and `leases:issue` (F20), DDL forms (F-08), sweeper policy (F-02), H-81, H-40, remaining test gaps.

Audit trail: the per-tenant hash chain is now written on insert (data F-23), verified against the cluster database (31 chains). Not yet deployed. Still open: Merkle roots and durable WORM anchor, retention/erasure, `Recorder` has no caller (features' events are not consumed from the broker yet), `occurred_at_ns` above 2^53. `TestAPEC25_*Postgres` can fail when a running API relays from the same database.

Secrets F20: a connection string lists what may be granted (`grant_roles=a,b`; none listed means nothing can be granted), tenant key and database role creation need `secrets:manage-secrets`, lease issue and retrieve need `secrets:issue-lease`. The API and worker images were redeployed with this; A live call confirmed a developer gets 403 on database role creation and lease issue. Storing a secret on the cluster returns 503: it runs with `APP_ENV=production`, which ignores `SECRETS_DEV_KMS_KEY`, and no real KMS is configured, so the allowlist is unchecked live. In-cluster lease issue also needs TLS on Postgres (`ssl=off` today, and `sslmode=disable` is refused for non-loopback hosts). Also open: `database/migrations/` still holds `20261212140000_create_idp_shared_tenancy_helpers`, which fails `TestDatabasePhase5Architecture_PerFeatureMigrationsAndIsolation`.

Later the same day, on the local kind cluster: the dev overlay now sets `APP_ENV=development`, a dev KMS key, `SECRETS_ALLOWED_DATABASE_HOSTS=postgres.dev.svc` and TLS on Postgres (enabled on the running pod by config reload, without a restart). Live API: lease issue, one-time retrieval, login, revoke and the grant allowlist all passed; this supersedes the 503 note above. `source-control-integration/context.yml` added (status draft), contract checks pass. Postgres data is on `emptyDir`, so any pod restart wipes it. Open decision: the Phase 5 test forbids `database/migrations/`, which the migration runner uses on purpose.

Curl verification, same day: `scripts/check/dev-api-smoke.sh` passes against the deployed API (21 calls; incidents skipped, no webhook token there). `scripts/test/test.curl-api.sh` needs an empty database; on one, 278 checks and a sweep of 80 GET endpoints pass with the `deployment-orchestrator` section left out. Fixed on the way: fresh-database migrations failed on a self-transactional `policy-as-code` file; three stale approval calls; seeding into a hard-coded database; the suite stopping its server before the sweep. Open: `POST /api/v1/deployments` for a service with no SLO fails the run and answers 404 (decide: reject clearly, or allow a first deploy).

Deployed-cluster verification, same day: smoke (31 + 5 calls after an API restart) and a GET sweep of 80 endpoints pass; 183 migrations applied with matching checksums. `automated-rollback` never had a publisher; fixed, 284 queued events delivered. Still open: no outbox relay in `environment-management`, `service-templates`, `slo-management` (rows stay unpublished); nothing consumes the broker, so the audit trail is empty; 35 tables with `tenant_id` lack row security (some are empty `public` copies); paging fails (no PagerDuty configured); ArgoCD tracks GitHub `HEAD`, so these changes show as drift until merged (do not sync: Postgres would restart and lose its data).

Later the same day: outbox relays added for `environment-management` and `slo-management` (verified delivering on the cluster); 7 stale tests updated; the migration runner no longer fails on a database that also holds records under the old `src/features/...` names. Correction: the "183 migrations" above are about 92 migrations plus 91 duplicate records under old names, written when `scripts/migrate/migrate.sh` re-ran them; that script still records the old names (decide: make it call `src/cmd/migrate`). `service-templates` is not built into the platform at all (no routes, no relay). `source-control-integration` is being written by another agent session and does not compile yet. The portal-facing 503 for an unconfigured image scanner no longer names the backend (generic 5xx text by design). `gofmt -l src` lists many unformatted files.

Checks run 2026-12-14, about 12:40 to 13:00 (before the source-control work was finished): `go test -race` on a fresh database (57 packages), contracts, `go vet`, `go mod verify`, three `kubectl kustomize` builds and portal typecheck and tests (22) pass. Curl suite: 278 pass without the deployment-orchestrator section; with it, `POST /api/v1/deployments` for a service with no SLO still returns 404. API tenant isolation holds on the cluster; database row security is not active because the API connects as `postgres`. Published secrets events (159) carry their schemas' required fields; `automated-rollback`, `environment-management` and `slo-management` events have no published schema.

Found while deploying, still open:
- `idp install` stops when the private portal image is missing locally (workaround: build `Dockerfile.typescript` first).
- `idp install` turns on ArgoCD auto-sync with self-heal, which reverts local changes to what is on GitHub.
- The IMG-02 admission policy denies the volume helper pod, so no new volume can be created; dev NATS uses temporary storage.
- External-secrets needs `internal-developer-platform-prod-api-idempotency-fingerprint-key` created in the production secret store.

## 0. First thing to do when you resume

1. `git status` / `git log --oneline -5`. Nothing is running: all five fix/feature agents were stopped mid-edit, so **some files may be half written**.
2. Run **one** build at a time (owner rule): `go build ./... && go vet ./...`. At the last report the build was red: `src/infra/middleware/rbac.middleware.go` used an undefined `requestIDPattern` (the middleware agent was mid-change).
3. `gofmt -l` on changed files, then `go test -vet=all -race` on the changed packages, then `bash scripts/check/check-all-contracts.sh` (last run: 14 violations, listed in section 4).
4. `cd typescript-modules && npm run typecheck && npm test`.
5. Install hooks once: `bash scripts/git-hooks/install.sh` (they were NOT installed when this checkpoint was committed; the pre-push hook runs go test and npm ci/typecheck/test).
6. Only then continue with section 3.

## 1. What is verified (tested at the time) vs not

Tested and passing when written:
- platform-audit-trail `GET /api/v1/audit/events` (closed query schema, no silent limit cap, error mapping 400/500/503/504, cursor-not-found -> 400, OpenAPI rewrite, ADR-007). `go test -race ./src/features/platform-audit-trail/...`: 77 passed. Postgres variants **skip without `DATABASE_URL`**, never run against a real DB. After that run, `KernelRoutes()` was changed to use the RBAC-wrapped handler (**untested**).
- secrets-management: sslmode rule for tenant admin DSNs (weak modes only on loopback IP literals) with tests; lease tunables exposed in `config/default.yaml` -> `config.go` -> `compose.go` (`secretsConfig`); `.env.example` has `SECRETS_DEV_KMS_KEY`, `SECRETS_ALLOWED_DATABASE_HOSTS`.
- Measurement-bug fixes (agent reported its packages passing): incident lease/tick bounds and fencing, secrets sweeper tick deadline, startup inequality checks (`Config.Validate()`), revoke jitter, attempts cap 9 from `integration-policy.yml`. `BuildModule` for incident and secrets now returns `(module, error)`.
- Portal "Dev tools" menu (`typescript-modules/src/shared/ui/dev-tools.tsx`, `src/app/dev-tools/route.ts`, `scripts/run/portal-dev.sh`): `tsc --noEmit` passed; **never opened in a browser**.

Untested edits made after the last test runs:
- `src/app/compose.go`: added `s.IncidentModule.RegisterRoutes(mux)` (the incident API and webhook were never mounted before).
- `context.yml` of incident-management, secrets-management, platform-audit-trail: 18 lines `null: yes: "text"` -> `null: yes # text` (they were invalid YAML; `check-all-contracts.sh` does not parse YAML, so it never noticed).

## 2. Contract review (the five reports are in `docs/processes/contract-reviews-2026-12-12/`)

One review per contract, each read in full: `review-<contract>.md` (findings with rule id, file:line, fix) and `rules-<contract>.md` (rule list). Severity labels S1/S2/S3 are the reviewers' own mapping; the contracts define no scale. Each report ends with what it did **not** read; read those sections before trusting a "compliant" claim.

| Contract | Rules | Findings |
|---|---|---|
| integration v1.0 | 143 | 3 S1, 24 S2, 9 S3 + 14 source-control design findings |
| data v2.0 | 157 | 5 S1, 31 S2, 4 S3 |
| api v2.0 | 155 | 6 S1, 21 S2, 8 S3 |
| measurement v1.0 | ~149 | 8 S1, 13 S2 |
| harmonization v1.0 | 68 H + XC/INV/HE | 4 S1 groups, 15 S2, 5 S3 + 14 source-control findings |

Important consequence: the measurement contract (M-R2) does **not** accept "provisional, owner confirmation pending" as a source. Many values in `config/default.yaml`, `integrations.yml` and `context.yml` are labelled that way and therefore still violate the contract. Making a value configurable is not the same as making it compliant; each needs an owner-sourced input or a measured one.

## 3. Work plan (priority order; ids refer to the review files)

A. **Platform middleware security** (agent stopped mid-way; check `src/infra/middleware/**`, `authz`, `api_defaults.go`). api F4, F5, F6, F7, F18, F23, F24, F35:
   - client headers (`X-Tenant-Id`, `X-Environment`, `X-Change-Freeze`, ...) must never steer authorization; `X-Tenant-Id` is only checked against the principal;
   - never put authorizer/port error text in problem `detail`;
   - idempotency must fail closed (no silent Redis/memory fallback; 503 when the store is down; HMAC fingerprint, never raw bodies with secrets);
   - precedence 401 -> 403 -> 405; map `DeadlineExceeded` -> 504;
   - cursor HMAC secret has no committed default (`api_defaults.go:29`, `config/default.yaml`);
   - `KernelRoutes()` of secrets/incident/observability return unguarded handlers.
B. **Database platform** (agent stopped mid-way; check `database/roles.sql`, `database/config/rls.sql`, `src/infra/db/db.migration-runner.go`, `scripts/migrate/*`, `src/cmd/migrate`, `src/cmd/idp/installer_migrate.go`). data F-04, F-05, F-06, F-07, F-36, DC-173:
   - split the single `idp_app` login that holds every `svc_*` role; remove `GRANT CREATE` from app roles;
   - tenant GUC shape (`app.tenant_id`, uuid cast, raise on missing) instead of `app.current_tenant_id` varchar with `missing_ok`;
   - sanctioned pattern replacing cross-tenant `USING (true)` policies (relay/worker/sweeper);
   - migration runner: advisory lock, `.check.sql`, `.meta.yaml`, no interpolated filenames, out-of-order refusal;
   - FORCE RLS on the RBAC tables.
   The feature agents below were **blocked on the conventions this agent was defining**; its partial output is in the tree and unreviewed.
C. **incident-management** (largest). integration S1-1 (webhook signature + signed timestamp, I-51 non-waivable), I-143 (unique constraint for dedup), I-150 (fencing on pager calls), I-83 (token rotation), I-85 (outbox + audit events), harmonization H-81 (idempotency key template, ledger), H-40/H-30..32 (retries only in adapter; map to the nine PortError kinds; credential errors never retried), data F-01 (timeline append-only trigger), F-17 (`incident_transition` table), F-10/F-11 (public_id, uuid), F-31/F-32 (erasure/retention), registry entries invalid enums (`class: webhook|saas`, `channel: notify`, `degradation: retry-then-escalate`), kill switch (I-15), missing test tiers (H-78), runbook/exit plan.
D. **secrets-management**. integration S1-2 (I-152: orphaned revocation needs a manual-resolution item + alert), S1-3 (I-84/I-56: host check by name only; add DNS + private-range check + IP pinning), api F9 (lease issue returns a plaintext password and bypasses idempotency; needs a **waiver or redesign**), F20 (grant-role allowlist per connection secret, separate `leases:issue` permission), data F-08 (forbidden DDL forms), F-02 (leases sweeper policy), H-81, H-40 (revoke re-drive above the retry cap; partly fixed), outbox relay never starts (`compose.go` passes no Publisher), 13 events without schemas, asyncapi not registered, test gaps (service issue/renew/revoke/sweep, rules, RLS, authz matrix, concurrency).
E. **platform-audit-trail** (REST list done). data F-23 (hash chain/Merkle roots are schema-only: no code writes `chain_seq`, `prev_hash`, `event_hash`, `audit_chain_roots`), F-31 (retention/erasure; plaintext `actor_subject_id`), F-02 (relay `USING (true)`), integration I-141/142 (`occurred_at_ns` integer above 2^53 in `audit.recorded.json`), I-85 (nothing calls `AuditTrailModule.Recorder()`), WORM anchor is memory-only. Issues #195, #196, #197 track parts of this.
F. **centralized-observability** (agent stopped mid-rewrite; module partly wired through `src/app/compose_observability.go`; check what exists). Remaining per api F2/F13, integration (no registry entries, unauthenticated Loki/Tempo/OTLP hostPort, no NetworkPolicies, tag-only images), measurement V6 (16 MiB cap vs policy 4 MiB; add a test that the configured default equals the policy value), harmonization V-12. `context.yml` rule register still needs owner approval (agents may not write it). Component kustomization must be referenced from `deploy/k8s/base/observability/kustomization.yaml`; validate with `kubectl kustomize` on `base/observability`, `base/apps`, `overlays/dev`.
G. **source-control-integration** (new feature; docs written, backend and portal frontend **stopped partway**). Design docs: `docs/features/source-control-integration/`. The harmonization and integration reviews found design violations in those docs (SC-01..SC-14 in `review-harmonization.md`, SCI-1..SCI-14 in `review-integration.md`): idempotency key must follow `<parent>:v:<integration-id>:<ordinal>` + operation ledger, no custom error codes (401/403 are credential kind, not 422), no "rebase once" retry outside the adapter, webhook under `/v1` and the webhooks role with signature + timestamp (GitLab's shared token cannot satisfy I-51), key must include tenant, saga deadline for PR merge + polling fallback, ID-mapping table, offboarding must deregister webhooks, expand/contract for moving environment-management's git client, ASK justification. A correction message was sent to the backend agent before it was stopped; **check whether it applied them**. Its `context.yml` was missing at the last contract run (DC-10).
H. Also from reviews: shared outbox naming H-112 (see decisions), `waivers:` records instead of `deviations:` (H-03), operation_ledger table (H-80), test tiers per H-78, `.package-meta.yaml` structure_contract pin, CODEOWNERS file, runbooks and exit plans (I-123/I-48/I-02/I-189), `check-all-contracts.sh` is too shallow (does not parse YAML, does not check measurement records, `integration-policy.yml`, config, or entries without parameters).
I. Known unfixed measurement items needing owner values: R5 (incident page retry fixed 30s, no jitter), R6/R7 (policy retry arithmetic), R9/R10 (audit relay capacity and timeout), R11/R12 (audit SLO 0.9999 on a 0.9999 Postgres cannot be met), R13 (incident lock/statement timeouts), no `measurements/` directory (V1, M-S1/S2), `integration-policy.yml` entries have no formulas (V2).

## 4. Last known gate state

- `go vet ./...`: clean earlier in the session (before the agents' later edits).
- `bash scripts/check/check-all-contracts.sh` at the last agent report: 14 violations (none in the incident/secrets feature code): missing `src/features/source-control-integration/context.yml`; rule violations in `src/cmd/migrate`, `src/cmd/idp/installer_migrate.go`, `src/infra/db/db.migration-runner.go`, `source-control-integration/.../ci.service.go`; `centralized-observability.module.go` builds a direct `&http.Client` (I-146). Re-run to get the current list.
- Build error at the same time: `requestIDPattern` undefined in `rbac.middleware.go`.

## 5. Owner decisions needed (nothing below was invented by agents)

1. **H-112 outbox naming**: contract wants the shared role `svc_outbox_relay` and table `outbox`; secrets and audit use `svc_secrets_management_relay`/`secrets_outbox` and `svc_platform_audit_trail_relay`/`audit_outbox`. Follow the contract, or keep and record a waiver.
2. **Incident webhook signature scheme**: Alertmanager has no native HMAC; PagerDuty/Opsgenie do. Choose a verifying proxy, or a recorded waiver (I-51 is non-waivable per the integration contract).
3. **Plaintext lease password response** (`POST` issue lease): the API contract has no exception. Needs a redesign or a `waivers:` record with real approvers. Mitigations to apply either way: `Cache-Control: no-store`, nothing logged or fingerprinted, one-time delivery.
4. Source-owned values for every `provisional` parameter (retry budgets, SLO targets, outage durations, relay peak rates, timeouts, TTLs, dedup 300s, escalation 5m/15m, lease TTL 1h/24h). Without them features should fail closed at startup rather than carry an invented default.
5. Rule register approval for centralized-observability; raw metric retention (docs conflict: 48h vs 15d).
6. Which providers are in scope for source-control-integration v1 (GitHub and GitLab were planned first; Bitbucket, Gitea, Azure DevOps after).
7. Whether to deploy Temporal to the cluster: the manifests exist but nothing runs (no pod/service in any namespace), `temporal.host_port` is empty so the legacy in-process pipeline runs, and the server image (1.26.2) and SDK (v1.53.0) pins were not verified against upstream.

## 6. Open GitHub items (nothing was closed)

- PR #200: CodeRabbit `CHANGES_REQUESTED`, ~40 inline comments (secrets-management handler/router/service, `src/cmd/idp/*`, `scripts/run/*`, portal secrets view, `instrument/helper.go`, compose.go lines ~101/102/120). Not triaged.
- The owner mentioned adding review comments themselves; none were found on PR #200 under the owner's login or as markers in the diff. Ask where they are.
- Issues possibly related to this work, **unverified, not closed**: #195, #196, #197 (platform-audit-trail), #198 (secrets Phase 0b), #193 (registry vs code), #192 (API definitions), #191/#190/#189/#188 (API deadlines, pagination, If-Match, idempotency), #184/#183 (RLS, superuser), #182 (secrets in config), #181/#180 (authz and tenant isolation), #170 (outbox delivery), #187 (outbound HTTP).

## 7. Other state worth knowing

- Git provider: there is no API to register a repo or a GitHub/GitLab connection per tenant or service; static config only (`git_provider`, `github_*`, `gitlab_project_id`, `git_host_token`, all empty by default). `gitops-reconciliation` talks to Argo CD, not to a Git host; its webhook verifies GitHub's `X-Hub-Signature-256` only. That gap is what source-control-integration addresses.
- Argo CD default endpoint/token in `config/default.yaml` are placeholders (`argocd.internal:443`, empty token).
- Portal Dev tools reads credentials from the server env set by `scripts/run/portal-dev.sh` (Grafana user/password from the grafana deployment env, Argo CD from `argocd-initial-admin-secret`; Temporal has no login and no web UI). Route returns 404 in production builds.
- One build/test at a time on this machine (owner rule). A separate Gemini tool (`agy`) also builds in `typescript-modules`; do not kill it.
- A stopped agent could have left a scratch database or temporary roles on the dev Postgres (the database-platform agent was told to use a scratch DB and drop it; unconfirmed). Check `\l` and `\du`.
- Recommended order on resume: B (DB conventions) -> A (middleware) -> C/D/E (features, using B's conventions) -> F -> G, re-running the gates in section 0 after each.


## 8. Update 2026-12-16: cluster, Docker and Terraform API program (contract-first)

Branch `feat/portal-ui-consistency-and-e2e`. All work below was written **statically by agents: no build, vet, test, tsc, npm, go mod or contract run**, on the owner's instruction ("do not build until all agents finish"). Treat everything as **unverified**. Nothing is committed. Owner rules in force: contracts (API, data, integration) are binding and must be harmonized; extend existing features, create no new feature; real code only (no in-memory or fake adapters); no hardcoded literals; tenant isolation by Postgres row-level security.

### 8.1 Cluster management (68 endpoints + legacy `/cluster/*` and `/workloads*`)
- Contracts (done, harmonization pending): typed envelopes in `openapi/kubernetes-workload-provisioning/v1/openapi.yaml` and `self-service-provisioning`, 17 JSON Schemas under `json-schema/kubernetes-workload-provisioning/v1/`, 14 AsyncAPI events. Original uncommitted OpenAPI kept at `/tmp/claude-1000/s/867072875633/scratchpad/kwp-openapi.orig.yaml`.
- Backend (written, unverified): routes/handlers for all endpoints, tracing (router, service, adapter), cluster metadata in Postgres (`cluster_metadata`, keyed by owner and cluster, version CAS), 13 events via outbox plus `cluster.registered` in self-service, fail-closed without DB, ProblemDetails fixes, scale `replicas` required. Migrations `20261216100000`, `20261216110000` (kubernetes-workload-provisioning) and `20261216120000` (self-service-provisioning); `database/schema.lock` checksums were computed by hand and **must be re-checked with the repo tooling**.
- CLI (written): 94 commands in `src/cmd/idp/cluster_commands*.go`.
- Frontend (written): "Manage clusters" tab plus registered-clusters panel, all 68 endpoints wired, typed against the schemas.

### 8.2 Docker deployment API (100 operations)
- Contracts done in existing specs (kubernetes-workload-provisioning, deployment-orchestrator, environment-management, service-catalog, image-security, centralized-observability, incident-management), `v1.yaml` and changelog 1.4.0, 26 AsyncAPI events, JSON Schemas, tenant isolation (`tenantId`, RLS notes) added.
- Backend, CLI, frontend: **not started** (held until contracts are harmonized). Plan: stdlib HTTP to the Docker Engine and registry APIs (no new dependencies), one runtime-agnostic `ApplicationDeployment` with Docker and Kubernetes adapters.

### 8.3 Terraform / cloud provisioning (~130 endpoints)
- Contracts: **in progress** (extending infrastructure-as-code, cost-allocation, policy-as-code, self-service-provisioning).
- Backend (isolated worker, queue/outbox, remote state, saved plans bound to workspace, config and state version), CLI, frontend: **not started**.

### 8.3b Not in scope yet
- First inventory sections: organizations/members, operations engine, approvals, monitoring, cluster provisioning. Owner has not said if they are in scope.

### 8.4 In progress right now
- Contract harmonizer: resolving 12 conflicts (ProblemDetails shape, ResponseMeta, envelope `data` type, idempotency on legacy POST /workloads, tenant header declaration, missing request bodies for posture/record-timeline/cloud-resource provision and reconcile, dryRun type, log param types, If-Match vs `version`, ExternalName, `cluster.registered` payload, per-operation If-Match declarations) plus tenant fields and RLS wording.
- Backend: adding **RLS** to every new table (ENABLE/FORCE, tenant policies, session-variable context, relay role, real `tenant_id` column on the self-service outbox), then closing its own gap list: full Go-vs-schema field diff, If-None-Match/304 and limit/cursor checks, legacy envelope, stub Kubernetes client must fail closed, audit adapter must write through platform-audit-trail, unregister must hide the cluster from the self-service list, event-emit failure handling, missing tests.
- Terraform contract author (see 8.3).

### 8.5 Known gaps and decisions
- No contract file has been validated: run `scripts/check/check-all-contracts.sh` and `go test ./src/app -run TestOpenAPI_PerFeatureSpecsAndProblemDetailsParity` (`contract_parity_test.go`) first.
- `v1.yaml` grew about 25k lines: confirm the loader in `src/main.go` accepts OpenAPI 3.1 keywords (`const`, `examples`, `writeOnly`, `discriminator`).
- New problem codes need the Go catalog (`sharedErrors.CatalogProblemSpec`) first; the Docker contracts reuse existing codes.
- DB-level data contract: `context.yml` entities (DC-10 to DC-18) and migrations for the new Docker and Terraform entities are not written.
- Frontend: no consumer for AsyncAPI events (needs an activity view; would be new), `If-None-Match` not sent, `listClusters` reads an array only, legacy test fixtures may miss newly required fields.
- Backend leftovers: `LogClusterAuditAdapter` is log-only, `wireK8sClientAdapter` may fall back to a stub, exec is fail-closed 403 by design, `gofmt -l` lists `rules.go`, `app/bridges`, `middleware/idempotency_effect.go`, `ingress_meta.go`, `supervisor_test.go` (pre-existing).
- Open owner questions: other inventory sections in scope? keep the no-build rule or allow a build per area? users choose approved Terraform templates only or may also upload their own repositories (recommended: both, production limited to approved modules and reviewed plans).

### 8.6 Next steps
1. Harmonizer, Terraform contract author and backend RLS finish.
2. Send consumer-change lists to backend, CLI, frontend.
3. Build Docker and Terraform backend, CLI and frontend against the contracts, RLS from the start.
4. Contract reviewer pass on every endpoint, field, header, status code and event; fix gaps.
5. First build (compile fixes expected in many files), contract gates, tests; then deploy one sample app to one Docker host as the end-to-end proof.

## 9. Update 2026-12-17: fake and in-memory adapters deleted (unbuilt)

Owner order: delete every fake and in-memory adapter; tests use real Postgres only; no build until all implementation is done. Rule added to AGENTS.md, CLAUDE.md, GEMINI.md.
- Deleted 42 files (all `*fake*`, `*memory*`, `*stub*` adapters) plus the memory sections of the gitops outbox and RBAC audit adapters. Module fallbacks now use Postgres (compose already refuses a nil database) or the existing fail-closed adapters.
- Now fail closed with no real adapter yet: infrastructure-as-code SCM and state; deployment-strategies traffic, orchestrator and analysis when Kubernetes or Prometheus is not configured; automated-rollback control plane when canary rollouts are off; cost-allocation billing export.
- Superseded by section 10 below (tests, health checks and curl scripts are now in progress or done there).

## 10. In progress, 2026-12-17 (nothing below is built or run)

Owner rules in force: no build until all development is complete, then one heavy process at a time; tests use real Postgres only; provider values (GCP, GitHub, GitLab) come from the frontend per tenant, never from server config; no hardcoded values; contract order integration > data > api > domain, harmonization breaks conflicts.

Pushed: commit `e9b18de` on `feat/portal-ui-consistency-and-e2e` (fakes deleted, tests moved to Postgres, health probes, workflow permissions, semver 7.8.6, rules in AGENTS.md/CLAUDE.md/GEMINI.md). Pre-commit and pre-push hooks were skipped on the owner's instruction.

### 10.1 Written but not committed (all unverified, never compiled)
- Self-service-provisioning: per-tenant GCP connection (`PUT/GET /api/v1/clusters/gcp-connection`, migration `20261217100000_create_gcp_connections`, secrets bridge), real GKE REST client replacing the in-memory one, `mapProvisionError` maps unavailable to 503.
- Infrastructure-as-code: SCM resolved per tenant from source-control-integration connections (`iac__source_control.bridge.go`, `TenantSCMAdapter`), server-level `IAC_SCM_*` config removed, `context.yml` fake entries replaced.
- Test fixes: policy-as-code illegal-transition assertion, source-control tenant-scoped repo wrapper (no global queue draining).

### 10.2 Agents still running when this was written
- Curl scripts: finished, see 10.7. All agents are done.
- Production fakes audit: finished, see 10.6.

### 10.3 Not started
- Build phase: one `go vet` and test pass at a time against the dev Postgres (port-forward `kubectl -n dev port-forward pod/postgres-0 55432:5432`, `DATABASE_URL` as in `scripts/test/test.db.sh` with port 55432), fix compile errors in the 200+ changed files, run `scripts/check/check-all-contracts.sh`, regenerate `contracts/openapi/v1.yaml` (`scripts/generate/generate.contracts.sh`) and `database/schema.lock`.
- Docker deployment backend, CLI and portal (100 operations); Terraform backend, CLI and portal (about 130 endpoints). No curl scripts for them until a backend exists.
- IaC state backend (terraform state inspect/restore): no backend chosen, stays fail-closed.
- Cost-allocation billing export, deployment-strategies traffic/orchestrator/analysis and automated-rollback control plane: fail closed until configured; real adapters exist for the configured case.
- Portal screens for the new per-tenant connections: GCP connection form, IaC repository registration with service ref `infrastructure-as-code`, GitHub and GitLab connections.
- Bridge unit test for `iac__source_control.bridge.go`.

### 10.4 Owner decisions open
1. GKE: cluster shape (Autopilot is the agent's pick), credential type (static OAuth bearer only; service-account key exchange not implemented), poll interval and operation timeout (sent by the frontend, no defaults), secrets-bridge timeout (reuses `cfg.SourceControl.VerifyTimeoutSeconds`).
2. IaC SCM: repository marker is service ref `infrastructure-as-code`; `iac.stack_file_name` (empty, so SCM stays fail-closed) and `iac.stack_root_path`; commits go to the default branch directly (no protected-branch or pull-request flow); GitHub App auth connections are skipped (no token).
3. Revoke the GitHub token that was pasted into the chat; remove it from `credential.helper store` if stored.

### 10.5 Risks to check on the first build and test run
- Possible duplicate declarations of `registrySchema`, `registryRole`, `pgInsufficientPrivilege` in self-service-provisioning adapters.
- `src/app/compose_audit_test.go`, `contract_parity_test.go` and the contract gate may reject the new bridges or `context.yml` adapter names.
- Policy-as-code: `TestExceptionReconcileExpiredExceptions_Integration` and the AdHoc admission test were checked against the schema but never run.
- Shared dev database: tests use unique IDs, but gitops, environment-management and incident-management tests that touch cross-tenant queues can still pick up leftover rows; environment-management HTTP tests rely on `middlewaretest.As(mux)` for scope.
- Posture read directly from GKE shows service mesh and data-access-log controls as failing (GKE does not expose them); production reads come from the registry.
- Cleanup after the build phase: stop the Postgres port-forward started this session, remove scratch files in the session scratchpad.

### 10.6 Production fakes audit (`docs/processes/production-fakes-audit.md`): 17 findings, 8 fixed, 9 unresolved
Fixed (uncommitted, unbuilt): gitops Argo CD adapter (stub paths removed; live adapter or new fail-closed adapter; tests use an httptest Argo server); gitops secret adapter (Postgres only); disaster-recovery simulated cloud adapter moved to `tests/` as a double, module wires the Google adapter when `gcp.project_id` is set else fails closed; Google DR adapter no-op or always-healthy branches now fail closed; DR repository now persists incidents, failover and failback ops, drills, evidence, restore ops and break-glass grants (new migration `20261217000001_create-dr-failback-operations`); DR drills measure real time and checksums; orchestrator lease store with no database never grants a lease; billing-export port header corrected.
Unresolved:
- kubernetes-workload-provisioning `k8s.adapter.go`: nil-client memory mode with a canned quota; production already fails closed, about 27 test call sites still reach it. Needs a `_test.go` double, then delete the branches.
- `src/infra/clients/cloudresource`: in-memory ledger, used by self-service-provisioning wiring.
- `src/infra/clients/kms`: `mock_kms.go` and `dev_kms.go` (mock is in a non-test file used by other packages' tests; dev KMS is already blocked in production). Owner decision.
- Idempotency middleware memory store: config validation rejects it outside development. Owner decision.
- Orchestration `TriggerInbox`: in-memory, no production caller.
- DR probe latencies 12/18/25 ms are invented.
- service-templates `workload.http.adapter.go:129` returns Accepted with a fallback id (contract decision).
- gitops Argo client timeout is hardcoded at 15s in `gitops-reconciliation.module.go`; needs a config key and a value.
- No real GCP DR backend for cluster readiness, scaling, restore apply, secret sync, gitops health, certificate validity, replication lag or routing lock and read; they fail closed until designed.
Risks from this pass: DR tests use non-UUID tenant ids and will fail on Postgres; the new DR migration has no `.meta.yaml` or `.check.sql`; orchestrator tests that build the module without a database no longer acquire leases; `RunDrill` errors when the replication-lag probe is unavailable; `Update*` methods now return not-found when no row matches; possible type mismatches in the new DR adapter code (for example `DisasterScope` and `FailoverMode` conversions).

### 10.7 Curl scripts (`docs/processes/curl-coverage.md`, `scripts/test/features/`, `scripts/test/lib/contract_curl.sh`)
586 operations in the matrix; every operation with a backend is covered; 211 marked "backend not implemented" (all Docker host and application APIs, all Terraform and cloud APIs, cluster register-from-infrastructure, reconnect, connection-status and infrastructure, Terraform policy-check). Scripts pass `bash -n` and have never been run. Needs `curl` and `jq`; env names follow `dev-api-smoke.sh` (`API_URL` or `API_BASE`, `RBAC_BOOTSTRAP_SECRET`, `TENANT_ID`, `INCIDENT_WEBHOOK_TOKEN`). Gating: source-control full flow needs `SCM_GITHUB_TOKEN`+`SCM_GITHUB_REPO` and/or `SCM_GITLAB_TOKEN`+`SCM_GITLAB_REPO` (writes to the real repository also need `SCM_ALLOW_REPO_WRITES=1`); node cordon and uncordon need `CLUSTER_ALLOW_NODE_MUTATION=1`; service-template publish needs the `TEMPLATE_*` signed-release variables. Unconfigured external systems assert the documented 503 or 424 and print a NOTE.
Contract gaps found (fix contracts first): IaC per-feature spec covers only the unimplemented Terraform program, the implemented `/api/v1/iac/*` is only in `openapi/v1.yaml` with loose schemas and no 503/424; only 3 of about 28 cluster mutations declare `If-Match` and DELETE lacks `Idempotency-Key`; automated-rollback paths lack `/api/v1` and `/v1/preview-edge-settings` lacks `/api`; cost-allocation requires `x-client-id` and `x-idempotency-key` instead of `Idempotency-Key`; DR `:approve` requires `x-tenant-id`; slo-management and service-templates ProblemDetails require only `detail`; several operations list no 401 or 403; SCM `credentialRefs` and `authScheme` values and cluster `quotaPreset` values are not in the contract; `POST /deployments/{id}/rollback` may have no backend.
Unchecked: response field names such as `.data.id` and `.data.state` are guesses in places (with `//` fallbacks); the older suites are matched by path only, so their coverage may be shallow; Developer-token 403 checks assume no broader default role.

## 11. Update 2026-12-17 (later): Docker, CodeQL fix, re-check of fakes and contract gaps

Same rules as sections 9 and 10: nothing below was built, vetted, type-checked or run. Commit `6b07bb3` (signed, hooks skipped on the owner's instruction) was pushed to `feat/portal-ui-consistency-and-e2e` with the Docker work. The stored git login (`JaydeepBlute`) has no write access to the repository; the push used a token the owner pasted into the chat. That token and the one from section 10.4 must be revoked.

### 11.1 Docker host API (committed, unverified)
- Backend in `src/features/kubernetes-workload-provisioning` (`*.docker.*` files): 36 operations on 27 paths, table `docker_hosts` (migration `20261217110000`, RLS), Docker Engine HTTP adapter (unix socket or TCP+TLS), secrets bridge `workload__docker_secrets.bridge.go`, outbox events, tests.
- Portal: "Docker hosts" tab in `typescript-modules/src/features/cluster-overview` (`docker-host.*` files); four existing cluster files now export helpers the tab reuses.
- Fail-closed or partial by design: volume delete always 422 (no approval source), `registryId` 422, log `follow=true` 400, SSH and AGENT endpoint types 422, image pull is synchronous, no "host in use" 409, no log redaction, host stats only memory total and container count.
- Not started: Docker CLI commands (36), async pull (needs an operations table), registry credentials, volume deletion approvals, tenant-sharing rule for one engine.
- Owner decisions: endpoint allow-lists (`allowed_unix_sockets`, `allowed_tcp_hosts`; empty means every host is rejected; server-admin only, never tenant-editable), approval source, registry source, host linking, log redaction rules, SSH and AGENT scope, whether two tenants may register one engine.

### 11.2 In progress, not committed
- Docker settings: config defaults (`engine_api_version` 1.44, request timeout 30, pull timeout 600, response cap 4 MiB, log tail 200 and 5000, label keys `io.idp.app-id` and `io.idp.deployment-id`, ceilings 120, 3600 and 10000), per-tenant override table `docker_settings`, `GET/PUT/DELETE /api/v1/docker/settings`, portal Settings sub-tab. An agent was still writing this when the section was written; check `git status` for what landed. Values not from a standard: timeouts, ceilings and label key names are engineering choices; 1.44 is chosen because Docker's API is backward compatible (newest seen was 1.56, unconfirmed).
- CodeQL `go/request-forgery` fix in the GKE client: tenant `apiBaseUrl` was sent the GCP bearer token with no host check. Now only exact origins on `gcp.allowed_api_base_urls` (default `https://container.googleapis.com`) are called, the allowlist entry is the URL used, and `PUT /clusters/gcp-connection` returns 422 for others. Files: `src/infra/clients/cluster/cluster_client.go`, the tenant GKE adapter, the self-service module and service, `compose.go`, `config.go`, `default.yaml`, `env.schema`, tests. `NewTenantGKEClusterAdapter` gained an argument; tenants with a saved URL outside the list now fail until the list is updated. Other tenant-supplied URL calls (source-control connections) may trigger the same CodeQL query; not checked.

### 11.3 Production fakes re-checked against the code (section 10.6)
Now resolved (checked in code, not run):
- `k8s.adapter.go`: nil client returns "kubernetes client is not configured"; no memory mode.
- `cloudresource`: the ledger is a Kubernetes ConfigMap through the real client; a nil client fails closed.
- Idempotency memory store: `config.go` rejects `api.idempotency.store: memory` in every environment. A memory store remains in `src/infra/middleware/middlewaretest/idempotency.go`, a non-`_test.go` test helper package; decide whether that satisfies the rule.
- `TriggerInbox`: the type no longer exists; only a stale mention in the file header comment.
- DR probe latencies: measured with `time.Since`; the invented 12, 18 and 25 ms are gone.
- service-templates: a response without a workload request id is now an error, not an Accepted result with a fallback id.
- Argo CD timeout: read from `ArgoCD.TimeoutSeconds`; the client is only built when endpoint, token and timeout are set. Check that `config/default.yaml` has a value you want.
- KMS mock: moved to `src/infra/clients/kms/mock_kms_test.go`.

Still open or new:
- KMS has no real adapter wired. `dev_kms.go` is deleted and `compose.go` no longer mentions KMS, so secrets-management has no key client outside tests and fails closed. `src/cmd/idp/local_dev.go`, `.env.example` and `deploy/k8s/overlays/dev/kustomization.yaml` still set `SECRETS_DEV_KMS_KEY`, which nothing reads now. The overlay contains a key value in plain text in git; rotate it or remove it. Decision needed: GCP KMS adapter, or a documented dev path.
- DR real GCP backends for cluster readiness, workload scaling, restore apply, secret sync, gitops health, certificate validity, replication lag and routing lock still missing (they fail closed).
- `docs/processes/production-fakes-audit.md` rows 9, 10, 13, 14, 15, 16 are out of date (now resolved as above).

### 11.4 Contract gaps re-checked (still true)
- Only 3 of 27 cluster mutations declare `If-Match` (`kubernetes-workload-provisioning/v1/openapi.yaml`).
- `cost-allocation` still uses `x-client-id` and `x-idempotency-key` (7 mentions) instead of `Idempotency-Key`.
- `disaster-recovery` still has `x-tenant-id` (19 mentions, including `:approve`).
- `automated-rollback` paths still start at `/automated-rollback/...` without `/api/v1`.
- Data contract: `docker_hosts` is in `context.yml`; Terraform tables do not exist yet. `docker_settings` pending the agent above.
- Not verified: whether the harmonizer finished its 12 conflicts; IaC per-feature spec gaps; missing 401/403 declarations.

### 11.5 Next steps
1. Lift the no-build rule once and run the first pass (section 10.3); everything above sits on uncompiled code.
2. Check what the settings agent wrote, then commit and push the CodeQL fix and settings work (PR needs CI, CodeQL, Code Quality, approvals).
3. Decide KMS, the Docker allow-lists and approvals, then Docker CLI and async pull; Terraform program after the first build passes.

## Editable settings, requirements and failure guidance

Done for deploy and build: `GET/PUT /api/v1/deployments/settings` lists each requirement with level (critical, recommended, optional), met state, why and how to fix, saves the per-tenant image prefix (`deployment_orchestrator.build_settings`), and returns the failure guides the portal shows under a failed run.

Still to move to the same pattern (an items list with level, why, fix, and an edit path for what a tenant may change): Docker host settings, source control (public webhook URL, connection), image security policy, observability links, cluster and environment limits, and failure guides for the other features' failed runs.
