# Architecture Decision Records (ADRs) — `cost-allocation`

---

## ADR-001: Durable `tenant_billing_accounts` Registry & Fail-Closed Cross-Feature `EnvCostBridge` Lookup

- **Status:** Accepted (`2026-12-07`, Issues `#136`, `#138`, Commit `20df3cb`)
- **Context:**
  Previously, billing account resolution for `environment-management` project onboarding/adoption had no durable PostgreSQL backing table inside `cost-allocation`, creating risk of orphaned or unverified GCP billing links when projects were created or adopted across tenants. In parallel, hexagonal feature boundaries (`G-02` / `GO-INT-001`) strictly prohibit `environment-management` from importing internal packages of `cost-allocation`.
- **Alternatives Considered:**
  1. Store tenant billing account IDs statically in `environment-management` config/tables — **Rejected:** duplicates financial ownership across two bounded contexts.
  2. Read direct SQL from `environment-management` into `cost_allocation` schema — **Rejected:** violates feature schema isolation (`DC-01`) and hexagonal rules (`G-02`).
  3. Persist `cost_allocation.tenant_billing_accounts` in Postgres and expose `CostBridgeProvider.ResolveTenantBillingAccount` through `src/app/bridges/env__cost.bridge.go` (`EnvCostBridge`) — **Selected.**
- **Decision:**
  1. Add forward-only migration `20261207152500_create_tenant_billing_accounts.up.sql` creating `cost_allocation.tenant_billing_accounts` with composite `PRIMARY KEY (tenant_id, id)`, `UNIQUE (tenant_id)`, currency/format `CHECK` constraints, `ENABLE`/`FORCE ROW LEVEL SECURITY` (`ca_billing_tenant_isolation`), and explicit `GRANT` to `svc_cost_allocation` (registered in `database/schema.lock`).
  2. Implement durable lookup & upsert queries in `cost-allocation.postgres.repository.adapter.go` and `cost-allocation.sql.queries.go`, surfacing `ResolveTenantBillingAccount` through `CostBridgeProvider` (`src/features/cost-allocation/index.go`).
  3. Wire `EnvCostBridge` (`src/app/bridges/env__cost.bridge.go`) using strictly `defaultEnvCostHopTimeout = 2s` (`I-04`), kill-switch gating (`SetDisabled`, `I-15`), OTel client spans (`bridge.env_cost.resolve_tenant_billing`), and fail-closed errors when `CostBridgeProvider` is `nil` or disabled.
- **Consequences:** Financial billing ownership remains isolated inside `cost-allocation`, while `environment-management` enforces verified tenant billing account matching on GCP project adoption and creation.

---

## Appendix A: Runtime Call Stacks

### A.1 HTTP Cost Allocation Run & Publish Call Stack (`POST /api/v1/cost-allocation/runs`)

```text
main() [src/main.go]
 └─► ContractChain(cfg.API, mux) [src/infra/middleware/http_chain.middleware.go]
      ├─► recoverMiddleware -> corsMiddleware -> rejectChainViolations (406 / 415 / rate / header bytes) -> MaxBytesReader
      └─► CostAllocationRouter.RegisterRoutes(mux) [cost-allocation.router.go]
           ├─► RBACMiddleware.RequirePermission(authz.ResourceCostAllocation, authz.ActionWrite, ...)
           └─► CostAllocationRouter.wrapUnsafe -> IdempotencyMiddleware.WrapRequired
                └─► CostAllocationHandler.HandleCreateRun / HandleRunSubresource [cost-allocation.rest.handler.go]
                     └─► CostAllocationService.RunAllocation / ReplayRun / PublishStatement [cost-allocation.service.go]
                          ├─► CatalogLabelBridge (CostCatalogBridge -> servicecatalog.CatalogBridgeProvider [2s hop + OTel])
                          ├─► Domain Rules & Machines (cost-allocation.allocation.rules.go, cost-allocation.statement.machine.go)
                          └─► PostgresCostAllocationAdapter -> cost-allocation.sql.queries.go (RLS cost_allocation schema)
```

### A.2 Cross-Feature Tenant Billing Account Lookup Stack (`EnvCostBridge`)

```text
EnvironmentRegistryService.resolveExpectedBilling / UpsertEnv [environment-management.registry.service.go]
 └─► EnvCostBridge.ResolveTenantBillingAccount(ctx, tenantID) [src/app/bridges/env__cost.bridge.go]
      └─► runBridgeCall (check disabled atomic bool + provider != nil + min(callerDeadline, 2s) + OTel span)
           └─► CostAllocationModule.BridgeProvider().ResolveTenantBillingAccount [src/features/cost-allocation/index.go]
                └─► CostAllocationService.ResolveTenantBillingAccount(ctx, tenantID)
                     └─► PostgresCostAllocationAdapter (cost-allocation.postgres.repository.adapter.go)
                          └─► SQL: cost_allocation.tenant_billing_accounts (WHERE tenant_id=$1 AND status='ACTIVE', RLS ca_billing_tenant_isolation)
```

- **Related Documentation:**
  - Diagrams & Bridge Topology → [`diagrams.md`](./diagrams.md)
  - Failure Cases & Operator Runbooks → [`failure-cases.md`](./failure-cases.md)
