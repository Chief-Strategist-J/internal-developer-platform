# Server Deployment (`server-deployment`) — SSH Docker & Nginx Deployments

## Purpose & Scope

`server-deployment` registers customer-owned Linux servers over SSH, enforces trust-on-confirm host-key pinning, downloads commit archives from `source-control-integration`, builds and runs Docker containers on the target host, switches an Nginx reverse proxy site, and tracks release logs and rollbacks.

- **Public module surface:** `src/features/server-deployment/server-deployment.module.go` (`ServerDeploymentModule`) and `src/features/server-deployment/index.go` (`Config`, `Keys`, `Source`).
- **OpenAPI contract:** `src/api/contracts/openapi/server-deployment/v1/openapi.yaml` (11 path entries, 14 HTTP operations).
- **Missing metadata:** Neither `src/features/server-deployment/context.yml` nor `typescript-modules/src/features/server-deployment/context.yml` exists in the repository (gap noted in `failure-cases.md`).
- **Frontend module:** `typescript-modules/src/features/server-deployment/` (`adapter/server-deployment.adapter.ts`, `models/server-deployment.model.ts`, `ui/server-connections.tsx`, `ui/server-deployments.view.tsx`, `index.ts`; no `tests/` directory).

## REST Surface (`src/features/server-deployment/internal/api/rest/v1/server-deployment.rest.handler.go`)

All routes require an authenticated tenant principal (`authz.ResourceInfrastructure`: `ActionRead` for `GET`, `ActionWrite` for `POST`/`DELETE`). All `POST` routes enforce `IdempotencyMiddleware.WrapRequired` when `rt.idemp != nil`.

| Method & Path | Handler / Service | Status | Notes |
|---|---|---|---|
| `GET /api/v1/server-deployment/servers` | `Service.Servers` | `200` | Tenant-scoped page (`truncated` when exceeding `max_list_limit`). |
| `POST /api/v1/server-deployment/servers` | `Service.RegisterServer` | `201` | Closed JSON; `privateKey` is write-only, stored in `secrets-management` under `server-deployment/<srv_id>`. |
| `DELETE /api/v1/server-deployment/servers/{id}` | `Service.DeleteServer` | `200` | Blocked by FK if apps still reference the server; revokes secret after DB delete. |
| `POST /api/v1/server-deployment/servers/{id}/trust` | `Service.TrustServer` | `200` | Compares SHA-256 fingerprint, marks `trusted = true`, then runs `TestServer`. |
| `POST /api/v1/server-deployment/servers/{id}/test` | `Service.TestServer` | `200` | Runs `docker version`, `nginx -t`, and `tar --version` over pinned SSH. |
| `GET /api/v1/server-deployment/apps` | `Service.Apps` | `200` | Expires stale `DEPLOYING` releases before listing; computes `url` from `nginx_listen_port`. |
| `POST /api/v1/server-deployment/apps` | `Service.CreateApp` | `202` | Requires trusted server; inserts app + initial release and starts async pipeline. |
| `GET /api/v1/server-deployment/apps/{id}` | `Service.App` | `200` | Expires stale `DEPLOYING` releases before reading. |
| `DELETE /api/v1/server-deployment/apps/{id}` | `Service.DeleteApp` | `200` | Rejected while `DEPLOYING`; removes Nginx config, containers, images, then DB row. |
| `POST /api/v1/server-deployment/apps/{id}/deploy` | `Service.Deploy` | `202` | Requires 40-char hex `commitSha`; starts async pipeline. |
| `POST /api/v1/server-deployment/apps/{id}/rollback` | `Service.Rollback` | `202` | Only restores a `SUPERSEDED` release of the same app (`reuse_image = true`). |
| `GET /api/v1/server-deployment/apps/{id}/releases` | `Service.Releases` | `200` | Omits `log` text from list rows (`''`). |
| `GET /api/v1/server-deployment/apps/{id}/logs` | `Service.RuntimeLog` | `200` | Runs `docker logs --tail <runtime_log_lines>` on the current `LIVE` container. |
| `GET /api/v1/server-deployment/releases/{id}` | `Service.Release` | `200` | Returns single release including stored deployment `log`. |

## Core Business Flow

1. **Server Registration & Trust-on-Confirm:**
   - Validates `name`, `host`, `port` (defaults to `ssh_default_port`), `user`, and unencrypted PEM/OpenSSH `privateKey` within `max_private_key_bytes`.
   - Probes SSH host key (`SSHAdapter.HostKey`) aborting during key exchange (`errProbed`) so no credential is ever offered to an untrusted host.
   - Stores private key in `secrets-management` via `ServerDeploymentKeys` bridge (`src/app/bridges/server_deployment.bridge.go`), zeroizing key bytes with `defer clear(key)`. Rolls back secret if DB insert fails.
   - Rejects any SSH dial (`connect`) until `TrustServer` confirms the exact SHA-256 fingerprint.
