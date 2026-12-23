# Release & Versioning Policy

This document describes versioning, artifact generation, compatibility guarantees, and release execution for `internal-developer-platform`.

---

## 1. Versioning Scheme

- Platform and CLI releases use Semantic Versioning tags (`vMAJOR.MINOR.PATCH`).
- Breaking HTTP API changes require a versioned path or contract bump under [`src/api/contracts/openapi/`](src/api/contracts/openapi/) rather than mutating an existing schema incompatibly.
- All release commits must originate from protected `main` via reviewed, SSH/GPG-signed pull requests.

---

## 2. Automated CLI Release Artifacts

Tag pushes matching `v*` (or manual workflow dispatches) trigger [`.github/workflows/release-idp.yml`](.github/workflows/release-idp.yml), which builds CGO-disabled static binaries with `-trimpath -ldflags="-s -w"` for:

- `idp-linux-amd64`
- `idp-linux-arm64`
- `idp-darwin-amd64`
- `idp-darwin-arm64`
- `checksums.txt` (`sha256sum` over all release binaries)

On `v*` tag pushes, the workflow publishes those binaries and `checksums.txt` to the matching GitHub Release.

---

## 3. Container & Manifest Releases

- Container builds are defined in [`deploy/docker/`](deploy/docker/) and exposed via `make docker-build` (setting `APP_BUILD_REVISION` from `git rev-parse HEAD`).
- Production deployment manifests in [`deploy/k8s/`](deploy/k8s/), [`deploy/helm/`](deploy/helm/), and [`deploy/argocd/`](deploy/argocd/) must reference immutable image digests (`sha256:...`).
- Before cutting a release, verify Kustomize renders cleanly:
  ```bash
kubectl kustomize deploy/k8s/base/observability > /dev/null
kubectl kustomize deploy/k8s/base/apps > /dev/null
kubectl kustomize deploy/k8s/overlays/dev > /dev/null
```

---

## 4. Database & Rollback Compatibility

1. Every release must include paired `.up.sql` and `.down.sql` migrations tested with [`scripts/migrate/migrate.sh`](scripts/migrate/migrate.sh) and [`scripts/migrate/rollback.sh`](scripts/migrate/rollback.sh).
2. Schema changes must remain forward-compatible with the prior running `platform-api` build during zero-downtime rollout.
3. Emergency fixes follow the hotfix workflow in [`CONTRIBUTING.md`](CONTRIBUTING.md): branch from the release tag or `main`, apply minimal verified fix, run CI + CodeQL, and tag a patch release (`vX.Y.(Z+1)`).
