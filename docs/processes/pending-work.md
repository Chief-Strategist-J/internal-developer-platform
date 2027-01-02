# Pending Work — Internal Developer Platform (Updated 2027-01-02)

## 0. Stopped here on 2027-01-02, continue next (branch `fix/deployment-followups`, PR #240)

Nothing from 2027-01-02 is committed or pushed (about 400 changed or new files).

### Do first
1. **Backend does not compile.** `src/features/service-templates/service-templates.module.go:19` imports `internal/contracts` without using it. The work there was stopped mid-edit, so more errors may follow. The TypeScript typecheck passes.
2. **Enter the GitHub token again** (portal header, "Connect GitHub"). The saved one cannot be read, so every build, rollback and strategy test fails at source fetch (reported by the test agent, not confirmed independently).
3. **Committed password in a public repository:** `deploy/k8s/base/security-secrets/dev/postgres-monitor-credentials.dev.yaml`, commit `c16abc42`. Treat it as exposed and change it.
4. Delete `dev.log` in the session scratchpad if it still exists: it holds sign-in tokens.

### CI on PR #240 (red until committed and pushed)
- Full test suite: fixed locally (`service_templates_constraints_test.go` accepts `23001` and `23503`; CI runs PostgreSQL 16).
- CodeQL: three alerts changed in `scripts/test/test.e2e-screens.mjs`; CodeQL not run since.
- GitGuardian: the password above. Proposed: remove the file, generate it in `scripts/run/dev.sh`, rewrite branch history, force-push. **Owner has not approved.** Alternative: change the password and resolve the alert in GitGuardian.
- New migrations and queries have only run on the local (newer) PostgreSQL.

### Stopped mid-work (partial edits on disk, unverified)
- **Service templates:** per-tenant policy settings (signing keys, runtimes, SLA days) with portal form and migration `20270102700000`, no default values. Screen shows an error instead of "Not configured" until finished.
- **Infrastructure as code (Terraform):** not finished; no end-to-end plan/apply verified. One burst of 15 s timeouts on `/api/v1/iac/*` under load.
- **Frontend cleanup:** many feature views edited (crashes, optimistic updates, empty and error states); tests not run afterwards.
- **Backend gaps:** rollback does not stop an active rollout; unreadable token is reported as a retryable 503; OpenAPI lacks the new 202 strategy path and it has no test; PostgreSQL 16 check not finished.

### Last verified
- Go tests on 25 changed package paths (real database): 37 results passed, none failed. Portal: typecheck and 292 tests passed. Both ran before the stopped edits.
- End-to-end run: **failed**. 31 screens, 130 tabs, 73 problems; API sweep 200 on 70 of 90 GET paths. No deploy, rollback or strategy succeeded through the portal. Steps after choosing the repository have never run.
- By hand through the API: deploy of an existing image and rollback worked on the local cluster.
- GKE smoke test with `kubectl` (not the platform's cloud features): deploy, rolling update and rollback passed; cluster deleted; billing off again on `llm-obs-web-app-9664`. Kubernetes Engine API still enabled. Existing VM `n8n-server-blute` in that project cannot run with billing off.
- Videos in `~/Videos` show failed deployments; not usable for marketing.

### Still failing or missing
- Errors seen in the last run: Identity (`/api/v1/auth/*` 400), service mesh (409), cloud connections (504), latency and hot-hosts overview (422), `gcp-connection` (404), tables `status_page_components` and `status_page_share_tokens` do not exist.
- Strategy deploy to `dev` needs namespace label `idp.platform/tenant` (unverified).
- GitOps: no Argo CD application chosen in the portal.
- No Overview for Autoscaling (no read API) and Developer portal (not built). Most other overview pages not seen with real data.
- Temporary access grants are not enforced (decide: tenant-wide or project-scoped).
- About 450 validation errors name no field.
- Health checks, dashboards, alert rules, saved views and shifts still expose internal IDs.
- Google Fonts downloads fail and a fallback font is used (storing the fonts in the repo would fix it).
- Machine: disk 97% full (Docker build cache about 7 GB can be pruned).

### Not started
- Package-structure contract review (two agents), data and integration contract checks, contract rule verification (most API rules unverified).
- Marketing video.

### Owner decisions still open
- Share links: own rate limit, maximum expiry, cap on link count.
- Blue-green or progressive-mesh plan with no steps: what happens.
- May automated rollback be tested (it opens a revert pull request on the real repository).
- Public IDs for the remaining resources.
- In-cluster Loki/Tempo/Prometheus addresses are refused until their range is in `CENTRALIZED_OBSERVABILITY_ALLOWED_PRIVATE_CIDRS`.

### Running it again
`DEV_RELOAD=yes scripts/run/dev.sh portal` (applies pending migrations), then `scripts/run/dev.sh e2e` with `E2E_USERNAME` and `E2E_PASSWORD` set.

## Earlier notes (2027-01-01), partly done since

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
