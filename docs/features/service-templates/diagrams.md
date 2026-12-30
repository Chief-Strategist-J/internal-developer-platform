# Service Templates: Architectural & Runtime Diagrams

Target architecture diagrams for `service-templates` grounded in [overview.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/service-templates/overview.md) and [adr.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/service-templates/adr.md).

> [!NOTE]
> Implemented in Go at `src/features/service-templates/service-templates.module.go` and wired into `src/app/compose.go` (migration `20261209140000`, REST v1 router/handler, CEL admission policy adapter, HTTP SCM/CI/Workload adapters, 3-way merge engine, and outbox relay lifecycle via `messaging.NewOutboxRelay`). These diagrams reflect the approved ADRs (`ADR-001`..`ADR-004`) and Golden Path contract.

---

## 1. Template Publishing, Sandboxed Instantiation & Workload API Handoff

```mermaid
sequenceDiagram
    autonumber
    participant Author as "Platform Author"
    participant Pipeline as "Template Publish Pipeline"
    participant Registry as "Template Registry"
    participant Owner as "Service Owner"
    participant Sandbox as "Sandboxed Scaffolder Pod (Zero Cloud Creds)"
    participant SCM as "Allowlisted Git Host (D-SCM)"
    participant WorkloadAPI as "IDP Workload API (POST /api/v1/workloads)"
    participant Argo as "Argo CD"

    Author->>Pipeline: "Push signed version tag (vMAJOR.MINOR.PATCH)"
    Pipeline->>Pipeline: "Verify signature, secret scan, symlink check, render fixtures + policy SHA"
    Pipeline->>Registry: "Register template version as ACTIVE (prior version -> DEPRECATED)"

    Owner->>Sandbox: "Instantiate template T@version with typed parameters"
    Sandbox->>Sandbox: "Validate RBAC, DNS label uniqueness & strict undefined vars"
    Sandbox->>Sandbox: "Render Golden Path artifacts in emptyDir RAM (non-root, seccomp, PDB, NetworkPolicy)"
    Sandbox->>Pipeline: "Run policy suite at cluster policy SHA + sandbox CI build/test"
    Sandbox->>SCM: "Create repo + signed bot initial commit + .platform/lineage.json"
    Sandbox->>WorkloadAPI: "POST /api/v1/workloads (Idempotency-Key: UUIDv5 tenant/service)"
    WorkloadAPI->>Argo: "Admission pass -> commit sanitized manifests -> Argo CD sync"
    Argo-->>Owner: "First canary reaches Healthy (FIRST_DEPLOY_READY)"
```

---

## 2. Trust Boundary & Three-Way Upgrade Merge Flow

```mermaid
flowchart TD
    Publish["New Template Release (T@v2)"] --> QueryLineage["Query Lineage Ledger (.platform/lineage.json + workloads table)"]
    QueryLineage --> ReRender["Re-render T@v1 and T@v2 in Sandboxed Runner with Stored Answers"]
    ReRender --> Merge["Compute Three-Way Merge into Service Repo"]
    Merge --> ConflictCheck{"Merge conflicts or .rej files?"}
    ConflictCheck -- "Yes (Never force-push)" --> NeedsManual["Open PR marked NEEDS_MANUAL_RESOLUTION for Owner"]
    ConflictCheck -- "No" --> VerifyPR["Run CI + Cluster Policy Suite on PR"]
    VerifyPR -- "Fail" --> FlagDiverge["Block PR & Flag Service Divergence or Template Defect"]
    VerifyPR -- "Pass" --> ReviewSLA{"Upgrade Class?"}
    ReviewSLA -- "Routine" --> RoutineSLA["Owner Review & Merge within cfg.upgrade.routine_sla"]
    ReviewSLA -- "Security / CVE" --> SecuritySLA["Escalate to Owner Lead + Security within cfg.upgrade.security_sla"]
```
