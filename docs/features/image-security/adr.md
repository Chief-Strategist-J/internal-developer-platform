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
