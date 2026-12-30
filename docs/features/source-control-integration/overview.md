# Source Control & CI Integration — Overview & Decision Trees

Status: ACTIVE (implemented and wired in `src/app/compose.go` / `src/app/compose_source_control.go`; 5 `.up.sql` migrations, 55 OpenAPI paths). Historical design note below originally drafted pre-code — numeric defaults live in `config/default.yaml` under `source_control_integration:` and are never hardcoded.

## 0. Why this feature exists

Today the Git host is configured once, statically, in `config/default.yaml` (`git_provider`, `github_*`, `gitlab_project_id`, `git_host_token`). Consequences:
- A platform with many tenants and services cannot say "this service lives in *that* repository on *that* host".
- Deploys cannot push commits on their own; they rely on someone having wired Argo CD to a repo by hand.
- CI (build/test pipelines) has no connection record at all (`ci_runner_base_url` is a single string).
- Only GitHub and GitLab exist, each hardcoded in its own adapter.

This feature makes **VCS connections, repositories and CI bindings first-class, tenant-scoped, configurable records**, with one provider port and one adapter per provider, so adding a provider is a config entry plus one adapter.

## 1. Concepts

| Concept | Meaning |
|---|---|
| Provider type | `github`, `gitlab`, `bitbucket`, `gitea`, `azure-devops` (catalogue in config; each declares base URL template, API style, auth schemes, webhook signature scheme, capabilities) |
| Connection | A tenant's authenticated link to one host (cloud or self-hosted). Holds *references* to credentials, never the credentials. |
| Repository | A repo registered under a connection, optionally bound to a service-catalog service and an environment/branch policy |
| CI binding | Links a repository to a CI system (GitHub Actions, GitLab CI, Jenkins, other) and the pipeline/workflow to run |
| GitOps binding | Links a repository path/branch to an Argo CD application (consumed by gitops-reconciliation) |

## 2. Connection lifecycle decision tree

```
REGISTER CONNECTION  (POST /api/v1/source-control/connections)
├── Is provider type in the configured catalogue?
│   ├── NO  -> 400 UNSUPPORTED_PROVIDER
│   └── YES -> Is base URL valid (https, no userinfo, no query) AND host in the tenant-allowed host list?
│       ├── NO  -> 400 / 403 HOST_NOT_ALLOWED   (SSRF guard: also rejects loopback/link-local/metadata unless explicitly allowed for dev)
│       └── YES -> Is the auth scheme supported by the provider (app, token, oauth)?
│           ├── NO  -> 400 UNSUPPORTED_AUTH_SCHEME
│           └── YES -> Does every credential reference resolve in secrets-management for THIS tenant?
│               ├── NO  -> 422 SECRET_REFERENCE_UNRESOLVED   (the platform never accepts raw tokens/keys in this API)
│               └── YES -> VERIFY: call provider "who am I" with the credential (deadline = configured verify timeout)
│                   ├── 401/403 from provider -> 422 CREDENTIAL_REJECTED, connection NOT stored
│                   ├── timeout / 5xx          -> 503 PROVIDER_UNAVAILABLE (retry-able), connection NOT stored
│                   └── OK -> store connection state=ACTIVE with granted scopes; emit audit event
```

States: `ACTIVE`, `DEGRADED` (verification failing, retried), `SUSPENDED` (operator or kill switch), `REVOKED` (terminal). Transitions are table-driven and enforced by a DB trigger as well as the state machine.

## 3. Repository registration

```
REGISTER REPOSITORY  (POST /api/v1/source-control/repositories)
├── Connection ACTIVE and owned by caller's tenant?  NO -> 404 (never 403: no existence leak)
├── Provider confirms repo exists and credential can read it?  NO -> 422 REPOSITORY_NOT_ACCESSIBLE
├── Does credential have the capability required by requested purposes (read, write-branch, open-PR, webhook)?
│   └── NO -> 422 INSUFFICIENT_SCOPE (lists missing capabilities)
├── Is (connection, owner/name) already registered for this tenant?  YES -> 409 (idempotent replay returns the original)
└── Store; if purposes include webhook -> create or adopt provider webhook with a per-repository secret (secret generated and stored via secrets-management, rotated on schedule)
```

## 4. Deploy writes to Git (the "push commits on their own" path)

