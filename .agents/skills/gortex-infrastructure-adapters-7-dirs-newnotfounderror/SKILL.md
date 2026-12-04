---
name: gortex-infrastructure-adapters-7-dirs-newnotfounderror
description: "Work in the infrastructure/adapters +7 dirs · NewNotFoundError area — 310 symbols across 10 files (74% cohesion)"
---

# infrastructure/adapters +7 dirs · NewNotFoundError

310 symbols | 10 files | 74% cohesion

## When to Use

Use this skill when working on files in:
- `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/ports/disaster-recovery.repository.port.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.secret.adapter.go`
- `src/features/image-security/internal/contracts/image-security.types.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go`
- `src/shared/errors/application.error.go`

## Key Files

| File | Symbols |
|------|---------|
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go` | PublicID, DrillRunID, CreatedAt, CreatedAt, Justification, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go` | tenantID, copyRecord, ctx, planID, plan, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go` | id, ctx, op, failoverOps, SaveDrillRun, ... |
| `src/features/disaster-recovery/internal/infrastructure/ports/disaster-recovery.repository.port.go` | DRPlanStorePort |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go` | ctx, VerifyExistingProject, projectID |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.secret.adapter.go` | tracer, mech, GetSecretMechanismConfig, span, cfg, ... |
| `src/features/image-security/internal/contracts/image-security.types.go` | Format, SBOMAttestation, GeneratedAt, Signature, PackageCount, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go` | GetSBOMAttestation, filter, digest, err, list, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go` | ctx, GetSBOMAttestation, exists, digest, sbom |
| `src/shared/errors/application.error.go` | message, NewNotFoundError |

## Connected Communities

- **clients/cloudresource +25 dirs** (4 cross-edges)
- **app/bridges +42 dirs** (3 cross-edges)
- **. +12 dirs** (3 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (2 cross-edges)
- **features/gitops-reconciliation · EvaluateSecretInGitOpsPath** (1 cross-edges)
- **gitops-reconciliation/tests +49 dirs** (1 cross-edges)
- **app/bridges +24 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-476")
explore(operation:"context", task:"understand infrastructure/adapters +7 dirs · NewNotFoundError", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
