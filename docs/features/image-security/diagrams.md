# Image Security — Architecture & Flow Diagrams

```mermaid
flowchart LR
    Workload["kubernetes-workload-provisioning"] -->|"X-03 Bridge (fail-closed)"| ImgSec["image-security Service"]
    API["REST API (/api/v1/image-security/*)"] --> ImgSec
    ImgSec -->|"ScanImage / GetSBOM"| Scanner["HTTP OCI / Artifact Analysis Adapter"]
    ImgSec -->|"VerifyAttestation"| Verifier["HTTP Cosign / BinAuthz Verifier Adapter"]
    ImgSec -->|"Waivers / Scans / Inventory"| PG["PostgreSQL (image_security schema)"]
```
