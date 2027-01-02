# Documentation Index

A simple map of all documentation in `internal-developer-platform`. Start here instead of digging through individual feature folders.

## System in 30 Seconds

Developers bring code + a `Dockerfile` (or image digest). The platform scans it, checks policies, and runs it on **Kubernetes**, **Docker hosts**, or **SSH servers** — driven by the Next.js portal, the `idp` CLI, or REST API.

```mermaid
flowchart LR
  User["Developer / Operator"] --> Portal["Portal (Next.js 16)<br/>localhost:7007"]
  User --> CLI["idp CLI / REST"]
  Portal --> API["Platform API (Go 1.27.0)<br/>28 feature modules"]
  CLI --> API
  API --> PG["PostgreSQL (RLS)<br/>313 .up.sql migrations"]
  API --> Redis["Redis (idempotency/state)"]
  API --> NATS["NATS JetStream (outbox/DLQ)"]
  API --> Temp["Temporal (durable workflows)"]
  API --> K8s["Kubernetes / Argo CD"]
  API --> Docker["Docker Engine hosts"]
  API --> SSH["SSH servers (nginx + docker)"]
```

## Start Here

| Goal | Read |
|---|---|
| Run locally in 2 minutes | [`../README.md`](../README.md) |
| Understand the backend architecture & 28 modules | [`../ARCHITECTURE.md`](../ARCHITECTURE.md) |
| Understand the developer portal (Next.js UI) | [`portal.md`](portal.md) |
| Set up local Kind Kubernetes | [`setup/local-kubernetes-setup-and-decisions.md`](setup/local-kubernetes-setup-and-decisions.md) |
| Troubleshoot a running system | [`runbooks/README.md`](runbooks/README.md) |
| Security & threat model | [`../THREAT_MODEL.md`](../THREAT_MODEL.md), [`../SECURITY.md`](../SECURITY.md) |

## Folder Map (Current vs Historical)

| Folder | What lives here | Status |
|---|---|---|
| [`features/`](features/) | Per-feature docs (`overview.md`, `adr.md`, `diagrams.md`, `failure-cases.md`) for **all 28 backend modules** + **2 portal-only UI modules** (`cluster-overview`, `quick-deploy`) + 2 cross-cutting guides (`container-images`, `technology-stack`) | Current (primary reference) |
| [`runbooks/`](runbooks/) | Operator troubleshooting guides (`deployment-orchestrator`, `environment-management`, `mesh`) | Current |
| [`setup/`](setup/) | Local Kubernetes setup and decisions | Current |
| [`decisions/`](decisions/) | Consolidated cross-cutting ADRs and decision register (see [`decisions/README.md`](decisions/README.md)) | Current |
| [`desison/`](desison/) | Redirect stubs only pointing to `../decisions/` (retained for legacy YAML/config references — do not add new ADRs here) | Legacy redirect stubs |
| [`processes/`](processes/) | Point-in-time audits, curl coverage snapshot, pending-work tracker, contract reviews | Snapshot / historical (check dates!) |
| [`exit/`](exit/) | External integration exit checklists | Reference |
| [`reports/`](reports/) | Generated reports (`database-report.html`) | Generated |
| [`stacks-watch-observability-plan.html`](stacks-watch-observability-plan.html) | Plan-only Reliability Overview BRD blueprint (with exact reference screenshots in `assets/stacks-watch/`) | Plan (unbuilt) |
| [`../idp-docs/content/`](../idp-docs/content/) | User-facing portal guides and feature docs (nested git repo) | Current |

## Where to Look for Specific Facts

- **API routes & schemas:** `src/api/contracts/openapi/<feature>/v1/openapi.yaml` (28 feature directories + `v1.yaml` + `changelog.md`).
- **Async events:** `messaging/topics/topics.yaml` and `src/api/contracts/asyncapi/`.
- **Configuration keys:** `config/default.yaml` (33 top-level sections) and `.env.example`.
- **CLI binaries (`src/cmd/`):** `idp`, `migrate`, `local-git-worker`, `orchestration-worker`, `replay-dead-letters`.
- **Source of truth when docs disagree with code:** `src/app/compose.go` (wiring), `go.mod` (Go version), `typescript-modules/package.json` (portal versions), and each feature's `context.yml`.

## Known Doc Gaps

- **Large historical docs** (`SECURITY.md`, `docs/processes/curl-coverage.md`, `docs/features/environment-management/`) remain long for archival detail.
- **Runbooks** exist for only 3 of the 28 backend features (`deployment-orchestrator`, `environment-management`, `mesh`); other features rely on their `failure-cases.md`.
- **18 older feature doc folders** have only been grep-checked (not line-by-line audited), with `environment-management` and `role-based-access-control` flagged for review.