```
DEPLOY NEEDS A GIT CHANGE (deployment-orchestrator / environment-management / gitops-reconciliation)
├── Resolve repository for (tenant, service, environment)  NOT FOUND -> fail the step with REPOSITORY_NOT_REGISTERED (no silent fallback to static config once any connection exists for the tenant)
├── Branch policy for the target?
│   ├── protected / production -> create branch + commit + open PR/MR (never push to the protected branch); wait for merge via webhook
│   └── direct-allowed (dev)   -> commit to the branch with an idempotency key
├── Idempotency key = (deployment id, step, content hash). Retry of the same key returns the existing commit/PR.
├── Provider commit/PR call, deadline from caller context
│   ├── 409 / stale base (branch moved) -> rebase attempt once, else fail STALE_BASE (no force push, ever)
│   ├── 401/403 -> mark connection DEGRADED, fail CREDENTIAL_REJECTED, alert owner
│   ├── 429 -> honour Retry-After, back off, bounded attempts then fail THROTTLED
│   └── OK -> record commit SHA / PR URL on the deployment; emit audit event
└── Webhook push/merge event arrives -> signature verified -> mapped to gitops-reconciliation refresh for the bound Argo CD app
```

## 5. CI bindings

```
BIND CI  (POST /api/v1/source-control/repositories/{id}/ci-bindings)
├── CI system in catalogue (github-actions, gitlab-ci, jenkins, generic-webhook)?  NO -> 400
├── Pipeline/workflow reference exists on the provider?  NO -> 422
├── TRIGGER (deployment needs a build):  idempotent by (repo, ref, commit SHA, pipeline)
│   ├── Provider accepts -> store run id, state=QUEUED
│   └── Provider rejects/unavailable -> fail with mapped error; never fire-and-forget
└── STATUS: provider webhook (or poll fallback at configured interval) updates run state QUEUED -> RUNNING -> SUCCEEDED | FAILED | CANCELLED; terminal states are immutable
```

## 6. Inbound webhooks

```
POST /api/v1/webhooks/source-control/{provider}/{connectionId}
├── Body size over limit?  -> 413
├── Signature valid per provider scheme (GitHub HMAC-SHA256 X-Hub-Signature-256; GitLab secret token X-Gitlab-Token; Bitbucket/Gitea per catalogue) using the per-repo secret, constant-time compare, current OR previous secret during rotation?  NO -> 401, counted, no detail leaked
├── Timestamp/delivery id present and unseen (replay window)?  NO -> 200 duplicate (idempotent) or 401 if outside window
├── Event type known?  NO -> store, 2xx, count (unknown events are never an error to the vendor)
└── Persist to inbox in the same transaction as ack; worker maps to gitops refresh / CI status / deploy gate
```

## 7. Auto-configuration

- **Provider catalogue** (`source_control_integration.providers.<type>`): base URL template, API version, auth schemes, webhook scheme, capability map, rate-limit hints. Adding a provider = catalogue entry + adapter implementing the port.
- **Detection**: given a repository URL, the platform matches host to a catalogue entry (cloud hosts built in via config; self-hosted hosts via tenant connection) and pre-fills type, base URL, owner and name.
- **Static config fallback**: the legacy `git_provider/github_*/gitlab_*` settings are imported once as a `platform` connection at start-up when no connection exists, so existing environments keep working; after that the registry is the source of truth.
- **Argo CD**: endpoint and token come from a connection-like record (`gitops binding`) referencing secrets-management, defaulting to the cluster-local Argo CD service rather than the `argocd.internal` placeholder.

## 8. Rules and limits (all configurable, all provisional)

verify timeout, commit/PR deadline, max connections per tenant, max repositories per connection, webhook max body, replay window, CI poll interval, retry attempts/backoff, secret rotation interval. See `config/default.yaml` -> `source_control_integration`.

## 9. Security rules

1. Raw credentials are never accepted, stored, logged or returned; only secrets-management references. Responses show scopes and verification time only.
2. Base URLs pass the SSRF guard (https only, tenant host allow-list, resolved-IP check, no redirects to other hosts).
3. Every provider call has a deadline, a response size cap, and bounded retries in the adapter only.
4. Force push and direct writes to protected branches do not exist as operations.
5. Tenant isolation by RLS; cross-tenant ids return 404.
6. Every state change emits an audit event through the transactional outbox into platform-audit-trail.
