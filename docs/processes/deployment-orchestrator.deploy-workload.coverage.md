# Coverage Report: `deployment-orchestrator.deploy-workload` (`O-71`)

Generated contract & policy completeness coverage for `deployment-orchestrator.deploy-workload@v1`.

## 1. Step Contract Coverage

| Step ID | Contract | Side Effect | Compensation | Lookup | M-04 Chain | Expectation |
|---|---|---|---|---|---|---|
| `verify-identity` | `deployment-orchestrator.verify-identity@v1` | `none` | `not-needed` | `none` | Yes | Yes |
| `assess-image` | `deployment-orchestrator.assess-image@v1` | `none` | `not-needed` | `none` | Yes | Yes |
| `check-policy` | `deployment-orchestrator.check-policy@v1` | `none` | `not-needed` | `none` | Yes | Yes |
| `evaluate-predeploy` | `deployment-orchestrator.evaluate-predeploy@v1` | `none` | `not-needed` | `none` | Yes | Yes |
| `provision-workload` | `deployment-orchestrator.provision-workload@v1` | `external` | `compensate-workload@v1` | `lookup-workload@v1` | Yes | Yes |
| `evaluate-postdeploy` | `deployment-orchestrator.evaluate-postdeploy@v1` | `none` | `not-needed` | `none` | Yes | Yes |
| `record-outcome` | `deployment-orchestrator.record-outcome@v1` | `internal` | `forward-only` | `none` | Yes | Yes |

## 2. Failure Policy Completeness (`O-62`, `H-31`)

Declared policy matrix. Not every action is implemented yet: `pause` for `credential` is declared only; the workflow currently maps a pre-deploy `credential` outcome to `failed` and finalizes the process (no resumable paused instance). Treat the other retry/escalate entries as declared policy, not verified runtime behavior.

| Failure Class | `predeploy-gates` | `provision-workload` | `postdeploy-governance` | `record-outcome` |
|---|---|---|---|---|
| `rejected` | `fail` (`rejected`) | `compensate` -> `rejected` | `fail` | `fail` |
| `invalid` | `fail` | `compensate` -> `fail` | `fail` | `fail` |
| `credential` | `pause` | `pause` | `pause` | `pause` |
| `transient` (`attemptsExhausted`) | `retry` -> `fail` | `retry` -> `compensate` | `retry` -> `skip` (advisory) | `retry` -> `escalate` |
| `throttled` | `waitAndRetry` | `waitAndRetry` | `waitAndRetry` | `waitAndRetry` |
| `conflict` | `retry` -> `escalate` | `retry` -> `escalate` | `retry` | `retry` |
| `unknown` | `escalate` | `resolve` (`lookup-workload`) | `skip` | `escalate` |
| `notFound` | `escalate` | `escalate` | `skip` | `escalate` |
| `deadline` | `fail` | `compensate` -> `fail` | `fail` | `escalate` |
| `lost` | `retry` | `retry` | `retry` | `retry` |
| `cancelled` | `fail` (`cancelled`) | `compensate` -> `cancelled` | `fail` | `escalate` |

## 3. Critical Path Budget (`H-42`)
- `process.deadline`: `600s` (`10m`)
- Critical path: `predeploy-gates (60s)` + `provision-workload (60s)` + `evaluate-postdeploy (60s)` + `record-outcome (60s)` = `240s <= 600s`.
- Amplification factor: `3 (adapter) * 3 (engine) = 9 <= retry.amplification_cap (9)`.
