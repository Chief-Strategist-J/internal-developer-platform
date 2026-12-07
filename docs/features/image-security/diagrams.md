# Image Security — Architecture & Flow Diagrams

```mermaid
flowchart LR
    Workload["kubernetes-workload-provisioning"] -->|"X-03 Bridge (fail-closed)"| ImgSec["image-security Service"]
    API["REST API (/api/v1/image-security/*)"] --> ImgSec
    ImgSec -->|"ScanImage / GetSBOM"| Scanner["HTTP OCI / Artifact Analysis Adapter"]
    ImgSec -->|"VerifyAttestation"| Verifier["HTTP Cosign / BinAuthz Verifier Adapter"]
    ImgSec -->|"Waivers / Scans / Inventory"| PG["PostgreSQL (image_security schema)"]
```

---

## 2. Full Cross-Layer Runtime Call Stack & Quarantined Digest Admission

```mermaid
flowchart TD
    REQ["POST /api/v1/image-security/assess"] --> CC["ContractChain (415 / RateLimit / MaxBytesReader)"]
    CC --> RBAC["RBACMiddleware (ActionWrite)"]
    RBAC --> IDEM["IdempotencyMiddleware (PostgresIdempotencyStore)"]
    IDEM --> HDL["ImageSecurityHandler.HandleAssessScan"]
    HDL --> SVC["ImageSecurityService.AssessImageAdmissionWithMode"]
    SVC --> QUAR{"Digest Quarantined or VEX Exempt?"}
    QUAR -->|"Quarantined"| BLK["Reject Admission (403 / 422)"]
    QUAR -->|"Proceed"| SCAN["HTTPScannerAdapter / GCPArtifactAnalysisAdapter (resilience.NewHTTPClient)"]
    SCAN --> VER["Verify Attestation & Provenance Policy"]
    VER --> PG["PostgresRepositoryAdapter (image_scans / transitions)"]
```

---

## 3. Runtime Inventory Lifecycle & Cross-Feature Admission Bridges

```mermaid
flowchart LR
    LIFE["runtimeInventoryLifecycle (instrument.Launch)"] --> K8S["K8sRuntimeInventoryAdapter"]
    K8S --> PG["PostgresRepositoryAdapter (Runtime Inventory Snapshot)"]
    WP["WorkloadProvisioningService"] -->|"workload__imagesecurity"| BR["imageSecurityBridgeProvider"]
    DO["DeploymentOrchestratorService"] -->|"orchestrator__imagesecurity"| BR
    BR --> SVC["ImageSecurityService.AssessImageAdmission"]
```
