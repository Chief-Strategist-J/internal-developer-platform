# Repository Agent Mandates: GitHub `protect-main` & Pre-Push Rules

All coding agents (Claude, Gemini, Codex, Copilot) MUST enforce these rules before committing or pushing:

1. **Protected `main` Branch (Zero Bypass):** Never commit directly to, create, delete, or force-push `main`. Always branch from updated `main` (`feat/...`, `fix/...`, `docs/...`) and merge only via Pull Request.
2. **Signed Commits Required (`required_signatures`):** Every commit MUST be cryptographically signed (`git config commit.gpgsign true` + registered SSH/GPG signing key on GitHub). Abort if no signing key is configured.
3. **Mandatory Pre-Commit & Pre-Push Verification:** Install tracked hooks via `bash scripts/git-hooks/install.sh`. Before any `git push` or PR update:
   - Verify no secrets/private keys or `.env` files are staged and no unsigned commits exist in `origin/main..HEAD`.
   - Run `bash scripts/check/check-all-contracts.sh` always, and `go mod verify`, `go test -vet=all -race -timeout 300s ./...` when `src/`, `config/`, `database/`, `deploy/`, `contracts/`, `go.mod`/`go.sum`, `assets.go`, or CI/check files change (full `-race` also runs in PR CI).
   - If `deploy/k8s/` changed, validate `kubectl kustomize` on `deploy/k8s/base/observability`, `deploy/k8s/base/apps`, and `deploy/k8s/overlays/dev`.
   - If `typescript-modules/` changed, run `npm run typecheck && npm test` inside `typescript-modules/`.
4. **PR Merge Gates (`protect-main`):** Do not auto-merge a PR until CI workflows (`.github/workflows/ci-platform-main.yml`, affected `ci-<feature>.yml`), **CodeQL** (`high_or_higher` security / `errors` alerts), and **Code Quality** (`errors` severity) pass, review threads are resolved, and required approvals (including extra approval for unattributed AI/Copilot PRs) are satisfied.

<!-- gortex:communities:start -->
## Community Skills

| Area | Description | Explore |
|------|-------------|---------|
| Infrastructure Adapters 44 Dirs | 1455 symbols | `analyze(operation:"communities", id:"community-346")` |
| Infrastructure Adapters 12 Dirs Github Com Stretchr Testify Req | 1140 symbols | `analyze(operation:"communities", id:"community-276")` |
| Infra Middleware 41 Dirs | 1089 symbols | `analyze(operation:"communities", id:"community-531")` |
| Infrastructure Adapters 37 Dirs | 999 symbols | `analyze(operation:"communities", id:"community-450")` |
| Domain Rules 24 Dirs | 817 symbols | `analyze(operation:"communities", id:"community-159")` |
| Infra Observability 19 Dirs | 690 symbols | `analyze(operation:"communities", id:"community-537")` |
| Infrastructure Adapters 28 Dirs Make | 649 symbols | `analyze(operation:"communities", id:"community-231")` |
| Infrastructure Adapters 19 Dirs | 644 symbols | `analyze(operation:"communities", id:"community-432")` |
| Clients Cloudresource 14 Dirs | 636 symbols | `analyze(operation:"communities", id:"community-573")` |
| Internal Contracts 44 Dirs | 621 symbols | `analyze(operation:"communities", id:"community-582")` |
| Clients Gateway 16 Dirs | 607 symbols | `analyze(operation:"communities", id:"community-581")` |
| Infrastructure Adapters 27 Dirs | 581 symbols | `analyze(operation:"communities", id:"community-565")` |
| Gitops Reconciliation Tests 35 Dirs | 563 symbols | `analyze(operation:"communities", id:"community-301")` |
| Infrastructure Adapters 12 Dirs Recorderror | 477 symbols | `analyze(operation:"communities", id:"community-540")` |
| Infrastructure Adapters 5 Dirs | 467 symbols | `analyze(operation:"communities", id:"community-330")` |
| Role Based Access Control Tests 10 Dirs | 434 symbols | `analyze(operation:"communities", id:"community-454")` |
| Infra Middleware 6 Dirs | 424 symbols | `analyze(operation:"communities", id:"community-257")` |
| Infrastructure Adapters 21 Dirs | 424 symbols | `analyze(operation:"communities", id:"community-571")` |
| Clients Rollouts 6 Dirs | 411 symbols | `analyze(operation:"communities", id:"community-502")` |
| Cmd Idp 16 Dirs | 411 symbols | `analyze(operation:"communities", id:"community-579")` |

<!-- gortex:communities:end -->
