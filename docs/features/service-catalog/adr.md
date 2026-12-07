# Architecture Decision Records (ADRs) — `service-catalog`

---

## ADR-001: Hexagonal Service Registry & Cross-Feature `CatalogBridgeProvider`

- **Status:** Accepted
- **Context:** Multiple platform bounded contexts (`cost-allocation`, `deployment-orchestrator`) need authoritative service metadata (`owner`, `status`, lifecycle state) without importing internal repositories or querying `service_catalog` PostgreSQL tables directly (`G-02`, `DC-01`).
- **Decision:**
  1. Isolate PostgreSQL persistence behind `ServiceCatalogRepositoryPort` (`PostgresServiceCatalogAdapter` / `MemoryServiceCatalogAdapter`) in `src/features/service-catalog/internal/`.
  2. Enforce lifecycle state transitions (`ServiceStateMachine` in `service-catalog.machine.go`) inside `ServiceCatalogService` (`service-catalog.service.go`).
  3. Expose only `ServiceCatalogModule`, `BuildModule`, `CatalogServiceSummary`, and `CatalogBridgeProvider.GetServiceOwner` via root [`index.go`](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/src/features/service-catalog/index.go).
- **Consequences:** Downstream features resolve service ownership exclusively over `CostCatalogBridge` (`2s` hop budget, fail-closed kill switch) with zero schema coupling.

---

## ADR-002: Principal Matching, Idempotency Enforcement, `context.yml` Parity, & Size Compliance

- **Status:** Accepted (`2026-12-07`, Issues `#128`, `#130`, `#134`, Commits `da816c0`, `b28f9b1`)
- **Context:** Handler methods needed explicit authenticated tenant matching (`VerifyPrincipalMatch`) prior to service dispatch, required idempotency wrapping on mutations, `context.yml` schema entity parity (`DC-10`/`DC-11`/`DC-12`/`DC-18`), and strict function size/parameter compliance (`<=30L`, `<=5p`).
- **Decision:**
  1. Enforce `middleware.DecodeStrictJSON` and `middleware.VerifyPrincipalMatch(r, input.TenantID)` in `ServiceCatalogHandler.RegisterService` (`service-catalog.rest.handler.go`) before invoking `ServiceCatalogService.RegisterService`.
  2. Wrap `POST` routes on `constants.EndpointServices` with `RBACMiddleware.RequirePermission(authz.ResourceServiceCatalog, authz.ActionWrite, ...)` and `IdempotencyMiddleware.WrapRequired` (`PostgresIdempotencyStore` fail-closed).
  3. Synchronize `src/features/service-catalog/context.yml` entities and enforce `<=30L`/`<=5p` constraints in CI (`check-all-contracts.sh`).
- **Consequences:** Cross-tenant spoofing and duplicate service registration retries are blocked pre-service with uniform RFC 7807 / structured domain error envelopes.

---

## Appendix A: Runtime Call Stacks

### A.1 HTTP Service Registration Call Stack (`POST /api/v1/services`)

```text
main() [src/main.go]
 └─► ContractChain(cfg.API, mux) [src/infra/middleware/http_chain.middleware.go]
      ├─► recoverMiddleware -> corsMiddleware -> rejectChainViolations (406 / 415 / rate / header bytes) -> MaxBytesReader
      └─► ServiceCatalogRouter.RegisterRoutes(mux) [service-catalog.router.go]
           ├─► RBACMiddleware.RequirePermission(authz.ResourceServiceCatalog, authz.ActionWrite, ...)
           └─► IdempotencyMiddleware.WrapRequired(constants.EndpointServices, ...) [PostgresIdempotencyStore / Redis]
                └─► ServiceCatalogHandler.RegisterService [service-catalog.rest.handler.go]
                     ├─► observability.WithSpan("service_catalog.handler.register")
                     ├─► middleware.DecodeStrictJSON(r, &input) -> middleware.VerifyPrincipalMatch(r, input.TenantID)
                     └─► ServiceCatalogService.RegisterService(ctx, input) [service-catalog.service.go]
                          ├─► ServiceStateMachine [service-catalog.machine.go]
                          └─► PostgresServiceCatalogAdapter [service-catalog.postgres.repository.adapter.go]
```

### A.2 Cross-Feature Service Owner Resolution (`CostCatalogBridge`)

```text
CostAllocationService.RunAllocation
 └─► CostCatalogBridge.ValidateServiceOwner(ctx, tenantID, serviceID) [src/app/bridges/cost__catalog.bridge.go]
      └─► runBridgeCall (disabled check + 2s hop timeout + OTel span)
           └─► catalogBridgeProvider.GetServiceOwner [service-catalog.module.go]
                └─► ServiceCatalogService.GetService(ctx, tenantID, id) -> PostgresServiceCatalogAdapter
```
