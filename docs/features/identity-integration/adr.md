# Architecture Decision Records (ADRs) — `identity-integration`

---

## ADR-001: OIDC Authorization Code / JWKS Caching, SCIM Provisioning, & SSF Signal Ingestion

- **Status:** Accepted
- **Context:** The platform integrates with external enterprise IdPs over OIDC, SCIM 2.0, Backchannel Logout, and Shared Signals Framework (SSF) while enforcing strict tenant isolation and serving cross-feature identity checks for RBAC, workload provisioning, and deployment orchestration.
- **Decision:**
  1. Implement `IdentityService` (`identity-integration.service.go`) with cached JWKS verification (`cachedJWKSKey`, `refreshJWKSKeys`, `verifyRawIDToken`), cryptographic state consumption (`consumeCallbackState`), SCIM user sync, SSF event handling, and OIDC backchannel logout.
  2. Persist identity issuers, sessions, and directory state via `PostgresRepositoryAdapter` (`identity-integration.postgres.repository.adapter.go`) behind repository ports.
  3. Expose `IdentityBridgeProvider` (`VerifyCallerAuthorization`, `ResolveWorkloadIdentity` in `index.go`) consumed across feature boundaries via `src/app/bridges/{identity__rbac,orchestrator__identity,workload__identity}.bridge.go`.
- **Consequences:** Identity protocols stay decoupled behind hexagonal ports while cross-feature bridges consume verified caller/workload identity metadata without direct internal imports.

---

## ADR-002: Managed Lifecycle Spawning (`instrument.Launch`), Hardened HTTP Client (`resilience.NewHTTPClient`), & Strict Size/Typing Compliance

- **Status:** Accepted (`2026-12-07`, Issues `#130`, `#132`, Commits `5be28aa`, `e4a34bf`)
- **Context:** Background directory reconciliation needed panic-recoverable trace-propagated goroutine management (`OB-50`), outbound HTTP calls to external IdPs needed redirect blocking and response-size caps (`I-146`), and handlers/services required typed request envelopes and `<=30L`/`<=5p` compliance.
- **Decision:**
  1. Launch `directoryReconciliationLifecycle.runReconcileLoop` exclusively via `instrument.Launch(runCtx, l.runReconcileLoop)` (`identity-integration.module.go`).
  2. Route outbound IdP / JWKS / SCIM HTTP calls through `resilience.NewHTTPClient` in `HTTPIdentityClientsAdapter` (`identity-integration.http.idp.adapter.go`), disabling cross-host redirects (`BlockRedirects`).
  3. Enforce `<=30L`, `<=5p`, strictly typed contracts (`identity-integration.types.go`), and typed response/failure envelopes (`identity-integration.rest.handler.go`) in commit `e4a34bf`.
- **Consequences:** Outbound IdP adapters are hardened against redirect SSRF and payload exhaustion; background directory reconciliation integrates cleanly with graceful shutdown and observability traces.

---

## Appendix A: Runtime Call Stacks

### A.1 OIDC Callback & Session Issuance Stack (`GET /api/v1/auth/oidc/callback`)

```text
main() [src/main.go]
 └─► ContractChain(cfg.API, mux) [src/infra/middleware/http_chain.middleware.go]
      └─► IdentityRouter.RegisterRoutes(mux) [identity-integration.router.go]
           └─► IdentityHandler.HandleOIDCCallback -> completeOIDCCallbackResponse [identity-integration.rest.handler.go]
                └─► IdentityService [identity-integration.service.go]
                     ├─► consumeCallbackState -> PostgresRepositoryAdapter
                     ├─► HTTPIdentityClientsAdapter (resilience.NewHTTPClient -> IdP /token + /jwks)
                     └─► refreshJWKSKeys -> verifyRawIDToken -> Persist Session (PostgreSQL)
```

### A.2 Authenticated Session & SCIM Mutation Stack (`/api/v1/identity/sessions/refresh`, `/scim/users`)

```text
ContractChain -> RBACMiddleware.RequirePermission(authz.ResourceAuth, authz.ActionWrite)
 └─► IdempotencyMiddleware -> IdentityHandler.HandleSessionsRefresh / HandleSessionsLogout / HandleSCIMUsers
      └─► IdentityService -> PostgresRepositoryAdapter / HTTPIdentityClientsAdapter
```

### A.3 Cross-Feature Bridge & Background Directory Reconciliation Stack

```text
[Background] Start(ctx) -> directoryReconciliationLifecycle.Start [identity-integration.module.go]
 └─► instrument.Launch(runCtx, l.runReconcileLoop) -> ticker -> IdentityService reconcile sweep

[Bridge] DeploymentOrchestrator / WorkloadProvisioning / RBAC
 └─► src/app/bridges/{orchestrator__identity,workload__identity,identity__rbac}.bridge.go
      └─► IdentityModule.BridgeProvider() [identityBridgeProvider]
           └─► VerifyCallerAuthorization / ResolveWorkloadIdentity
```
