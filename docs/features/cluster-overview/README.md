# `cluster-overview` (Portal Module)

Frontend-only module under `typescript-modules/src/features/cluster-overview/` that provides the **Clusters and Docker** screen in the developer portal.

## Backend APIs Used

Declared in `typescript-modules/src/features/cluster-overview/context.yml`:

- `/api/v1/cluster`
- `/api/v1/clusters`
- `/api/v1/docker/hosts`
- `/api/v1/docker/settings`
- `/api/v1/deployments/workloads`

Served primarily by `src/features/kubernetes-workload-provisioning/` (see [`../kubernetes-workload-provisioning/overview.md`](../kubernetes-workload-provisioning/overview.md)).

## Structure

| Layer | Files | Responsibility |
|---|---|---|
| `adapter/` | `cluster-overview.adapter.ts`, `cluster-management.adapter.ts`, `docker-host.adapter.ts` | Typed REST clients with `Bearer` JWT, `Idempotency-Key` on mutations, `If-Match` (`ETag`) on updates/deletes, envelope unwrapping, and RFC 9457 error handling |
| `controller/` | `cluster-overview.helpers.ts`, `cluster-management.helpers.ts`, `docker-host.helpers.ts` | Pure parsing, formatting, validation, and pagination helpers |
| `models/` | `cluster-overview.model.ts`, `cluster-management.model.ts`, `docker-host.model.ts` | Wire types and constants shared by UI and adapters |
| `ui/` | `cluster-overview.shell.tsx`, `cluster-overview.tabs.tsx`, `cluster-overview.view.tsx`, `cluster-overview.dialogs.tsx`, `cluster-overview.footprint.tsx`, `cluster-overview.resource.tsx`, `cluster-management.tab.tsx`, `cluster-management.forms.tsx`, `docker-host.tab.tsx`, `docker-host.forms.tsx`, `docker-host.settings.tsx` | Runtime switcher (Kubernetes vs Docker), cluster KPIs/nodes/storage/workloads, cluster CRUD, and Docker host/container/network/volume/image management |
| `tests/` | `*.test.ts`, `*.test.tsx` | Adapter, helper, paging, and UI unit tests |

## Key Safety & API Constraints (`docker-host.forms.tsx`)

- **Host registration:** offers only `UNIX_SOCKET` and `TCP_TLS`. `TCP_TLS` requires a `secrets-management` `credentialRef.path` (resolved on the backend by `src/app/bridges/workload__docker_secrets.bridge.go` with immediate buffer zeroization).
- **Optimistic locking:** editing or deleting a Docker host fetches a fresh `ETag` and sends `If-Match` (PATCH uses merge-patch content type).
- **Disabled Docker options:** `privileged` mode, host networking, and bind mounts are not expressible through this API; `registryId` is intentionally omitted because the API rejects it with `422`.
- **Settings overrides:** `/api/v1/docker/settings` manages per-tenant overrides over server defaults (`If-Match` is omitted only when no override row exists yet).

## Common Failure Modes

- **Missing secret path for TLS host:** dialog blocks submit until `credentialRef.path` is filled.
- **Stale `ETag` (`412` / conflict):** reload the host before retrying edit or delete.
- **Unreachable cluster or Docker daemon:** surfaced via RFC 9457 `NoticeAlert` with trace/request/correlation IDs.
