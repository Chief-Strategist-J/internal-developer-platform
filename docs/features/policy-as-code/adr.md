# Architecture Decision Records (ADRs): Policy as Code & Governance Engine

## ADR-001: Defense-in-Depth Layered Enforcement Architecture
- **Status**: Accepted
- **Context**: Government security frameworks (NIST SP 800-53, CIS Benchmarks) mandate that no single point of failure in an admission controller can permit unauthorized or non-compliant workloads to execute. External admission webhooks can fail open or introduce severe latency under load.
- **Decision**: Implement a 5-layer enforcement topology:
  1. `Layer 0 (Cloud)`: GCP Organization Policy custom constraints on Cluster and NodePool creation/updates.
  2. `Layer 1 (Shift-Left CI)`: In-pipeline policy evaluation running against rendered manifests pinned to the identical policy Git SHA.
  3. `Layer 2 (GitOps Boundary)`: Argo CD `AppProject` source repository, destination namespace, and cluster-scoped kind restrictions.
  4. `Layer 3 (In-Process Admission Gate)`: Kubernetes Pod Security Standards (PSS `restricted` profile) and in-process Common Expression Language (`CEL`) validating admission policies.
  5. `Layer 4 (Cluster Webhook Engine)`: Policy Controller (or Kyverno) running in High Availability with `failurePolicy: Fail` as an outer barrier.
  6. `Layer 5 (Continuous Detection)`: Background audit scans and Continuous Validation (CV) paired with each prevention rule.
- **Consequences**: Critical rules cannot be bypassed even if external webhook pods are unreachable or crashing.

---

## ADR-002: In-Process Admission for CRITICAL Policies (Fail-Open Prohibition)
- **Status**: Accepted
- **Context**: Standard Kubernetes admission webhooks default to `failurePolicy: Ignore` (fail-open) to avoid breaking deployments during control-plane outages. Relying on fail-open paths for security controls enables complete compliance bypass.
- **Decision**: Non-negotiable invariant `P0-01`: All `CRITICAL` severity policies (including root execution bans, host namespace isolation, privilege escalation, and binary attestation) MUST be enforced exclusively through in-process mechanisms (`PSA`, in-process `CEL`, `Binary Authorization`, or `Org Policy`). Webhook engines are used only for complex referential constraints, and must be configured with `failurePolicy: Fail`.
- **Consequences**: Ensures cluster security posture cannot be compromised by webhook unavailability, network partitions, or webhook certificate expiry.

---

## ADR-003: Anti-Lockout Infrastructure & Recovery Exclusion Scope
- **Status**: Accepted
- **Context**: When admission controllers enforce `failurePolicy: Fail`, a failure in webhook pods can prevent the scheduler or operator from deploying the very pods needed to fix the problem, creating a circular fatal lockout.
- **Decision**: Invariant `P0-02`: The policy engine MUST exclude critical system and recovery namespaces from webhook interception:
  - `kube-system`
  - `gatekeeper-system` / `kyverno`
  - Service mesh control plane (`istio-system`)
  - GitOps agent (`argocd`)
  Furthermore, webhooks MUST NEVER intercept `Node` or `ValidatingWebhookConfiguration` objects. A two-person audited break-glass procedure (`RB-02`) is established for emergency webhook removal.
- **Consequences**: Recovery paths remain functional during catastrophic policy engine failures; platform operators can restore cluster stability without out-of-band master node access.

---

## ADR-004: Git-Managed Exemption Registry & Label Tamper-Proofing
- **Status**: Accepted
- **Context**: In multi-tenant environments, tenants can attempt to bypass admission policies by attaching arbitrary labels (e.g., `policy.security/exempt=true`) directly to their pod manifests.
- **Decision**: Invariant `P0-03`: Exemptions can NEVER be granted via resource labels. All policy exemptions must be requested via signed Pull Requests in the policy repository, verified against the `exceptable` flag, reviewed by security leads, and rendered into declarative CEL binding parameters or Policy Controller constraints. A dedicated mutating/validating label-protection webhook running with `failurePolicy: Fail` rejects any tenant attempt to self-assign exemption labels.
- **Consequences**: Prevents privilege escalation and policy evasion by untrusted workloads. All exemptions are centrally audited with explicit expiration timestamps.

---

## ADR-005: Staged Policy Rollout Lifecycle & Zero-Downtime Rule Evolution
- **Status**: Accepted
- **Context**: Immediate deployment of new security policies in blocking mode (`DENY`) risks disrupting live production workloads due to unforeseen configuration edge cases and false positives.
- **Decision**: Invariant `P0-05`: Every policy rule must progress through a deterministic, phased lifecycle:
  `DRAFT` → `CI_ONLY` → `AUDIT` → `WARN` → `DENY`
  - `DRAFT`: Local expression testing.
  - `CI_ONLY`: Fails PRs with advisory comments without blocking cluster deployment.
  - `AUDIT`: Violations recorded in metrics and audit logs; zero workload blocking.
  - `WARN`: Admission warning headers returned to developers.
  - `DENY`: Enforced blocking at admission gates.
  Promotion across rings (dev → staging → prod) requires running violations in the ring to be zero and deny precision ($SLI-7$) to meet the error budget.
