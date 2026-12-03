# Modular CI/CD & Path-Filtered Isolation — Architectural Specification

*Standard for decoupled, blast-radius-isolated continuous integration and continuous delivery in modular internal developer platforms.*

---

## 1. What Is This?

**Modular Path-Filtered CI/CD** is an engineering discipline where:

1. **Failure Domains Are Physically Isolated**: The repository is partitioned into modular features and shared chassis layers (`src/features/<feature>/`, `src/shared/`, `src/infra/`).
2. **Pipelines Trigger Strictly on Differential Blast Radius**: A Git commit triggers **only** the CI pipelines of the exact modules modified in its changeset (`git diff --name-only`). Pushing code to `src/features/self-service-provisioning/` **never** triggers the test suites of `service-catalog`, `gitops-reconciliation`, or unrelated features.
3. **Multi-Layered Gates Enforce Invariants Before Merge**: Every active pipeline executes deterministic, tiered validation: static analysis, strict typechecking, table-driven unit tests with race detection (`-race`), database migration idempotency, and declarative manifest compilation (`kustomize build`).
4. **Platform Core Runs on Shared Drift**: A global platform integration gate executes **only** when shared kernels, shared chassis adapters, infrastructure manifests, or root dependency locks (`go.mod`, `go.sum`) change.

### What It Is NOT:
- **Not a Monolithic "Run Everything" CI**: Monolithic CI suites that test 100% of the repository on every single commit produce queue starvation, flake amplification, and massive developer friction.
- **Not Naive Path Wildcards**: Blind `paths: ['**']` or un-anchored patterns destroy isolation. Path filters must be bounded, anchored, and explicitly documented.
- **Not Merely Syntax Linting**: True CI gates verify architectural negative invariants (e.g. zero mid-function comments, 1 file per adapter, Result envelope returns).

---

## 2. Why? — From First Principles

### 2.1 The Core Problem: Monolithic CI Blast Radius Amplification
In traditional monorepos without path isolation:
- A documentation fix or minor tweak in Feature A triggers test suites across Features B, C, and D.
- If Feature C has a flaky integration test, network timeout, or transient cloud mock failure, Feature A's PR is blocked despite having zero dependency on Feature C.
- CI runner queues saturate, developer feedback loops stretch from 2 minutes to 45 minutes, and developers resort to bypassing CI gates (`--no-verify` or manual merge overrides).

### 2.2 First-Principles Fix: Differential Evaluation & Orthogonality
Mathematically, if Feature $A$ and Feature $B$ are orthogonal:
$$\frac{\partial B}{\partial A} = 0$$

Therefore, the verification of Feature $A$ under change set $\Delta A$ requires zero re-verification of Feature $B$:
$$Verify(\text{Repository} \mid \Delta A) \equiv Verify(A \mid \Delta A)$$

Only when the change set touches shared foundations $S$ (where $\frac{\partial A}{\partial S} \neq 0$ and $\frac{\partial B}{\partial S} \neq 0$) does the verification expand to the full integration surface:
$$\Delta S \neq \emptyset \implies Verify(\text{Repository} \mid \Delta S) \equiv \bigcup_{i} Verify(Feature_i) \cup Verify(Platform)$$

---

## 3. Core Architecture — Decision Trees & Matrix Topology

