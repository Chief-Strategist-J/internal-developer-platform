# GitOps Reconciliation: Failure Modes & Recovery Catalog

> Failure modes covering ArgoCD reconciliation, task execution leases, outbox relay workers, secret manifest validation, and HTTP contract hardening (`2026-12-07`).

---

| Failure ID | Failure Mode | Root Cause | Impact | Mitigation & Operator Recovery | Severity |
|---|---|---|---|---|---|
| **GR-01** | Expired or invalid task execution lease (`gitops__rbac.bridge.go`) | Async reconciliation worker exceeds task lease TTL or token revoked while queued | `taskLeasePortAdapter` fails closed before executing `ArgoCDClientAdapter` sync. | Inspect RBAC lease state and re-enqueue clean reconciliation run. | P1 |
| **GR-02** | Unauthorized secret mechanism or plaintext secret in manifest | Manifest omits sealed/external-secret wrapper verified by `ConfigurableSecretAdapter.ValidateSecretManifest` | Validation rejects sync request before mutating Git or ArgoCD state (`422`). | Migrate plaintext Kubernetes `Secret` into approved KMS/ExternalSecrets mechanism. | P0 |
| **GR-03** | Outbox relay crash / stalled event publication | DB connection drop or downstream event bus timeout inside `GitOpsOutboxRelayLifecycle` | Unsent records remain durably queued in `PostgresOutboxAdapter`; `instrument.Launch` preserves trace/recovery. | Verify Postgres health and check outbox backlog depth. | P2 |
| **GR-04** | Webhook signature mismatch or wrong media type (`415`) | Git host webhook payload signed with stale HMAC secret or non-JSON `Content-Type` | `ContractChain` (`415`) or `IngestWebhook` (`401`) drops payload safely. | Rotate matching webhook secret in configuration and send `application/json`. | P2 |
