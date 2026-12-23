# Support & Troubleshooting Guide

This document explains how to diagnose issues locally, where to file bugs or feature requests, and how maintainer triage works for `internal-developer-platform`.

> **Security vulnerabilities:** Never report vulnerabilities via public issues, pull requests, or discussions. Follow [`SECURITY.md`](SECURITY.md) or GitHub Private Vulnerability Reporting.

---

## 1. Self-Service Diagnostics

Before opening an issue, check the built-in debugging utilities and operational runbooks:

1. **Local runtime status & logs:**
   ```bash
   bash scripts/run/dev.sh debug app logs --tail=200
   bash scripts/run/dev.sh debug postgres shell
   bash scripts/run/dev.sh debug redis shell
   bash scripts/run/dev.sh urls
   ```
2. **Health endpoints (default local admin port `9091` or `CLI_ADMIN_PORT`):**
   - `GET /healthz` — liveness
   - `GET /readyz` — PostgreSQL, Redis, and adapter readiness
3. **Runbooks & troubleshooting guides:**
   - [`docs/runbooks/README.md`](docs/runbooks/README.md)
   - [`docs/runbooks/deployment-orchestrator.deploy-workload.md`](docs/runbooks/deployment-orchestrator.deploy-workload.md)
   - [`docs/runbooks/environment-management.md`](docs/runbooks/environment-management.md)
   - [`docs/setup/local-kubernetes-setup-and-decisions.md`](docs/setup/local-kubernetes-setup-and-decisions.md)
4. **Check known limitations first:** Review the **Known gaps** section of [`README.md`](README.md) and [`docs/processes/pending-work.md`](docs/processes/pending-work.md).

---

## 2. How to Request Help

| Need | Channel | What to Include |
|---|---|---|
| Reproducible bug | GitHub Issue ([Bug Report template](.github/ISSUE_TEMPLATE/bug_report.yml)) | Commit SHA, feature module, HTTP status/`traceId`, sanitized logs, exact repro steps |
| Enhancement or new capability | GitHub Issue ([Feature Request template](.github/ISSUE_TEMPLATE/feature_request.yml)) | Use case, affected module(s), proposed contract/ADR impact |
| Security vulnerability | Private contact in [`SECURITY.md`](SECURITY.md) | Reproduction, affected boundary, severity assessment |
| Sensitive security follow-up | `@platform-security` / `jaydeep.9664920749@gmail.com` | Coordinated disclosure details only (no production credentials) |

---

## 3. Supported Versions & Maintenance Scope

Per [`SECURITY.md`](SECURITY.md), active fixes, CI verification, and security patches target the **`main`** branch. Historical development branches and unpatched local builds are not supported.

- Triage is handled on a best-effort maintainer schedule by `@platform-core` and `@platform-security`.
- Issues lacking minimal reproduction steps or containing unredacted secrets/credentials may be closed or edited for safety.