- **Consequences**: Eliminates unexpected production outages caused by policy tightening; gives application teams explicit soak windows to remediate non-compliant workloads.

---

## ADR-006: Relational Policy & Exemption Persistence with 05-DB Compliance
- **Status**: Accepted
- **Context**: Storing policies solely as flat YAML files lacks centralized queryability, historical auditability, and relational integrity with workload metadata. Unstructured tables lead to data anomalies and cross-tenant leaks.
- **Decision**: Implement PostgreSQL persistence adhering strictly to `05-db-writing-rules.md`:
  1. Five mandatory identifier roles per entity: `id` (UUIDv7 PK), `public_id` (prefixed string `pol_...`, `pex_...`), `tenant_id` (partition/isolation key), `source` + `external_id` (natural key), and `correlation_id` (causation trace).
  2. Lifecycle states enforced via reference lookup tables (`policy_lifecycle_states`, `policy_exception_status`) and a relational transition matrix (`policy_state_transitions`).
  3. Strict composite foreign keys (`FOREIGN KEY (tenant_id, policy_id) REFERENCES policies (tenant_id, id) ON DELETE RESTRICT`).
  4. Optimistic locking via `version BIGINT NOT NULL DEFAULT 1` and trigger-maintained `updated_at`.
- **Consequences**: Guarantees zero cross-tenant policy leakage, prevents concurrent update conflicts, and establishes an immutable, auditable policy ledger.

---

## ADR-007: Mandatory Detection-Prevention Pairing & Continuous Validation
- **Status**: Accepted
- **Context**: Admission controls only inspect resources at the moment of creation or update (`CREATE` / `UPDATE`). They do not detect configuration drift, post-admission tampering, or rule tightening applied to existing running pods.
- **Decision**: Invariant `P0-04`: Every enforcing prevention rule MUST have an automated background detection counterpart:
  - Pod Security Admission is paired with continuous Policy Controller audit scans.
  - Binary Authorization image admission is paired with Google Cloud Continuous Validation (`CV`).
  - Cloud Organization Policies are paired with Security Command Center posture scans.
  CI blocks any rule commit that lacks a registered detection pair mapping.
- **Consequences**: Eliminates blind spots for long-running workloads deployed prior to policy updates; ensures compliance auditors receive continuous, provable posture evidence.

---

## ADR-008: Policy-as-Code Ingress API & In-Process CEL Admission Evaluation Engine
- **Status**: Accepted
- **Context**: While `policy-as-code` had unit-tested domain state machines and PostgreSQL persistence adapters, the platform lacked an HTTP REST ingress router and handler wired in `main.go`. Callers had no way to dynamically register policies, execute lifecycle promotions, request exceptions, or evaluate admission requests over the network.
- **Decision**:
  1. Implement `PolicyAsCodeService` orchestrating CRUD, state transitions via `PolicyStateMachine`, exception registration, and evaluation via `AdmissionEvaluationWorkflow`.
  2. Implement `PolicyAsCodeHandler` and `PolicyAsCodeRouter` in `src/api/rest/v1/handlers/policy-as-code.handler.go` and `src/api/rest/v1/routers/policy-as-code.router.go`.
  3. Expose endpoints:
     - `POST /api/v1/policies`: Create policy rules.
     - `GET /api/v1/policies`: List tenant policies.
     - `GET /api/v1/policies/{id}`: Retrieve policy details.
     - `POST /api/v1/policies/{id}/lifecycle`: Promote policy states (`DRAFT` → `CI_ONLY` → `AUDIT` → `WARN` → `DENY`).
     - `POST /api/v1/policies/{id}/exceptions`: Request policy exceptions with expiration.
     - `POST /api/v1/policies/admission/evaluate`: In-process CEL admission review returning HTTP 403 when active `DENY` policies are violated.
  4. Wire `PostgresPolicyRepositoryAdapter` into `src/main.go` when PostgreSQL database pool is active.
- **Consequences**: Enables dynamic declarative policy governance over HTTP with zero inline comments, full ApiResponse envelope compliance, and automated enforcement at the admission gate.

---