2. **Asynchronous Release Pipeline (`server-deployment.deploy.service.go`):**
   - Connects with `ssh.FixedHostKey` and screens resolved IPs via `rules.DialAllowed` (blocks unspecified, multicast, link-local, and optionally loopback).
   - For new builds (not rollback): downloads commit archive via `source-control-integration` (`ServerDeploymentSource` bridge), uploads via `tar -xzf - --strip-components=1` into `<remote_work_dir>/idp-<rel_id>` (mode `700`), and runs `docker build`. Git credentials never leave the platform.
   - Starts container with `-p 127.0.0.1::<container_port>` and `--label idp.app=<app_id>`, waits `startup_check_seconds`, verifies `docker inspect` reports `true 0` (running, 0 restarts), and reads the ephemeral loopback port via `docker port`.
   - Writes Nginx site (`idp-<app_id>.conf`), tests with `nginx -t`, reloads with `nginx -s reload`. On failure, restores previous site or removes new site.
   - Atomically promotes release (`LIVE`) and supersedes prior `LIVE` release (`SUPERSEDED`) in Postgres, then removes old container. Logs flush periodically to Postgres (`right(log || chunk, max_log_bytes)`).

## Persistence & Configuration

- **PostgreSQL schema / role:** `server_deployment` / `svc_server_deployment` (plus `cdc_server_deployment` relay role).
- **Tables (`src/features/server-deployment/database/migrations/20261229120000_create_server_deployment.up.sql`):** All four tables have `ENABLE ROW LEVEL SECURITY` + `FORCE ROW LEVEL SECURITY` keyed on `app.current_tenant_id`:
  - `server_deployment.servers`: tenant-scoped server registry (`UNIQUE (tenant_id, name)`).
  - `server_deployment.apps`: tenant-scoped apps (`FK -> servers`, unique `(tenant_id, server_id, name)` and `(tenant_id, server_id, hostname)`).
  - `server_deployment.releases`: release history (`FK -> apps ON DELETE CASCADE`), status check `('DEPLOYING', 'LIVE', 'FAILED', 'SUPERSEDED')`, partial unique indexes `releases_one_deploying_uq` and `releases_one_live_uq` (at most one `DEPLOYING` and one `LIVE` release per app).
  - `server_deployment.outbox_events`: tenant-scoped audit outbox with `idp_shared.apply_outbox_relay_policy`.
- **Audit events (`server-deployment.types.go`):** `server-deployment.audit.server_registered.v1`, `server_host_key_trusted.v1`, `server_removed.v1`, `deploy_requested.v1`, `deploy_succeeded.v1`, `deploy_failed.v1`, `app_removed.v1`.
- **Outbox relay & shutdown:** `BuildModule` registers `deployments` lifecycle (cancels running deploys and waits on `wg`) and `messaging.NewOutboxRelay` whenever `deps.Broker != nil`.
- **Configuration (`src/infra/config/server_deployment.config.go`):** `ssh_default_port`, `ssh_dial_timeout_seconds`, `command_timeout_seconds`, `deploy_timeout_seconds`, `startup_check_seconds`, `log_flush_seconds`, `max_log_bytes`, `runtime_log_lines`, `max_archive_bytes`, `max_private_key_bytes`, `max_list_limit`, `nginx_listen_port`, `nginx_conf_dir`, `remote_work_dir`, `image_prefix`, `allow_loopback_hosts`.

## Cross-Feature Wiring

- **Composition:** Built inside `buildServerDeploymentModule` (`src/app/compose_server_deployment.go`, called from `src/app/compose.go:151`).
- **Bridges (`src/app/bridges/server_deployment.bridge.go`):**
  - `ServerDeploymentKeys` -> `secrets-management` (uses `runBridgeCall` with circuit/timeout/disabled flag and subject `k8s_service_account: idp-system/server-deployment`).
  - `ServerDeploymentSource` -> `source-control-integration` (`DownloadSourceArchive`).

## Key Invariants

- **Trust-on-Confirm SSH Pinning:** Credentials are never sent during host-key probing and every dial pins the stored public key.
- **No Git Credentials on Target Hosts:** Only the commit archive tarball streams over SSH.
- **Allow-List Input & Shell Quoting:** `rules.Server`, `rules.App`, `rules.Commit`, and POSIX single-quote `rules.Quote` protect remote shell commands and Nginx config generation.
- **SSRF Dial Screening:** `rules.DialAllowed` rejects unspecified, multicast, link-local (e.g., `169.254.169.254`), and loopback (unless `allow_loopback_hosts: true`) IPs post-resolution.
- **Single Concurrent Deploy / Live Release:** Enforced by Postgres partial unique indexes.
