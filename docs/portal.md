# Developer Portal (`typescript-modules/`)

A concise guide to the web UI for `internal-developer-platform`.

## Stack

From `typescript-modules/package.json`:

- **Framework:** Next.js `^16.5.3` (App Router), React `^19.3.1`, TypeScript `^7.1.2`
- **UI library:** Mantine `^8.3.18` + `@tabler/icons-react`
- **Observability:** OpenTelemetry browser/server instrumentation (`@vercel/otel`, `src/app/observe.ts`)
- **Tests:** `tsx --test` (unit) + Playwright `^1.66.1` (E2E/visual)
- **Local URL:** `http://localhost:7007` (`npm run dev` or `DEPS_MODE=local bash scripts/run/dev.sh portal`)

## How It Is Wired

```text
typescript-modules/src/
├─ app/
│  ├─ page.tsx              # Main AppShell, sidebar nav, session & feature wiring
│  ├─ auth/                 # OIDC / Keycloak login, callback, renew, logout
│  ├─ dev-login/            # Local dev admin session fallback (when no OIDC provider)
│  ├─ healthcheck/          # Portal health endpoint
│  ├─ flows.ts              # Feature definitions & settings metadata
│  ├─ network-consoles.tsx  # Mesh & routing sidebar consoles
│  └─ command-palette.tsx   # Quick navigation
├─ features/
│  ├─ <backend-feature>/    # UI, adapter, controller, models matching Go features
│  ├─ cluster-overview/     # Portal-only: K8s clusters + Docker hosts/settings
│  ├─ quick-deploy/         # Portal-only: single-screen deploy flow
│  ├─ delivery-infra.consoles.tsx
│  └─ security-ops.consoles.tsx
└─ shared/                  # Theme, inputs, tables, problem alerts, live-data helpers
```

## Auth & Session Flow

- **With Keycloak/OIDC:** `/auth/start` → provider login → `/auth/callback` → JWT stored in `localStorage` (`session.ts`), renewed proactively via `/auth/renew`.
- **Without OIDC (local dev):** `/dev-login` issues a local administrator session.
- **API calls:** Adapters attach `Authorization: Bearer <jwt>`, send `Idempotency-Key` on mutations, send `If-Match` where optimistic concurrency (`ETag`) is required, and parse RFC 9457 error responses with trace/request/correlation IDs.

## Portal-Only Feature Docs

- [`features/cluster-overview/README.md`](features/cluster-overview/README.md) — Kubernetes cluster views, cluster management, and Docker host/container/settings management.
- [`features/quick-deploy/README.md`](features/quick-deploy/README.md) — One-screen repository-to-deployment flow with CI trust checks and live status polling.

## Portal Status Note

Browser E2E tests still fail on several screens; see the "Production readiness" section in [`../README.md`](../README.md).
