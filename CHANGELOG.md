# Changelog

All notable changes to `internal-developer-platform` will be documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and releases adhere to Semantic Versioning (`vMAJOR.MINOR.PATCH`) as defined in [`RELEASE.md`](RELEASE.md).

---

## [Unreleased]

### Added
- Enterprise documentation suite: [`ARCHITECTURE.md`](ARCHITECTURE.md), [`GOVERNANCE.md`](GOVERNANCE.md), [`MAINTAINERS.md`](MAINTAINERS.md), [`SUPPORT.md`](SUPPORT.md), [`RELEASE.md`](RELEASE.md), [`THREAT_MODEL.md`](THREAT_MODEL.md), [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md), [`docs/runbooks/README.md`](docs/runbooks/README.md), PR/Issue templates, and Dependabot configuration.
- Developer portal screens for observability, incidents, and `service-templates`.
- Full module composition in [`src/app/compose.go`](src/app/compose.go) covering all 25 platform features, including `TemplatesModule` and `AuditTrailModule` broker event wiring.
- Real PostgreSQL-backed API endpoints, migrations, and contract suites across `deployment-orchestrator`, `infrastructure-as-code` (Terraform program & cloud connections), `self-service-provisioning`, `cost-allocation`, `service-catalog` (domains/SSL), `environment-management` (app env vars & secret rotation), `image-security` (registries/inventory), `centralized-observability`, `policy-as-code`, `incident-management`, and `kubernetes-workload-provisioning`.

### Changed
- Updated [`CONTRIBUTING.md`](CONTRIBUTING.md) and [`README.md`](README.md) to reflect `Go 1.26.0`, the removal of Rust/legacy scripts, `scripts/run/dev.sh`, mandatory signed PR workflows, and `25/25` wired module status.
- Refreshed top-level docs ([`README.md`](README.md), [`ARCHITECTURE.md`](ARCHITECTURE.md), [`CONTRIBUTING.md`](CONTRIBUTING.md), [`MAINTAINERS.md`](MAINTAINERS.md)) on `2026-12-30` to reflect `28` wired feature modules (adding `mesh`, `routing`, and `server-deployment`), `Go 1.27.0`, `272` `.up.sql` migrations (`213` feature + `59` shared), `41` `*.bridge.go` files (`44` files total), the `Next.js 16` / `React 19` / `Mantine 8` / `TypeScript 7` portal stack, and accurate `automated-rollback` outbox relay wiring.
- Hardened Prometheus alert stabilization window (`for: 2m`) on `CollectorDroppingSpans`, group mapping creator self-approval checks, production image digest enforcement, and strict fail-closed dependency behavior.

### Security
- Enforced coordinated vulnerability reporting via [`SECURITY.md`](SECURITY.md), CodeQL scanning ([`.github/workflows/codeql.yml`](.github/workflows/codeql.yml)), and protected `main` signature verification.
