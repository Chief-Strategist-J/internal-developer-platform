# Architecture Decision Records (ADRs) & Decision Register

Canonical location for cross-cutting ADRs and platform decision registers in `internal-developer-platform`. Add all new ADRs here.

| Document | Date | Status | Owner | Summary |
|---|---|---|---|---|
| [`0003-github-source-control-integration.md`](0003-github-source-control-integration.md) | 2026-12-14 | `ACCEPTED` | `@platform-core` | GitHub source control integration design (Phase 1–4, decisions `A-01..A-17`) |
| [`adr-temporal-orchestration.md`](adr-temporal-orchestration.md) | 2026-12-11 | `ACCEPTED` | `@platform-core` | Adoption of Temporal (`go.temporal.io/sdk`) as the durable execution engine |
| [`adr-pqc-zero-rsa-migration.md`](adr-pqc-zero-rsa-migration.md) | 2026-12-09 | `Proposed` | — | Zero-RSA policy and post-quantum cryptography migration roadmap |
| [`platform-decision-register.md`](platform-decision-register.md) | 2026-11-27 | Open register (22 decisions, 12 design gaps) | `@Chief` | `kubernetes-workload-provisioning` decision register and resolution order |

> **Legacy path note:** [`../desison/`](../desison/) contains redirect stubs only, retained solely because existing YAML/config files still cite `docs/desison/`. Do not edit or add ADRs under `docs/desison/`.
