# Repository Agent Mandates: GitHub `protect-main` & Pre-Push Rules

All coding agents (Claude, Gemini, Codex, Copilot) MUST enforce these rules before committing or pushing:

1. **Protected `main` Branch (Zero Bypass):** Never commit directly to, create, delete, or force-push `main`. Always branch from updated `main` (`feat/...`, `fix/...`, `docs/...`) and merge only via Pull Request.
2. **Signed Commits Required (`required_signatures`):** Every commit MUST be cryptographically signed (`git config commit.gpgsign true` + registered SSH/GPG signing key on GitHub). Abort if no signing key is configured.
3. **Mandatory Pre-Commit & Pre-Push Verification:** Install tracked hooks via `bash scripts/git-hooks/install.sh`. Before any `git push` or PR update:
   - Verify no secrets/private keys or `.env` files are staged and no unsigned commits exist in `origin/main..HEAD`.
   - Check only what changed (the full suite with `-race` runs in PR CI, which skips draft PRs): `bash scripts/check/check-all-contracts.sh` when `src/`, `config/`, `database/`, `contracts/`, `go.mod`/`go.sum`, `assets.go` or `scripts/check/` change; `go test -vet=all` on the changed Go packages only.
   - If `deploy/k8s/` changed, validate `kubectl kustomize` on `deploy/k8s/base/observability`, `deploy/k8s/base/apps`, and `deploy/k8s/overlays/dev`.
   - If `typescript-modules/` changed, run `npm run typecheck && npm test` inside `typescript-modules/`.
4. **PR Merge Gates (`protect-main`):** Do not auto-merge a PR until CI workflows (`.github/workflows/ci-platform-main.yml`, affected `ci-<feature>.yml`), **CodeQL** (`high_or_higher` security / `errors` alerts), and **Code Quality** (`errors` severity) pass, review threads are resolved, and required approvals (including extra approval for unattributed AI/Copilot PRs) are satisfied.

<!-- gortex:communities:start -->
## Community Skills

| Area | Description | Explore |
|------|-------------|---------|
| Environment Management Tests 28 Dirs | 2162 symbols | `analyze(operation:"communities", id:"community-370")` |
| Infrastructure Adapters 68 Dirs | 1636 symbols | `analyze(operation:"communities", id:"community-369")` |
| Automated Rollback Tests 38 Dirs | 1286 symbols | `analyze(operation:"communities", id:"community-243")` |
| Infra Middleware 32 Dirs | 1099 symbols | `analyze(operation:"communities", id:"community-705")` |
| Infrastructure Adapters 26 Dirs | 981 symbols | `analyze(operation:"communities", id:"community-706")` |
| Infrastructure Adapters 41 Dirs | 971 symbols | `analyze(operation:"communities", id:"community-432")` |
| Infrastructure Adapters 59 Dirs | 967 symbols | `analyze(operation:"communities", id:"community-730")` |
| Internal Service 11 Dirs | 912 symbols | `analyze(operation:"communities", id:"community-478")` |
| App Bridges 46 Dirs | 809 symbols | `analyze(operation:"communities", id:"community-497")` |
| Infra Observability 27 Dirs | 791 symbols | `analyze(operation:"communities", id:"community-711")` |
| Kubernetes Workload Provisioning Tests 18 Dirs | 774 symbols | `analyze(operation:"communities", id:"community-756")` |
| Infrastructure Adapters 39 Dirs | 772 symbols | `analyze(operation:"communities", id:"community-317")` |
| Gitops Reconciliation Tests 44 Dirs | 749 symbols | `analyze(operation:"communities", id:"community-391")` |
| Features Environment Management Callcontrolplanetypedjson | 734 symbols | `analyze(operation:"communities", id:"community-352")` |
| Role Based Access Control Tests 12 Dirs | 713 symbols | `analyze(operation:"communities", id:"community-570")` |
| Service Templates Tests 8 Dirs | 666 symbols | `analyze(operation:"communities", id:"community-623")` |
| Infrastructure Adapters 23 Dirs | 647 symbols | `analyze(operation:"communities", id:"community-746")` |
| Rest V1 14 Dirs | 612 symbols | `analyze(operation:"communities", id:"community-314")` |
| Internal Contracts 23 Dirs | 491 symbols | `analyze(operation:"communities", id:"community-745")` |
| Cmd Idp 14 Dirs | 482 symbols | `analyze(operation:"communities", id:"community-752")` |

<!-- gortex:communities:end -->

## Mandatory: no hardcoded values, no fake or in-memory adapters

- Never write hardcoded strings, numbers, URLs, ports, limits or timeouts in code. Read them from config, constants files or the contracts, and ask the owner when a value has no source.
- Never write in-memory, fake, stub or mock adapters or repositories in production code. Adapters talk to the real backing system (Postgres, NATS, Kubernetes, Docker, cloud APIs). If one already exists, delete it first. Test doubles live only in `_test.go` files.
- Contract order when rules conflict: integration, then data, then API, then domain. The harmonization contract settles any conflict between them.
