# Architecture Decision Records (ADRs): Secrets Management & Cryptography

## ADR-001: Application-Layer CMEK Envelope Encryption (AES-256-GCM DEK + Cloud KMS KEK)
- **Status**: Accepted
- **Context**: Government compliance mandates Customer-Managed Encryption Keys (CMEK) and prohibits storing plaintext secrets in memory or persistent databases, while direct KMS API encryption for every secret read/write exceeds cloud API quotas and introduces prohibitive latency.
- **Decision**: Implement a two-tier envelope encryption engine (`src/infra/clients/kms/`):
  1. Generate an ephemeral 256-bit AES Data Encryption Key (DEK) for each payload.
  2. Encrypt the secret payload locally using AES-256-GCM with a random 96-bit nonce.
  3. Wrap the DEK with Google Cloud KMS Key Encryption Key (KEK).
  4. Persist the ciphertext alongside the encrypted DEK and authentication tag in a structured binary envelope.
- **Consequences**: Satisfies government CMEK custody requirements; reduces Cloud KMS API roundtrips; provides sub-millisecond encryption and decryption of workload secrets.

---

## ADR-002: Automated Dual-Issuer PKI and Certificate Lifecycle via `cert-manager.io/v1`
- **Status**: Accepted
- **Context**: Hand-rolling private CA keys, generating raw OpenSSL certificates in Go, and storing private keys in application containers creates key leakage vulnerabilities and manual rotation burdens.
- **Decision**: Implement declarative Certificate and Issuer manifest generation (`src/infra/clients/certificates/`) targeting `cert-manager.io/v1`:
  1. Support dual issuer hierarchies: Public ACME (Let's Encrypt / Google Trust Services) for public ingress and Private CA (Vault / ClusterIssuer) for internal mTLS.
  2. Configure automated renewal at 66% of certificate validity lifetime (`renewBefore: 720h`).
  3. Enforce 4096-bit RSA or ECDSA P-256/P-384 key algorithms.
- **Consequences**: Hand-rolled OpenSSL scripts are eliminated; certificates rotate automatically without pod downtime; Private CA root keys remain securely inside the dedicated PKI infrastructure.


---

## Phase 0 Decision Records

> **Revision Scope (`2026-12-11`):** Phase 0 design decisions, each in its own file under [decisions/](decisions/). They narrow or clarify the ADRs above; they do not replace them.

| ADR | Title | Register | Status | Reversibility |
|---|---|---|---|---|
| [**ADR-D1**](decisions/ADR-D1-envelope-ciphertext-in-postgres.md) | Envelope ciphertext in Postgres as separate `bytea` columns (resolves `DC-130` tension, clarifies ADR-001 envelope format) | Q1, Q6, `P0-01`, `P0-02` | Accepted | Costly |
| [**ADR-D2**](decisions/ADR-D2-own-outbox-audit-events.md) | Audit via own outbox event `secrets-management.audit.<verb_past>.v1` and own relay | Q3, `X-09`, `G-08`, `H-85` | Accepted | Reversible |
| [**ADR-D3**](decisions/ADR-D3-phase-0a-scope.md) | Phase 0a: static secrets and kill-switch; dynamic secrets and leases are Phase 1 | Q7, Q12 | Accepted | Reversible |
| [**ADR-D5**](decisions/ADR-D5-phase-1-dynamic-leases.md) | Phase 1: dynamic Postgres credentials, leases, sweeper | `Case 03`, `SEC-KILL-01`, `P0-01` | Accepted | Costly |
| [**ADR-D4**](decisions/ADR-D4-tenant-guc-name.md) | Tenant GUC `app.current_tenant_id` varchar; open against `DC-73` | Q13, `DC-73` | Accepted, cross-feature item open | Costly |
