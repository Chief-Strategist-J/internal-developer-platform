# ADR-D1: Envelope Ciphertext Stored in Postgres as Separate `bytea` Columns

- **Status:** Accepted (`2026-12-11`), Q1 and Q6 of the Phase 0 spec
- **Register:** Q1 (blocking), Q6, `P0-01`, `P0-02`, `DC-130`, `I-83`, `DC-175`, `I-173`
- **Reversibility:** Costly

- **Context:**
  `DATA XIII.1` (`DC-130`) says secrets are never stored in the model; credentials are references to a secret manager (`I-83`). `adr.md` ADR-001 and `business-logic.md` tier 1 say this feature **is** the secret store and persists ciphertext, wrapped DEK, nonce and tag. `DC-175` and `I-173` explicitly allow envelope encryption with per-tenant keys. `adr.md` also draws a binary "CMEK" header envelope, while the existing `EnvelopeEncryptionEngine` in `src/infra/clients/kms/` uses a JSON struct with base64 fields.
- **Alternatives Considered:**
  1. Reference-only: the database keeps metadata and GCP Secret Manager version references, values live in GCP Secret Manager — **Rejected:** simpler, but contradicts ADR-001, drops per-tenant KEK crypto-shredding and moves custody out of the feature.
  2. Binary CMEK header envelope as in `adr.md` — **Rejected:** a second format next to the engine's struct, with no gain.
  3. Engine struct persisted as separate `bytea` columns, ciphertext at the application layer — **Accepted.**
- **Decision:**
  1. The feature is the secret manager, so the `DC-130` purpose is declared in `context.yml` `deviations` as a recorded reading, not a waiver.
  2. Ciphertext, wrapped DEK, nonce and tag are separate `bytea` columns with `data_class: secret`. No plaintext column exists. Plaintext and its fingerprints never appear in keys, indexes, idempotency keys, logs, spans or backups.
  3. Encryption reuses `EnvelopeEncryptionEngine` (`EncryptSecret` / `DecryptSecret`). It is not re-implemented. Gaps are fixed additively in that package: a real GCP KMS client, DEK and plaintext zeroization.
  4. AAD is always `tenant_id + secret_path` (plus version) and an empty AAD is rejected (`P0-02`), so ciphertext moved across rows fails to open.
  5. The platform's own bootstrap credentials (`deploy/k8s/base/security-secrets/external-secrets.yaml`) stay out of scope and are not conflated with tenant secrets.
- **Consequences:**
  - Per-tenant KEK gives crypto-shredding as the erasure path.
  - `adr.md` ADR-001 wording about a "structured binary envelope" is read as the engine's struct.
  - DB backups contain ciphertext only; a dump search for plaintext is a Phase 0a integration test (`P0-01` proof).
