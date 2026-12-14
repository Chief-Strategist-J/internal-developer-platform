# Secrets Management: Failure Modes & Recovery Catalog

Catalog of cryptographic, lease lifecycle, node mount, and rotation failure modes derived from [overview.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/secrets-management/overview.md) and [adr.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/secrets-management/adr.md).

> [!NOTE]
> Phase 1 covers `Case 03` and the lease part of `SEC-KILL-01` for Postgres (decisions/ADR-D5): an `issuing` lease left by a crash is dropped after the issue window; failed drops retry with backoff and end `orphaned` for operators, who re-queue them with `leases:revoke`.
>
> `src/features/secrets-management` is currently in design/scaffold phase (`context.yml` only; no Go handlers/services implemented yet). The cases below document the target invariants and recovery behaviors.

| Failure ID | Failure Mode | Root Cause | Impact | Mitigation & Operator Recovery | Severity |
|---|---|---|---|---|---|
| `P0-01` | Plaintext secret written to logs, DB backups, or disk swap | Debug logging or unhandled error serialization dumps incoming plaintext secret payload or decrypted DEK | Persistent exposure of credentials in log aggregators and cold DB backups | Strip/redact secret-flagged fields (`[REDACTED_SECRET]`) prior to logging or persistence; permit plaintext strictly in volatile RAM and Kubernetes CSI `tmpfs` mounts. Run immediate emergency rotation if exposure detected. | Critical |
| `P0-02` | Cross-tenant DEK decryption or shared KEK compromise | Tenant lookup bug or missing IAM ARN constraint allows Tenant A workload to decrypt DEK under shared or wrong KEK | Cross-tenant cryptographic boundary breach across stored secrets | Bind every secret version with unique 256-bit DEK encrypted by tenant-isolated KMS/HSM KEK plus authenticated associated data (`TenantID + SecretPath`); halt with cryptographic boundary error on mismatch. | Critical |
| `Case 01` | Cloud KMS rate-limiting (`429`) or outage during autoscaling burst | Black Friday or incident scale-out launches 200+ pods simultaneously needing KMS `Decrypt` calls | Pods fail init/CSI volume mount and enter `CrashLoopBackOff` | Serve unexpired versions from node-local `tmpfs` encrypted cache; apply decorrelated exponential jitter backoff (up to 3 retries) on KMS `429`; return `503` and page platform on-call if KMS remains unreachable. | Critical |
| `P1-03` | Hard-cut secret rotation causes microservice auth outage | Previous key (`v1`) revoked immediately before all pods reload `v2` | Hundreds of active workers fail with HTTP `401`/`403` against upstream API or DB | Maintain `DUAL_ACTIVE` state (`v1` and `v2` both valid) for bounded 24h grace window until workloads confirm reload, or use Blue/Green deployment swap when provider supports only 1 active key. | High |
| `Case 02` | Dirty `tmpfs` unmount leaves secret material on evicted node | Node OOM or CSI driver crash leaves unmounted secret files under `/var/lib/kubelet/pods/...` | Residual secret exposure on worker node filesystem across pod reschedules | Node cleanup daemon executes secure wipe (`shred -u`) on orphaned CSI `tmpfs` directories before node halt or kubelet pod-directory reclamation. | High |
| `Case 03` | Orphaned dynamic database credentials after orchestrator crash | Orchestrator pod restarts while managing active ephemeral DB leases; `DROP USER` never fires | Unclosed ephemeral accounts accumulate until Postgres/MySQL hits connection or role quota | Persist lease metadata (`lease_id`, `expires_at`, target DB ref) in durable DB; startup sweeper drops all expired ephemeral DB roles and queues upstream failures into DLQ for ops intervention. | High |
| `SEC-KILL-01` | Compromised secret stays valid across cached PDPs or running pods | Emergency revocation requested after public GitHub/issue leak fails to flush distributed caches | Attacker retains live credential window after revocation click | Emergency kill-switch synchronously invalidates cluster PDP caches, revokes upstream cloud/DB credential, marks all leases `REVOKED`, triggers rolling restart with placeholder, and emits SIEM critical audit event. | Critical |
| `SEC-PAYLOAD-413` | Oversized non-secret blob submitted as secret | Developer or CI script uploads multi-megabyte certificate bundle or binary file (`> 64 KB`) | KMS envelope storage bloat and slow CSI pod startup latency | Reject payloads `> 64 KB` with `HTTP 413 Payload Too Large` before invoking KMS; direct large config/artifacts to object storage with short-lived signed URLs. | Low |
| `PKI-001` | Internal mTLS or Ingress TLS cert expires due to `cert-manager` failure | Broken ACME DNS-01/HTTP-01 challenge or unreachable Vault Private CA issuer blocks `renewBefore: 720h` renewal | Service-to-service mTLS handshakes and external HTTPS fail cluster-wide | Monitor `certmanager_certificate_expiration_timestamp_seconds` with alert at `> 66%` lifetime elapsed (`ADR-002`); trigger manual Issuer health check and force `CertificateRequest` re-issuance. | Critical |

## Sweeper bound, shutdown and retry cases
| Case | Behaviour | Action |
|---|---|---|
| Config with attempts above the cap, a sweep interval below the upstream timeout, or a stop deadline below it | `BuildModule` returns a named error and the process refuses to start | Fix the values |
| Tick overrun (slow database target) | No new revocation starts once it could not finish before the tick deadline; remaining due leases wait for the next tick | Watch lease age past `expires_at` |
| Shutdown mid-tick | Cancellation stops the loop between leases; the revocation in flight finishes and commits within `upstream_timeout_seconds`, below the stop deadline | None |
| Many failures at once | Retry times are spread by jitter instead of aligning on the ceiling | None |
| Attempts reach `max_revoke_attempts` | Lease is `orphaned` and logged; the upstream is never called more often than the cap | Remove the account by hand, then re-run `RevokeLease` |

## Runbook: orphaned lease

Alert `SecretsLeaseOrphaned`: every revocation attempt failed, so the database account may still exist.

1. Find it: `GET /api/v1/secrets/leases` and look for state `orphaned`. The service log line `lease orphaned` carries the lease id and error code.
2. Fix the cause named by the code (database down, admin credential rotated, missing grant).
3. Retry: `POST /api/v1/secrets/leases:revoke` with the lease `publicId` and its current version in `If-Match`. The lease is queued again and ends `revoked`.
4. If the target database is gone for good, drop the account `idp_l_...` by hand if it still exists, and record that in the incident ticket.
