# Pending Work — Internal Developer Platform (Updated 2026-12-22)

## 0. Stopped here on 2027-01-01, continue next (branch `fix/deployment-followups`)

**Stacks Watch plan** (`docs/stacks-watch-observability-plan.html`)
- Owner decisions: on-call from PagerDuty and a native rota, chosen per tenant; regional probes built now; status pages for signed-in users and private links only; incidents get a `monitoring` state and a commander; slow = SLO latency limit, else the check's own.
- Backend done: saved views (01), service status (02), active incidents (04). Apply their migrations by restarting the app.
- Backend cut off mid-work: uptime (07) and hot hosts (05) have code and OpenAPI entries, but the routes are not registered and they are untested.
- Not started: error budget (03), latency (06), on-call (08), regional probes (09), status pages (10).
- Screens: cut off mid-edit and not seen in a browser. They typecheck.
- End-to-end test: `scripts/run/dev.sh e2e` records a video to `~/Videos`. Needs a browser on debug port 9333 that you signed in on. Plan rules beyond incidents and presence checks are not automated and count as failures.
- Open questions: limits for saved views and `pinnedCards` keys; must a commander be a real tenant user; who may edit tenant views.

**API contracts**
- About 457 error messages name no field (mostly business rules). Invalid JSON does not say which field.
- Lists without a cap: mesh dependencies and callers, reconciliation diff, repository dockerfiles and services. Needs a limit value.
- Log summary API lacks `meta.next`, field examples and a database test.
- Rule-by-rule verification of the contracts has not been done.

**Other**
- CI run history is never sent by the backend.
- Platform admin approval probably does not make the person an admin (roles come from the sign-in token); temporary access is not enforced.
- The Cluster capacity "Move" action has no undo. Offboarding blocks only on services.
- Server health checks are not created automatically; log sources need no URL but Loki, Tempo and Prometheus addresses are still typed.
- Private server: database `leave` is missing, so `blute-hrms-leave-1` fails; `blute-hrms-appraisal-1` has a 40 GB log file.
- `.env` `KUBERNETES_API_URL` points at an old cluster port. `session-cookie.test.ts` fails.

> **Snapshot notice (2026-12-30):** This file reflects a 2026-12-22 snapshot on `fix/contract-remediation-verification`. Several statements below are now **outdated** compared to the codebase:
> - Migrations on disk total **277** `.up.sql` files (`218` feature + `59` shared), not `151`.
> - `service-templates` **is** composed in `src/app/compose.go`.
> - `platform-audit-trail` **does** have a NATS JetStream consumer wired (`*.audit.*.*` in `src/app/compose_messaging.go`).
> - `src/features/` now has **28** modules (including `mesh`, `routing`, and `server-deployment`), and the portal includes `cluster-overview`, `quick-deploy`, `server-deployment`, `mesh`, and `routing`.
>
> Test counts and Kind pod states below were **not** re-run on 2026-12-30. See [`../README.md`](../README.md) and [`../../README.md`](../../README.md) for current platform status.

Branch `fix/contract-remediation-verification`. Resolved backend items, migrations, build blockers, contract violations, and already-mounted routes have been removed; only remaining pending work is listed below.

## 1. Verification & Test Coverage Gaps (Must Run Before Commit / PR)

- **Tests for the `221` newly mounted endpoints (`0` coverage today):**
  - Add real-PostgreSQL HTTP/service integration tests covering the new endpoint families in `image-security` (`8`), `deployment-orchestrator` (`37`), `service-catalog` (`8`), `environment-management` (`6`), `centralized-observability` (`5`), `incident-management` (`1`), `policy-as-code` (`1`), `infrastructure-as-code` (`65`), `cost-allocation` (`11`), `self-service-provisioning` (`43`), and `kubernetes-workload-provisioning` (`36`).
  - Add/extend `scripts/test/features/*.curl.sh` and run `scripts/test/test.curl-api.sh` against the booted server (`docs/processes/curl-coverage.md` marks all `221` as `backend implemented; curl pending`).
- **Full Go suite re-run with `-race`:** Re-run `go test -race -timeout 300s ./src/...` against live PostgreSQL after adding the new tests (last full run before the `X-05` fix had `1964 passed, 1 failed, 4 skipped in 312 packages`; after the fix, `src/app/...` passed `33` and `role-based-access-control/...` passed `48`).
- **Portal check:** Run `(cd typescript-modules && npm run typecheck && npm test)`.

## 2. CLI (`src/cmd/idp/`) & Frontend UI (`typescript-modules/`) Parity

- `src/cmd/idp/` still lacks commands for Docker Compose/apps, Registries/Images, Cloud Costs (`/cloud-costs/*`), Terraform program workspaces/plans/runs, Policy check, and AWS/GCP cloud discovery.
- `typescript-modules/` still lacks UI views for `/registries`, `/compose`, `/cloud-costs`, `/terraform`, `/cloud/aws`, `/cloud/gcp`, and `/policy-check`.

## 3. Live External Integrations, Cluster Runtime & Feature Gaps

- **Kind `dev` namespace pods:** `platform-api` and `orchestration-worker` in `dev` are currently in `CrashLoopBackOff` and have not been rebuilt/redeployed with the updated binary and `151` migrations (Argo CD auto-sync tracks remote `HEAD`).
- **Unconfigured / fail-closed settings in `config/default.yaml`:**
  - `iac.runner.url` (live `terraform`/`tofu` runner execution)
  - `centralized_observability.{loki_url,tempo_url,prometheus_url}` and `0`-valued lookback/trace bounds
  - AWS billing/Cost Explorer & STS endpoints, Docker daemon allowlists (`allowed_unix_sockets: []`, `allowed_tcp_hosts: []`), PagerDuty/Jira tokens
- **Unwired / partial codebase items:**
  - `service-templates` is not composed in `src/app/compose*.go`.
  - `AuditTrailModule.Recorder()` has no NATS JetStream broker consumer wired in `src/app/compose.go`.
  - Remaining unresolved items `#9` and `#11`–`#17` in `docs/processes/production-fakes-audit.md` (nil-client test branches in `k8s.adapter.go`, missing live GCP DR probes, owner decisions).

## 4. Governance, Measurement & Git PR Gates

- Install local git hooks (`bash scripts/git-hooks/install.sh`), keep signed commits, and clear CodeQL (`high_or_higher` / `errors`), Code Quality, and PR review gates before merging `fix/contract-remediation-verification` via PR.
- Collect live Prometheus measurement records (`N-01..N-22`), stored DR/game-day drill artifacts (`docs/features/image-security/gap-register.md`), owner-sourced config values for remaining `0`/empty fields, and revoke any personal access tokens pasted in older agent sessions.
