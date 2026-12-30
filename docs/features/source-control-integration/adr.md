# ADR — Source Control & CI Integration

Status: ACTIVE (implemented; see [`README.md`](README.md)). Any remaining owner decisions are marked **[OWNER]**.

## D1. New feature, not an extension of environment-management or gitops-reconciliation
Git connections are used by deployment, environments, gitops, rollback and CI. A shared, tenant-scoped registry avoids three features each holding their own static Git config. environment-management's GitHub/GitLab adapters are migrated onto the provider port (no duplicate HTTP code).

## D2. One provider port, one adapter per provider, catalogue in config
Providers: github, gitlab (implemented first), bitbucket, gitea, azure-devops. Everything provider-specific (URLs, auth schemes, webhook scheme, capabilities) is catalogue data; behaviour differences live only in the adapter. Rejected: a generic "REST proxy" adapter — it cannot express commit/PR semantics safely.

## D3. Credentials are references into secrets-management
No new secret store. A connection holds secret paths; the adapter resolves them per call. Rotation is secrets-management's job. Rejected: storing tokens in the connection row (second place to leak and rotate).

## D4. Protected branches are PR/MR only; no force push exists
Production writes open a PR/MR and wait for merge via webhook. Stale base gets one rebase attempt, then fails. Rejected: "force push to unstick deploys".

## D5. Idempotency on every external write
Key = (deployment id, step, content hash). Unknown outcomes (timeout after send) are resolved by looking up the branch/PR/pipeline run by key before any retry (integration contract I-43/I-91).

## D6. Retries only in the adapter; services never retry
Per harmonization H-40. Credential errors are never retried; they mark the connection DEGRADED and page the owner.

## D7. Webhook authentication per provider scheme with per-repository secrets and rotation overlap
GitHub HMAC-SHA256, GitLab secret token, others per catalogue. Replay protection by delivery id plus window.

## D8. Legacy static config imported once
Keeps current environments working. After import the registry wins; a conflicting static value is logged, not applied.

## D9. Values
All limits and timeouts are `provisional` in config. **[OWNER]** to confirm: verify timeout, commit/PR deadline, per-tenant limits, replay window, CI poll interval, secret rotation interval, and which of bitbucket/gitea/azure-devops are in scope for the first release.

## Consequences
New tables (connections, repositories, ci_bindings, ci_runs, webhook_inbox, outbox), new RBAC resource `source-control`, new integrations.yml entries per provider, new routes in endpoints.yaml, and migration of environment-management's Git host calls.
