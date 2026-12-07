# Image Security — Architecture Decision Records

## ADR-001: Digest-Only Pod Slot Enforcement (`D-SLOT`)
- **Decision**: Enforce `@sha256:` immutable digests and verifier attestations across every container slot (`CONTAINER`, `INIT_CONTAINER`, `NATIVE_SIDECAR`, `IMAGE_VOLUME`, `EPHEMERAL_DEBUG`) via `ValidatePodSlotsAdmission` and Kubernetes `ValidatingAdmissionPolicy` CEL rules.
- **Consequence**: Tag-only references (`:latest`, `:v1`) are rejected fail-closed at admission.

## ADR-002: Provenance & Attestation Verification (`D-VERIFY`, `D-CI`, `D-BASE`)
- **Decision**: Require trigger-invoked GitHub Actions OIDC/SLSA provenance from allowlisted repositories and vendor-hardened minimal base images.
- **Consequence**: Manual/local builds (`IsTriggerBuild == false`) are blocked even if CVE scan returns 0 findings.

## ADR-003: Regionalized Scanning & GKE Standard COS Pools (`B-1`, `B-3`)
- **Decision**: Use regionalized private Artifact Analysis / OCI HTTP scanning (US-only Preview CV check disabled) and GKE Standard COS node pools.
- **Consequence**: Meets strict data-residency boundaries while preserving node-level OS hardening.

## ADR-004: Integration Contract v1.0 Compliance
- **Decision**: Register OCI scanner (`image-security-oci-scanner`), Cosign/Binary-Auth verifier (`image-security-attestor-verifier`), Postgres store (`image-security-postgres-store`), and workload admission bridge (`kubernetes-workload-provisioning-image-security`) in `integrations.yml` with `M-xx` parameters, kill switches, and fail-closed degradation.

---

## ADR-005: Resilience HTTP Client Hardening, Lifecycle Propagation, & Strict Contract Refactoring (`2026-12-07`)
- **Status:** Accepted (`2026-12-07`, Issues `#130`, `#132`, Commits `5be28aa`, `2091d9f`)
- **Context:** Outbound HTTP scanners (`HTTPScannerAdapter`, `GCPArtifactAnalysisAdapter`) needed redirect-blocking SSRF protections and response size bounds (`I-146`), while routers/handlers/services required `<=30L`/`<=5p` compliance, `runtimeInventoryLifecycle` trace propagation (`instrument.Launch`), and typed failure/response helpers.
- **Decision:**
  1. Wire outbound scanner & verifier transports through `resilience.NewHTTPClient` in `image-security.http.scanner.adapter.go` and `image-security.gcp.scanner.adapter.go` (`5be28aa`).
  2. Spawn `runtimeInventoryLifecycle` background scans via `instrument.Launch` (`image-security.module.go`).
  3. Refactor `ImageSecurityRouter`, `ImageSecurityHandler`, and `ImageSecurityService` to `<=30L`/`<=5p` and strict typed request payloads (`2091d9f`).
- **Consequences:** Scanner adapters fail closed on cross-host HTTP 3xx redirects or oversized manifests, and all admission routes obey uniform contract middleware.

---

## Appendix A: Runtime Call Stacks

### A.1 Image Admission, Waiver, Inventory & VEX HTTP Call Stack

```text
main() [src/main.go]
 └─► ContractChain(cfg.API, mux) [src/infra/middleware/http_chain.middleware.go]
      ├─► recoverMiddleware -> corsMiddleware -> rejectChainViolations (406 / 415 / rate) -> MaxBytesReader
      └─► ImageSecurityRouter.RegisterRoutes(mux) [image-security.router.go]
           ├─► RBACMiddleware.RequirePermission(..., authz.ActionWrite|Read)
           └─► [Writes] IdempotencyMiddleware -> ImageSecurityHandler (HandleAssessScan / HandleCreateWaiver / HandleInventory / HandleVEX)
                └─► ImageSecurityService.AssessImageAdmissionWithMode -> enrichCommandForAdmission -> scanCommandIfEmpty
                     ├─► HTTPScannerAdapter / GCPArtifactAnalysisAdapter (resilience.NewHTTPClient)
                     ├─► PostgresRepositoryAdapter (image_security schema, RLS)
                     └─► [Background] runtimeInventoryLifecycle (instrument.Launch) -> K8sRuntimeInventoryAdapter
```

### A.2 Cross-Feature Admission Bridge Call Stack (`orchestrator__imagesecurity` & `workload__imagesecurity`)

```text
WorkloadProvisioningService / DeploymentOrchestratorService
 └─► src/app/bridges/{workload,orchestrator}__imagesecurity.bridge.go
      └─► imageSecurityBridgeProvider [image-security.module.go]
           └─► ImageSecurityService.AssessImageAdmission -> checkDigestQuarantined -> Scanner / Verifier Ports
```
