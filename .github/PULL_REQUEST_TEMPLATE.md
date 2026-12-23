## Summary
<!-- Concisely explain what changed and why. -->

- **Feature / Scope:**
- **Related Issue / ADR:**

## Change Class
- [ ] **Low** (docs, non-behavioral tests, isolated cleanup)
- [ ] **Standard** (feature logic, REST endpoints, portal UI, feature migrations)
- [ ] **Sensitive** (`database/` roles/RLS, RBAC, secrets/KMS, `deploy/`, `.github/workflows/`, `integrations.yml`, `integration-policy.yml`) — tag `@platform-security`

## Contract, Data & Migration Checklist
- [ ] OpenAPI/AsyncAPI contracts (`src/api/contracts/`, `contracts/`) and `src/app/contract_parity_test.go` updated in this PR (if API surface changed)
- [ ] Forward-compatible `.up.sql` and `.down.sql` migrations added and rollback tested (`scripts/migrate/migrate.sh` & `scripts/migrate/rollback.sh`)
- [ ] Limits, timeouts, and toggles live in `integrations.yml` / `integration-policy.yml` / `config/` (no hardcoded production values)
- [ ] No fake, mock, or in-memory adapters introduced in production paths
- [ ] Container images remain pinned by immutable `sha256:` digest (no mutable tags)

## Security & Attestation
- [ ] No secrets, tokens, keys, `.env*` files, or real account IDs in diff
- [ ] All commits are cryptographically signed (`git commit -s -S`)

## Verification Executed Locally
<!-- Paste exact commands run and observed outcomes (passed/failed/skipped). -->
- [ ] `go mod verify`
- [ ] `go vet ./...`
- [ ] `go test -race -timeout 300s ./...`
- [ ] `cd typescript-modules && npm ci && npm run typecheck && npm test` (if portal touched)
- [ ] `kubectl kustomize` on `base/observability`, `base/apps`, `overlays/dev` (if `deploy/k8s/` touched)

## Rollback Plan
<!-- Describe how to safely revert this change in staging/production. -->
