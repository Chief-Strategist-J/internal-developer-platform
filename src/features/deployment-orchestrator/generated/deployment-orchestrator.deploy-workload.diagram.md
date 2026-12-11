# Process Diagram: `deployment-orchestrator.deploy-workload` (Generated Role 19)

```mermaid
flowchart TD
    S(["Start: command POST /api/v1/deployments"]) --> PG["Stage: predeploy-gates"]
    PG --> ID["verify-identity@v1 (when has_identity_gate)"]
    PG --> SEC["assess-image@v1"]
    PG --> POL["check-policy@v1"]
    PG --> ECO["evaluate-predeploy@v1"]
    ID --> J["Join: all applicable"]
    SEC --> J
    POL --> J
    ECO --> J
    J -- "blocked (rejected)" --> OUT_REJ["record-outcome@v1 (rejected)"]
    J -- "failed" --> OUT_FAIL["record-outcome@v1 (failed)"]
    J -- "passed" --> PROV["Stage: provision-and-rollout<br/>provision-workload@v1 (PIVOT)"]
    PROV -- "unknown" --> LKP["lookup-workload@v1"]
    LKP -- "found" --> POST
    LKP -- "not found" --> PROV
    PROV -- "failed pre-pivot" --> COMP["compensate-workload@v1"]
    COMP --> OUT_COMP["record-outcome@v1 (compensated)"]
    PROV -- "succeeded" --> POST["Stage: postdeploy-governance<br/>evaluate-postdeploy@v1"]
    POST --> OUT_OK["Stage: outcome<br/>record-outcome@v1 (completed)"]
    OUT_OK --> E(["Terminal: READY + outbox"])
```
