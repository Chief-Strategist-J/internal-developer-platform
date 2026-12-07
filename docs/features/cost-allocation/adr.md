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
