# ADR: Zero-RSA Policy & Post-Quantum Cryptography (PQC) Migration

- **Status:** Proposed
- **Date:** 2026-12-09
- **Scope:** `internal-developer-platform` (TLS transport, internal JWTs/HMACs, S3 forensic store, internal asymmetric signing, CI static guardrails)

---

## 1. Context & Threat Model

### 1.1 Quantum Threat Split (Shor vs. Grover)
- **Asymmetric cryptography (Broken by Shor's algorithm):** RSA-2048/4096, ECDHE, ECDSA, and Ed25519 rely on integer factorization or discrete logarithms. A cryptographically relevant quantum computer breaks them in polynomial time. Worse, encrypted TLS traffic recorded today is vulnerable to **"harvest now, decrypt later"** attacks.
- **Symmetric cryptography & hashing (Weakened by Grover's algorithm):** Grover's algorithm halves effective brute-force bit security (`256-bit` symmetric → `128-bit` quantum security; `512-bit` digest/HMAC → `256-bit` quantum security). `AES-256-GCM`, `SHA-256`/`SHA-512`, and `HMAC-SHA512` remain quantum-resistant without needing lattice schemes.

### 1.2 Current Cryptographic Inventory in `internal-developer-platform`
| Surface | Current Implementation | Quantum Posture | File |
|---|---|---|---|
| **TLS Transport** | Go `crypto/tls` defaults (Go 1.26+ enables `X25519MLKEM768` by default) | Hybrid PQ enabled by default, not explicitly pinned | `src/infra/clients/resilience/http_client.go` |
| **Internal Platform JWTs** | `HS256` (`HMAC-SHA256`) | Quantum-safe symmetric; upgradeable to `HS512` | `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.jwt.repository.adapter.go` |
| **Task Leases, Webhooks, Cursors** | `HMAC-SHA256` | Quantum-safe symmetric | `role-based-access-control.service.go`, `gitops-reconciliation.rules.go` |
| **S3 Forensic Store** | `AWS4-HMAC-SHA256` request signing; plaintext body | Auth is quantum-safe; payload lacks client-side `AES-256-GCM` | `src/features/automated-rollback/internal/infrastructure/adapters/forensic_store_s3.adapter.go` |
| **GitHub App Auth** | `RS256` (`crypto/rsa`) | **External vendor constraint** (GitHub API requires `RS256`) | `src/features/environment-management/internal/infrastructure/adapters/environment-management.githost.http.adapter.go` |
| **External OIDC IdP Verification** | `RS256`, `ES256` | **External vendor constraint** (upstream IdP JWKS) | `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go` |

---

## 2. Decision

Adopt a **Zero-RSA policy for all platform-controlled cryptography** and standardize on NIST-approved post-quantum and 256-bit+ symmetric primitives:

| Domain | Target Standard | NIST / Spec | Key / Signature Size | Rationale |
|---|---|---|---|---|
| **TLS Key Exchange** | **`X25519MLKEM768`** (TLS 1.3) | **FIPS 203** (hybrid `X25519` + `ML-KEM-768`) | `~1.2 KB` share | Defeats harvest-now-decrypt-later; hybrid guarantees security if either classical or lattice breaks. |
| **Internal Asymmetric Signing** | **`ML-DSA-65`** (via `cloudflare/circl`) | **FIPS 204** | `~1.95 KB` pubkey / `~3.3 KB` sig | Quantum-safe signatures for audit records, forensic manifests, and artifact attestations. |
| **Conservative Archive Signing** | **`SLH-DSA`** (optional fallback) | **FIPS 205** (stateless hash-based) | `~7.8–17 KB` sig | Hash-only security assumption for long-lived root/release artifacts if desired later. |
| **Internal Bearer JWTs & HMACs** | **`HS512`** (`HMAC-SHA512`, `>=64`-byte key) | **FIPS 198-1 / 180-4** | `64 B` tag | Avoids `~3.3 KB` HTTP header bloat per request while providing 256-bit+ Grover margin. |
| **Data at Rest (S3 Forensics)** | **`AES-256-GCM`** + `AWS4-HMAC-SHA256` | **NIST SP 800-38D** | `32 B` key / `12 B` nonce | Client-side authenticated encryption before S3/MinIO upload; binds tenant/run metadata in AAD. |

### 2.1 Hard Rules & Exceptions
1. **Zero New RSA:** No feature, adapter, or test may introduce `crypto/rsa`, `RS256`, `RS384`, or `RS512` in platform-controlled paths.
2. **Scoped External Exception:** `RS256`/`ES256` is permitted **only** in the two external boundary adapters (`environment-management.githost.http.adapter.go` for GitHub Apps and `identity-integration.http.idp.adapter.go` for upstream OIDC JWKS) until those providers support `ML-DSA`.

### 2.2 Internal Architecture & Cryptographic Flow Diagrams

```mermaid
flowchart LR
    Client["Client / Browser / CLI"] -->|"TLS 1.3: X25519MLKEM768<br/>(FIPS 203 Hybrid KEM)"| Ingress["Platform API Ingress<br/>(AES-256-GCM Session)"]
    Ingress -->|"Bearer JWT (HS512, 64B MAC)"| RBAC["RBAC Middleware<br/>(HMAC-SHA512 Verify)"]
    RBAC -->|"Authorized Request"| Services["Feature Services"]

    Services -->|"1. Sign Manifest (ML-DSA-65)"| Crypto["src/infra/crypto<br/>(FIPS 204 Signer)"]
    Crypto -->|"2. Encrypt Payload (AES-256-GCM + AAD)"| S3Adapter["forensic_store_s3.adapter.go"]
    S3Adapter -->|"3. Auth PUT (AWS4-HMAC-SHA256)"| S3["MinIO / S3 Bucket"]

    Services -.->|"External Boundary Only<br/>(RS256 / ES256)"| Ext["GitHub App / External OIDC"]
```

#### Flow A — Hybrid TLS 1.3 `X25519MLKEM768` Handshake (Internal Mechanics)

```mermaid
sequenceDiagram
    participant C as Client (Go crypto/tls)
    participant S as Server (Platform / Cloudflare)
    C->>S: ClientHello + X25519 pubkey + ML-KEM-768 encapsulation key (ek)
    S->>S: Compute X25519 shared secret (ss_cl)<br/>ML-KEM.Encaps(ek) -> (ciphertext ct, ss_pq)
    S->>C: ServerHello + X25519 pubkey + ML-KEM ciphertext (ct)
    C->>C: Compute ss_cl + ML-KEM.Decaps(dk, ct) -> ss_pq<br/>HKDF-Extract(ss_cl || ss_pq) -> AES-256-GCM traffic keys
    C<<->>S: Encrypted Application Data (AES-256-GCM)
```

#### Flow B — Forensic Bundle Sign + Encrypt + Upload (`ML-DSA-65` + `AES-256-GCM` + `SigV4`)

```mermaid
sequenceDiagram
    participant Svc as AutomatedRollbackService
    participant Cry as src/infra/crypto (ML-DSA-65)
    participant S3A as S3ForensicStoreAdapter
    participant S3 as MinIO / S3

    Svc->>Cry: Sign(manifestJSON, keyID)
    Cry-->>Svc: ~3.3 KB ML-DSA-65 signature + keyID
    Svc->>S3A: PutForensicBundle(tenant, key, bundle+sig)
    S3A->>S3A: Generate 12B random nonce<br/>AAD = tenant_id | service_name | object_key<br/>Ciphertext = AES-256-GCM.Seal(DEK, nonce, payload, AAD)
    S3A->>S3A: Sign HTTP PUT with AWS4-HMAC-SHA256
    S3A->>S3: PUT /{bucket}/{key} + x-amz-meta-kek-id + x-amz-meta-nonce
    S3-->>S3A: 200 OK (ETag)
```

---

## 3. Detailed Migration Plan

### Phase 1 — Explicit `X25519MLKEM768` TLS Enforcement
- **Target:** `src/infra/clients/resilience/http_client.go` and platform HTTP/admin TLS server builders.
- **Changes:**
  1. Set `MinVersion: tls.VersionTLS13` and `CurvePreferences: []tls.CurveID{tls.X25519MLKEM768, tls.X25519}` on outbound `http.Transport.TLSClientConfig` (keeping `X25519` as secondary fallback only for external peers that have not yet deployed ML-KEM).
  2. Enforce `tls.X25519MLKEM768` first on internal cluster mTLS/HTTPS listeners.
- **Verification:** Unit tests asserting `TLSClientConfig.MinVersion == tls.VersionTLS13` and `CurvePreferences[0] == tls.X25519MLKEM768`.

### Phase 2 — Symmetric Hardening (`HS512` JWTs & `AES-256-GCM` Forensics)
- **Target A (JWTs):** `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.jwt.repository.adapter.go`
  1. Rotate signing to `jwt.SigningMethodHS512` with `>=64`-byte `JWT_SECRET`.
  2. During zero-downtime rollout, accept `jwt.WithValidMethods([]string{"HS512", "HS256"})` for one token TTL (`<=1h`), then restrict to `[]string{"HS512"}` only.
- **Target B (S3 Forensics):** `src/features/automated-rollback/internal/infrastructure/adapters/forensic_store_s3.adapter.go`
  1. Encrypt payload bytes client-side with `AES-256-GCM` (`crypto/aes` + `crypto/cipher`) using a fresh 12-byte `crypto/rand` nonce per object.
  2. Pass `tenant_id|service_name|object_key` as GCM Additional Authenticated Data (AAD) to prevent cross-tenant ciphertext swapping.
  3. Store envelope metadata (`x-amz-meta-enc-alg: AES-256-GCM`, `x-amz-meta-kek-id`, nonce) alongside the ciphertext; keep `AWS4-HMAC-SHA256` for S3 request auth.

### Phase 3 — Internal Post-Quantum Signatures (`ML-DSA-65`)
- **Target:** New package `src/infra/crypto/` + `github.com/cloudflare/circl/sign/mldsa/mldsa65`.
- **Changes:**
  1. Define a minimal `Signer` / `Verifier` interface in `src/infra/crypto` keyed by `keyID` so keys rotate cleanly without changing callers.
  2. Sign forensic bundle manifests, audit-trail entries, and internal deployment attestations with `ML-DSA-65`.
  3. Reject unsigned or classical-RSA-signed internal manifests.

### Phase 4 — Static Guardrail & External Sunset
- **Target:** `scripts/check/check-all-contracts.sh`.
- **Changes:**
  1. Add rule **`PQC-01`**: fail CI if `crypto/rsa` or `SigningMethodRS` appears in any `.go` file outside the two allowlisted external adapters (`environment-management.githost.http.adapter.go`, `identity-integration.http.idp.adapter.go`, and their unit tests).
  2. Retire the allowlist entries as soon as GitHub Apps and upstream OIDC providers support `ML-DSA`.

---

## 4. Operational Risks & Mitigations
- **Header size bloat:** Mitigated by keeping HTTP bearer tokens on `HS512` (`64 B` MAC) and reserving `ML-DSA-65` (`~3.3 KB`) for manifests, audit records, and offline attestations.
- **S3 key rotation:** Envelope `x-amz-meta-kek-id` allows decrypting historical forensic bundles after key rotation without re-encrypting S3 objects in place.
- **Legacy TLS peers:** Keeping `tls.X25519` as the second entry in `CurvePreferences` prevents breaking third-party webhooks while guaranteeing `X25519MLKEM768` for all modern peers (including Cloudflare, GitHub, and internal Go services).
