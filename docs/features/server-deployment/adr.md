# Architecture Decision Records (ADRs) — `server-deployment`

> Documents architectural decisions directly observable in `src/features/server-deployment/`, `src/app/compose_server_deployment.go`, and `src/app/bridges/server_deployment.bridge.go`. Historical design discussions not present in the repository are marked accordingly.

---

## ADR-001: Trust-on-Confirm SSH Pinning & Secret-Custody Separation

- **Status:** Accepted (observed in `server-deployment.ssh.adapter.go`, `server-deployment.service.go`, and `server_deployment.bridge.go`)
- **Context:** Connecting to customer-owned servers over SSH risks leaking private keys to MITM hosts and exposing credentials in database dumps or logs. Historical ADR rationale beyond header blueprints is not documented in code.
- **Decision:**
  1. Probe the host key in `SSHAdapter.HostKey` by returning `errProbed` inside `HostKeyCallback` during key exchange — aborting before authentication so no private key is ever offered.
  2. Persist private keys exclusively in `secrets-management` via `ServerDeploymentKeys` (under `server-deployment/<srv_id>`), mark `privateKey` as `writeOnly` in OpenAPI, omit it from `Server` JSON responses, and clear byte buffers with `defer clear(key)` / `value.Zeroize()`.
  3. Block all dials until `TrustServer` verifies the exact SHA-256 fingerprint, then enforce `ssh.FixedHostKey` (preferring `rsa-sha2-512` / `rsa-sha2-256` for RSA keys).
  4. Screen resolved destination IPs post-DNS via `dialer.Control` calling `rules.DialAllowed` to block link-local metadata (`169.254.169.254`), unspecified, multicast, and (by default) loopback addresses.
- **Consequences:** Operators must complete an explicit two-step register-then-trust workflow before testing or deploying to a server, preventing credential exposure on unverified hosts.

---

## ADR-002: Archive-Only Remote Docker Builds with Blue-Green Nginx Switch

- **Status:** Accepted (observed in `server-deployment.deploy.service.go` and `server-deployment.rules.go`)
- **Context:** Target servers need to build and run arbitrary tenant repositories without holding Git credentials or dropping live traffic during failed deployments.
- **Decision:**
  1. Download a single commit archive tarball via `source-control-integration` (`DownloadSourceArchive`) and stream it over SSH stdin into `tar -xzf - --strip-components=1` inside a mode-`700` temp directory removed via `defer`.
  2. Bind published container ports to loopback only (`127.0.0.1::<container_port>`), wait `startup_check_seconds`, and require `docker inspect` to report `true 0` (running with zero restarts).
  3. Write `/<nginx_conf_dir>/idp-<app_id>.conf`, validate with `nginx -t`, and reload before calling `store.Promote`; restore the previous Nginx site if reload or promotion fails.
  4. Remove the previous container only after Postgres promotion succeeds, and support rollback by reusing the previous image tag (`reuse_image = true`) when status is `SUPERSEDED`.
- **Consequences:** Git tokens never leave the platform control plane, and broken builds or crashing containers never overwrite the live release. However, `live()` scans only the newest `max_list_limit` releases (noted as a `shortcut:` comment in `server-deployment.service.go:291`).

---

## ADR-003: In-Module Outbox Relay & Forced Tenant RLS

- **Status:** Accepted (observed in `server-deployment.module.go` and `20261229120000_create_server_deployment.up.sql`)
- **Context:** Unlike `mesh` and `routing`, `server-deployment` writes audit events to `server_deployment.outbox_events` and directly registers `messaging.NewOutboxRelay` inside `BuildModule` when `deps.Broker != nil`.
- **Decision:**
  1. Enforce `ENABLE` + `FORCE ROW LEVEL SECURITY` on all four tables (`servers`, `apps`, `releases`, `outbox_events`) using `app.current_tenant_id`.
  2. Use partial unique indexes (`releases_one_deploying_uq`, `releases_one_live_uq`) to guarantee database-level serialization of deployments per app.
  3. Register graceful shutdown lifecycle `server-deployment.deployments` to cancel in-flight deployment contexts and wait for failure recording before exit.
- **Consequences:** Audit publishing is self-contained inside the module, and concurrent deploy requests cannot corrupt release state even across multiple replicas.

---

## Appendix A: Runtime Call Stacks

### A.1 Server Registration & Trust

```text
buildServerDeploymentModule() [src/app/compose_server_deployment.go]
 └─► Router.RegisterRoutes(mux) [server-deployment.rest.handler.go]
      ├─► POST /api/v1/server-deployment/servers (RBAC + Idempotency)
      │    └─► Service.RegisterServer -> rules.Server -> SSHAdapter.ValidateKey -> SSHAdapter.HostKey (abort in KEX)
      │         └─► ServerDeploymentKeys.Store (secrets-management) -> PostgresStore.InsertServer (with outbox_events)
      └─► POST /api/v1/server-deployment/servers/{id}/trust
           └─► Service.TrustServer (compare SHA-256 fingerprint) -> PostgresStore.TrustServer -> Service.TestServer
```

### A.2 Asynchronous Deployment Pipeline

```text
POST /api/v1/server-deployment/apps/{id}/deploy (202 Accepted)
 └─► Service.Deploy -> Service.launch -> PostgresStore.InsertRelease (DEPLOYING + outbox_events)
      └─► Service.start (background goroutine tracked by sync.WaitGroup)
           └─► pipeline.deploy() [server-deployment.deploy.service.go]
                ├─► Service.connect (requires trusted, reads key from secrets-management, pins FixedHostKey)
                ├─► pipeline.build (ServerDeploymentSource.Archive -> tar over SSH -> docker build)
                ├─► pipeline.runContainer (127.0.0.1::port -> sleep startup_check_seconds -> docker inspect == "true 0")
                ├─► pipeline.publish (tee nginx conf -> nginx -t -> nginx -s reload; restore on error)
                ├─► PostgresStore.Promote (SUPERSEDED old LIVE -> LIVE new + outbox_events)
                └─► docker rm -f <previous container>
```
