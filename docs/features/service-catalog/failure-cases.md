# Service Catalog: Failure Modes & Recovery Catalog

> Failure modes covering `service-catalog` HTTP ingress, tenant isolation, PostgreSQL durability, and cross-feature `CostCatalogBridge` calls (`2026-12-07`).

---

| Failure ID | Failure Mode | Root Cause | Impact | Mitigation & Operator Recovery | Severity |
|---|---|---|---|---|---|
| **SC-01** | Cross-tenant registration spoof (`403`) | Request body `tenant_id` differs from JWT authenticated subject tenant | `VerifyPrincipalMatch` aborts request before `ServiceCatalogService.RegisterService`. | Caller must match JWT `tenant_id` claim or re-authenticate under target tenant. | P1 |
| **SC-02** | Duplicate or conflicting idempotency retry | Same `Idempotency-Key` sent with altered payload or Postgres store down (`503`) | `IdempotencyMiddleware.WrapRequired` returns cached response, `409 Conflict`, or fail-closed `503`. | Generate fresh UUID `Idempotency-Key` or restore PostgreSQL `platform.idempotency_records`. | P1 |
| **SC-03** | Unsupported `Content-Type` / malformed JSON (`415` / `400`) | Caller omits `application/json` or sends unknown JSON fields | Rejected by `ContractChain` (`415`) or `DecodeStrictJSON` (`400`). | Send `Content-Type: application/json` matching exact `RegisterServiceInput` schema. | P3 |
| **SC-04** | Cross-feature bridge timeout / disabled | `CostCatalogBridge` kill-switched (`SetDisabled(true)`) or `> 2s` Postgres stall | `ValidateServiceOwner` fails closed so cost allocation does not bind unverified service labels. | Inspect PostgreSQL lock contention in `service_catalog` and verify bridge switch state. | P2 |