## ADR-009: Policy Violations Relational Persistence, Continuous Audit Scanner, and FSM Promotion Guard
- **Status**: Accepted
- **Context**: Admission controllers only evaluate resources at deployment time (`CREATE`/`UPDATE`). Running workloads can drift into non-compliance as security baselines evolve. Furthermore, promoting a policy from `WARN` to `DENY` without knowing if active violations exist in the fleet can trigger widespread, unexpected production outages. Additionally, database guidelines (`01-schema-migrations-and-code-guidelines.md` Rule §7) strictly forbid having both a lifecycle status and a `deleted_at` timestamp (competing sources of truth).
- **Decision**:
  1. **Relational Schema**: Implement `policy_violations` table with the mandatory 5 identifier roles (`id`, `public_id`, `tenant_id`, `source` + `external_id`, `correlation_id`), optimistic locking (`version`), composite foreign keys (`FOREIGN KEY (tenant_id, policy_id) REFERENCES policies (tenant_id, id) ON DELETE CASCADE`), explicit `{table}_{columns}_{kind}` constraints, and a reference lookup table `policy_violation_status` (`ACTIVE`, `RESOLVED`, `EXEMPTED`). Dual source of truth is eliminated by completely purging `deleted_at`.
  2. **FSM Promotion Guard**: Update `PolicyAsCodeService.UpdatePolicyLifecycle` to query running violations when transitioning from `WARN` to `DENY`. If active violations exist for the policy, the state transition is rejected with a domain error, preventing breaking production changes.
  3. **L4 Continuous Audit Scanner**: Implement `ExecuteAuditScan` in `audit-scan.workflow.go` evaluating live manifest snapshots against active platform policies while respecting active, non-expired exception grants. Violations are automatically persisted to PostgreSQL.
  4. **Ingress Endpoints**: Expose `/api/v1/policies/audit-scan`, `/api/v1/policies/violations`, and `/api/v1/policies/violations/{id}/resolve` in `policy-as-code.router.go`.
  5. **Ad-Hoc / Unregistered Policy Evaluation Guard (Option A)**: To strictly prevent relational foreign key violations (`policy_violations_policy_fk`), `PolicyAsCodeService.EvaluateAdmission` and `ExecuteAuditScan` verify policy existence via `GetPolicyByID` prior to invoking `SaveViolation`. When ad-hoc or unregistered policies are evaluated for admission decisions, in-memory validation executes and returns the correct admission verdict (e.g. HTTP 403 / 400), but relational violation persistence is bypassed, eliminating `23503` constraint errors while maintaining zero cross-tenant contamination.
- **Consequences**: Guarantees zero blind spots for long-running non-compliant workloads, enforces safe staged policy rollout without production outages, prevents relational foreign key errors during ad-hoc rule evaluations, and maintains 100% compliance with platform database architecture standards.

---

## ADR-005: Context Entity Parity & Strict Function / Typing Hardening (`2026-12-07`)
- **Status:** Accepted (`2026-12-07`, Issues `#130`, `#134`, Commits `da816c0`, `e4a34bf`)
- **Context:** `policy-as-code` required full `context.yml` entity definitions matching PostgreSQL tables (`policies`, `policy_exceptions`, `policy_violations`, `DC-10`/`11`/`12`/`18`) and `<=30L`/`<=5p`/typed payload refactoring across admission workflows and Postgres adapters.
- **Decision:**
  1. Refactor `policy-as-code.{rest.handler,router,service}`, `policy.{contracts,machine,rules}`, `audit-scan.workflow.go`, `policy-evaluation.workflow.go`, and `policy.postgres.repository.adapter.go` to strict `<=30L`/`<=5p` helpers (`e4a34bf`).
  2. Synchronize `src/features/policy-as-code/context.yml` entity definitions (`da816c0`).
- **Consequences:** Admission evaluations, continuous audit scans, and exception reconciliations conform cleanly to contract gates and cross-feature bridges (`orchestrator__policy`, `workload__policy`).

---

## Appendix A: Runtime Call Stacks

### A.1 Policy Lifecycle, Admission Evaluation, & Audit Scan Stack (`/api/v1/policies/...`)

```text
main() [src/main.go]
 └─► ContractChain(cfg.API, mux) [src/infra/middleware/http_chain.middleware.go]
      └─► PolicyAsCodeRouter.RegisterRoutes(mux) [policy-as-code.router.go]
           ├─► RBACMiddleware.RequirePermission(authz.ResourceInfrastructure, action, ...)
           └─► wrapIdem -> IdempotencyMiddleware -> PolicyAsCodeHandler (CreatePolicy / TransitionLifecycle / RequestException / EvaluateAdmission / ListViolations)
                └─► PolicyAsCodeService [policy-as-code.service.go]
                     ├─► populateAdmissionContext -> policy-evaluation.workflow.go -> policy.rules.go / policy.machine.go
                     ├─► audit-scan.workflow.go (Continuous Audit Scanner)
                     └─► PostgresPolicyRepositoryAdapter [policy.postgres.repository.adapter.go]

[Bridges] WorkloadProvisioningService / DeploymentOrchestratorService
           └─► src/app/bridges/{workload,orchestrator}__policy.bridge.go -> policyBridgeAdapter [policy-as-code.module.go]
```

