# Service Mesh (`mesh`): Architectural & Runtime Diagrams

> Documents the `mesh` module wiring, read-model query flow, and synchronous namespace enrollment sequence.

---

## 1. Module Architecture & Cross-Feature Bridges

```mermaid
flowchart LR
    Client["API Client / Portal UI"] --> Router["MeshRouter (RBAC + Idempotency)"]
    Router --> Handler["MeshHandler"]
    Handler --> Service["MeshService"]
    Service --> Rules["Domain Rules (Policy, Traffic, Settings)"]
    Service --> K8s["KubernetesClusterAdapter (ResilienceExecutor)"]
    Service --> Prom["PrometheusTelemetryAdapter (boundedTransport)"]
    Service --> PG["PostgresRepositoryAdapter (svc_mesh)"]
    PG --> Settings[("mesh.platform_settings")]
    PG --> Outbox[("mesh.outbox")]
    K8s --> KubeAPI["Kubernetes API + Istio CRDs"]
    Prom --> PromAPI["Prometheus HTTP API"]
    Routing["routing module"] --> BridgeR["routing__mesh.bridge.go"]
    Obs["centralized-observability"] --> BridgeO["observability__mesh.bridge.go"]
    BridgeR --> Service
    BridgeO --> Service
```

---

## 2. Namespace Enrollment Sequence

```mermaid
sequenceDiagram
    autonumber
    participant Admin as "PlatformAdmin Client"
    participant Router as "MeshRouter (RBAC + Idempotency)"
    participant Hdl as "MeshHandler"
    participant Svc as "MeshService"
    participant Rules as "Policy Rules"
    participant DB as "PostgresRepositoryAdapter"
    participant K8s as "KubernetesClusterAdapter"

    Admin->>Router: "POST /api/v1/clusters/{clusterId}/mesh/namespaces/{namespace}/enroll"
    Router->>Hdl: "Enroll (Idempotency-Key + JSON)"
    Hdl->>Hdl: "DecodeStrictJSON (confirmNamespace)"
    Hdl->>Svc: "Enroll(ctx, scope, namespace, cmd)"
    Svc->>Rules: "Check confirmNamespace == namespace"
    Svc->>Svc: "guardChange (PlatformAdmin, visible, not protected, no approval env, Istio installed)"
    alt "Guard Fails"
        Svc-->>Admin: "403 / 409 / 422 ProblemDetails"
    else "Guards Pass"
        Svc->>DB: "Record(mesh.namespace.enroll.v1) -> mesh.outbox"
        DB-->>Svc: "Committed"
        Svc->>K8s: "LabelNamespace (ApplyPatchType, fieldManager=idp-mesh)"
        K8s-->>Svc: "Patched"
        Svc->>K8s: "namespaceView (re-read namespace + pods)"
        Svc-->>Admin: "200 Enrollment"
    end
```

---

## 3. Service Traffic & Health Read Flow

```mermaid
flowchart TD
    Req["GET .../services/{id}/health?window=N"] --> Decode["DecodeServiceID (base64url + DNS label check)"]
    Decode --> MeshCheck["requireMesh (checkCluster + Istio control-plane)"]
    MeshCheck --> Vis["Check namespace visibility (PlatformAdmin or tenant label)"]
    Vis --> Limits["Load mesh.platform_settings (409 if unsaved)"]
    Limits --> PromCheck{"Prometheus URL & istio_requests_total present?"}
    PromCheck -- "No" --> Uncollected["telemetry.collected=false, errorRatio=nil"]
    PromCheck -- "Yes" --> Query["Instant rate query over istio_requests_total"]
    Uncollected --> Health["Compute status from ReadyEndpoints / Endpoints"]
    Query --> Health
    Health --> Resp["200 Health response"]
```
