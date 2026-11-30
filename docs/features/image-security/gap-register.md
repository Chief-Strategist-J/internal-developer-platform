# Image Security — Contract Adoption & Gap Register (v1.0)

| Area / ID | Item | Status | Evidence / Gap |
| --- | --- | --- | --- |
| T-01 / T-02 / T-04 | Feature architecture, import boundary, no inline comments | **Have** | `TestImageSecurityArchitecture_NoInlineCommentsOrCrossFeatureImports` + `scripts/check/check-image-security.sh` |
| T-08 / T-09 | Forced RLS (`DC-72`), no `CASCADE` on critical tables (`DC-18`), immutability trigger (`DC-21`) | **Have** | `20261130163000_upgrade_image_security_v2.up.sql` + `scripts/check/check-image-security.sh` |
| T-15 | Per-transaction `app.current_tenant` RLS | **Have** | `image-security.postgres.repository.adapter.go` + `TestImageSecurityPostgres_LiveSchemaAndRLS` |
| T-22 / T-24 | `integrations.yml` registry + `M-xx` formulas + `source:` | **Have** | `integrations.yml` (`image-security-*`) + `scripts/check/check-image-security.sh` |
| T-25 | `FLOW_CHECK_*` integrity queries | **Partial** | Queries defined in `image-security.sql.queries.go`; cron scheduler pending |
| N-01..N-22 | Live Prometheus measurement records (`T-23`) | **Missing** | Pending live cluster telemetry collection |
| D-01..D-10 | Stored game-day / restore / failover drill artifacts | **Partial** | Automated §10 game-day unit/REST tests exist; live cluster game-day artifacts pending |
| A-10 / O-03 | Critical table classification & owners (`context.yml → entities:`) | **Have** | `src/features/image-security/context.yml` |