### 3.1 Trigger Decision Tree
```
Commit Pushed to Branch
│
├── Touches ONLY `src/features/<X>/**`?
│   └── YES: Trigger ONLY `ci-<X>.yml` (Run unit, domain rules, and feature tests in < 2m)
│
├── Touches `deploy/k8s/base/apps/<X>*` or feature-specific configs?
│   └── YES: Trigger `ci-<X>.yml` with manifest validation
│
├── Touches `src/shared/**`, `src/infra/**`, `contracts/**`, or `go.mod`?
│   └── YES: Trigger `ci-platform-main.yml` (Comprehensive full-platform test & build gate)
│
└── Touches documentation only (`docs/**`, `*.md`)?
    └── YES: Zero code CI triggered (Optional: doc link & markdown linter only)
```

### 3.2 The "All Workflows Triggered" Trap (Why Initial Setups Fail)
When introducing per-feature CI workflows into a repository, developers often ask:
> *"Why did all 11 CI workflows run simultaneously when I only pushed one commit?"*

There are two concrete reasons in GitHub Actions:
1. **The Workflow File Self-Trigger Trap**: If each workflow file declares its own path in its trigger:
   ```yaml
   paths:
     - 'src/features/self-service-provisioning/**'
     - '.github/workflows/ci-self-service-provisioning.yml'
   ```
   When you commit all workflow files in a single batch, the Git diff touches **every single workflow file**. Consequently, GitHub Actions correctly matches the path filter for every workflow and executes all of them. Once that initial batch commit is merged, subsequent commits only trigger the single workflow whose files were modified.
2. **Missing `paths` on the Main Integration Gate**: If your root platform workflow (`ci-platform-main.yml`) omits the `paths:` block, GitHub Actions defaults to triggering on **every push to any file** in the repository.

---

## 4. What Must Be Checked in Every CI Layer (The 7 Inspection Gates)

Every feature pipeline and platform gate must enforce these 7 deterministic inspection layers:

```
┌────────────────────────────────────────────────────────┐
│ 1. Static Analysis & Compilation (go vet, lint, fmt)  │
├────────────────────────────────────────────────────────┤
│ 2. Schema Locks & Contract Integrity (OpenAPI, CRDs)   │
├────────────────────────────────────────────────────────┤
│ 3. Type Safety & Result Envelope Verification          │
├────────────────────────────────────────────────────────┤
│ 4. Unit & Table-Driven Tests with Race Detection (-race)│
├────────────────────────────────────────────────────────┤
│ 5. Database Migration Idempotency & Checksums          │
├────────────────────────────────────────────────────────┤
│ 6. Declarative Manifest Compilation (kustomize build)  │
├────────────────────────────────────────────────────────┤
│ 7. Live REST Integration & Idempotency Replay (curl)   │
└────────────────────────────────────────────────────────┘
```

### Layer 1: Static Analysis & Compilation
- **Requirement**: Zero compiler warnings, zero unused variables, zero shadowing bugs.
- **Commands**:
  ```bash
  go vet ./src/features/<feature>/...
  golangci-lint run --timeout=5m ./src/features/<feature>/...
  ```
- **Failure Condition**: Any unhandled error, dead code branch, or struct tag mismatch.

### Layer 2: Schema Locks & Contract Integrity
- **Requirement**: DTOs and client interfaces must exactly match the source of truth contracts (`contracts/openapi/`, Protobuf specifications).
- **Validation**: Verify that running code generation produces zero Git diff:
  ```bash
  oapi-codegen -generate types,client -package contracts contracts/openapi/v1.yaml > /tmp/check.go
  diff -u contracts/openapi_models.go /tmp/check.go
  ```
- **Failure Condition**: Uncommitted model drift between API contract and Go types.

### Layer 3: Type Safety & Negative Invariants
- **Requirement**: Enforce strict architectural mandates:
  - **Zero untyped containers**: Prohibit `interface{}`, `any`, unchecked maps, and raw JSON strings in domain layers.
  - **Zero mid-function comments**: AST inspection verifies that comments reside exclusively in top-of-file docblocks.
  - **Zero direct panics**: All methods return strongly typed `Result[T, error]`.
- **Validation**: Ast-grep or custom linter rule in CI.

### Layer 4: Unit & Table-Driven Tests with Race Detection
- **Requirement**: Execute all domain rules, state machines, and workflows under the Go race detector (`-race`) with strict execution deadlines.
- **Commands**:
  ```bash
  go test -v -race -timeout 120s ./src/features/<feature>/...
  ```
- **Standards**:
  - Test suites must be 100% deterministic (no `time.Sleep`, no reliance on wall-clock order).
  - Use table-driven matrices covering both positive happy paths and adversarial inputs.

### Layer 5: Database Migration Idempotency & Schema Locks
- **Requirement**: All SQL migrations must be reversible, idempotent, schema-qualified, and protected by checksums.
- **Commands**:
  ```bash
  # Verify up and down migrations execute cleanly
  migrate -path database/migrations -database "$DATABASE_URL" up
  migrate -path database/migrations -database "$DATABASE_URL" down 1
  migrate -path database/migrations -database "$DATABASE_URL" up
  ```
- **Invariants**:
  - All tables must include Row-Level Security (`ALTER TABLE ... ENABLE ROW LEVEL SECURITY`) and tenant isolation policies.
  - Primary keys must follow public ID format constraints (e.g. `^sspi_[0-9a-f]{26}$`).

### Layer 6: Declarative Infrastructure & Manifest Compilation
- **Requirement**: All Kubernetes manifests must compile cleanly via Kustomize without missing resources, broken secret references, or schema errors.
- **Commands**:
  ```bash
  kubectl kustomize deploy/k8s/base/observability > /dev/null
  kubectl kustomize deploy/k8s/base/apps > /dev/null
  kubectl kustomize deploy/k8s/overlays/dev > /dev/null
  ```
- **Invariants**:
  - Prometheus alerting rules must compile as valid rule groups.
  - Grafana dashboard JSON models must parse with valid schema versions and panel targets.

### Layer 7: Live REST Integration & Idempotency Replay
- **Requirement**: Verification cannot rely on internal function call bypasses or throwaway test scripts. It must execute via the official HTTP REST API.
- **Commands**:
  ```bash
  bash scripts/test/test.curl-api.sh
  bash scripts/test/test.sweeper.sh
  ```
- **Standards**:
  - Verify deterministic response replay on duplicate `Idempotency-Key` headers (EC-02).
  - Verify `409 Conflict` on concurrent duplicate reservations (EC-03).
  - Verify OTel spans and Prometheus metric increments.

---

## 5. Reference Implementation: Production GitHub Actions Workflows

### 5.1 Isolated Feature Pipeline (`ci-self-service-provisioning.yml`)
```yaml
name: CI — Self-Service Provisioning

on:
  push:
    branches: [main]
    paths:
      - 'src/features/self-service-provisioning/**'
      - 'deploy/k8s/base/apps/sweeper-cronjob.yaml'
      - 'deploy/k8s/base/observability/prometheus/**'
      - 'deploy/k8s/base/observability/grafana/**'
      - 'scripts/test/test.sweeper.sh'
      - '.github/workflows/ci-self-service-provisioning.yml'
  pull_request:
    branches: [main]
    paths:
      - 'src/features/self-service-provisioning/**'
      - 'deploy/k8s/base/apps/sweeper-cronjob.yaml'
      - 'deploy/k8s/base/observability/prometheus/**'
      - 'deploy/k8s/base/observability/grafana/**'
      - 'scripts/test/test.sweeper.sh'
      - '.github/workflows/ci-self-service-provisioning.yml'

concurrency:
  group: ssp-${{ github.ref }}
  cancel-in-progress: true

jobs:
  test:
    name: SSP Unit & Manifest Verification
    runs-on: ubuntu-latest
    steps:
      - name: Checkout Code
        uses: actions/checkout@v4

      - name: Setup Go 1.22
        uses: actions/setup-go@v5
        with:
          go-version: '1.22'
          cache: true

      - name: Go Vet
        run: go vet ./src/features/self-service-provisioning/...

      - name: Run Feature Tests with Race Detector
        run: go test -v -race -timeout 120s ./src/features/self-service-provisioning/...

      - name: Validate Kubernetes Manifests
        run: |
          kubectl kustomize deploy/k8s/base/observability > /dev/null
          kubectl kustomize deploy/k8s/base/apps > /dev/null
          kubectl kustomize deploy/k8s/overlays/dev > /dev/null
```

### 5.2 Shared Platform Integration Gate (`ci-platform-main.yml`)
```yaml
name: CI — Platform Comprehensive Integration Gate

on:
  push:
    branches: [main]
    paths:
      - 'src/shared/**'
      - 'src/infra/**'
      - 'src/app/**'
      - 'src/main.go'
      - 'contracts/**'
      - 'deploy/k8s/**'
      - 'scripts/**'
      - 'go.mod'
      - 'go.sum'
      - '.github/workflows/ci-platform-main.yml'
  pull_request:
    branches: [main]
    paths:
      - 'src/shared/**'
      - 'src/infra/**'
      - 'src/app/**'
      - 'src/main.go'
      - 'contracts/**'
      - 'deploy/k8s/**'
      - 'scripts/**'
      - 'go.mod'
      - 'go.sum'
      - '.github/workflows/ci-platform-main.yml'

concurrency:
  group: platform-main-${{ github.ref }}
  cancel-in-progress: true

jobs:
  comprehensive-gate:
    name: Full Test Suite & Manifest Verification
    runs-on: ubuntu-latest
    steps:
      - name: Checkout Code
        uses: actions/checkout@v4

      - name: Setup Go 1.22
        uses: actions/setup-go@v5
        with:
          go-version: '1.22'
          cache: true

      - name: Verify Dependencies
        run: go mod verify

      - name: Full Repository Test Suite
        run: go test -v -race -timeout 300s ./...

      - name: Validate All Kubernetes Overlays
        run: |
          kubectl kustomize deploy/k8s/base/observability > /dev/null
          kubectl kustomize deploy/k8s/base/apps > /dev/null
          kubectl kustomize deploy/k8s/overlays/dev > /dev/null
```

---

## 6. How to Replicate, Debug, and Audit Locally

Before pushing code to Git, replicate CI behavior locally using this exact audit protocol:

### Step 1: Evaluate Exact Path Triggers
Check which workflow paths are touched by your current branch:
```bash
# Compare working branch against main
git diff --name-only origin/main...HEAD
```
- If output contains only `src/features/self-service-provisioning/...`, verify that **only** `ci-self-service-provisioning.yml` triggers.
- If output contains `src/infra/...` or `go.mod`, expect `ci-platform-main.yml` to trigger.

### Step 2: Local Pre-Commit Validation Gate
Execute the local test suite corresponding to your feature:
```bash
# 1. Static check
go vet ./src/features/<feature>/...

# 2. Race-detected unit tests
go test -v -race -timeout 120s ./src/features/<feature>/...

# 3. Kustomize compilation check
kubectl kustomize deploy/k8s/overlays/dev > /dev/null
```

### Step 3: Run Live Curl Verification
For integration features, execute the official API test script:
```bash
bash scripts/test/test.curl-api.sh
```

---

## 7. Production Verification Checklist

Before marking any CI/CD pipeline as complete:

- [ ] Every feature directory under `src/features/` has a dedicated `ci-<feature>.yml`.
- [ ] Each feature workflow defines explicit `paths:` restricted to its own directory and direct dependencies.
- [ ] Concurrency controls (`cancel-in-progress: true`) are configured to prevent stale build queue pileup.
- [ ] The global integration workflow (`ci-platform-main.yml`) is anchored to shared directories and does not trigger on feature-only edits.
- [ ] All tests run with the race detector enabled (`-race`).
- [ ] Kubernetes manifests are compiled and validated on every PR touching infrastructure.
- [ ] Live execution runs have been verified via GitHub CLI (`gh run list`).
