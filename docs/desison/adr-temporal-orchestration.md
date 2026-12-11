# ADR: Adoption of Temporal as the Platform Durable Execution Engine

Date: 2026-12-11
Status: ACCEPTED
Owner: @platform-core
Deciders: @platform-core, @platform-security
Governs:
- `v1.0-contract-harmonization-contract.md` (`H-06`, `H-20`, `H-22`, `H-40`, `H-50`, `H-62`, `H-74`, `H-77`, `H-81`, `H-100`, `H-110`)
- `v1.0-orchestration-contract.md` (`O-00`, `O-04`, `O-97`, `O-98`, `O-99`, `OQ-01`..`OQ-33`)

---

## 1. Decision

Adopt **Temporal (`go.temporal.io/sdk` v1.53.0)** as the single platform durable execution engine (`O-00`, `O-97`, closing `OQ-01`).

- Production deployments connect to a self-hosted or managed Temporal cluster configured via `temporal.host_port` and `temporal.namespace` in `config/default.yaml`.
- In DB-less / server-less unit and integration environments (`temporal.host_port == ""`), `src/infra/orchestration/orchestration.engine-client.go` executes real Temporal workflows and activities through `go.temporal.io/sdk/testsuite` (`TestWorkflowEnvironment`) so deterministic replay, signal/query handlers, timers, parallel branches, and compensation logic are always exercised against the Temporal SDK.
- Process definitions are code-defined workflows (`OQ-07`) placed strictly in `src/features/<owner>/internal/orchestration/<owner>.<process>.process.go` (Role 20, `H-22`, `H-75`) so `domain/` and `service/` never import `go.temporal.io/sdk`.
- Step handlers are pure Go handlers in `src/features/<provider>/api/steps/v<n>/<provider>.steps.handler.go` (Role 02s, `H-71`) wrapped with the M-04 step task middleware chain (`src/infra/middleware/step_chain.middleware.go`) and registered as Temporal activities via `src/app/step_bindings.go` (`H-102`) and `src/infra/orchestration/orchestration.workers.go`.

---

## 2. Concept Mapping (Temporal SDK <-> Orchestration Contract v1.1)

| Orchestration Contract Concept | Temporal Concept / SDK Primitive | Platform Realization |
|---|---|---|
| Process / Process Instance (`O-00`, `O-21`) | `Workflow` (`workflow.Context`) & Execution | `internal/orchestration/<owner>.<process>.process.go` + `InstanceRef` |
| Step / Step Handler (`O-20`, `H-71`) | `Activity` & `ActivityOptions` | Registered via `step_bindings.go`; executed through M-04 chain |
| Priority Task Queues (`O-33`, `O-42`) | `TaskQueue` (`critical`, `normal`, `background`) | `WorkerManager` lifecycles in `orchestration.workers.go` |
| Signal (`O-22`, `H-100`, `H-103`) | `workflow.GetSignalChannel` / `SignalWorkflow` | `ProcessControl.Signal` (cancel, pause, resume, manual.resolved) |
| Query (`O-22`, `H-100`, `H-105`) | `workflow.SetQueryHandler` / `QueryWorkflow` | `ProcessControl.Query("status")` returning `InstanceStatus` |
| Gate Timer (`O-32`, `O-45`) | `workflow.NewTimer` / `workflow.AwaitWithTimeout` | Deterministic engine time (`workflow.Now`) |
| History Bound (`O-53`, `OC-57`) | `workflow.NewContinueAsNewError` | Triggered when `workflow.GetInfo(ctx).GetCurrentHistoryLength()` nears threshold |
| Deterministic Versioning (`O-90`, `O-91`) | `workflow.GetVersion` | Pinned change IDs per definition revision; verified via `worker.NewWorkflowReplayer` |
| Business Key Uniqueness (`OC-01`) | `WorkflowID` + `WorkflowIDReusePolicy` | `WorkflowID = <tenant>:<process>:<business_key>`; `WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE` for reject, `Start` lookup for join |
| Outcome Event Ownership (`H-50`) | Terminal `record-outcome` Activity | Runs `<owner>.record-outcome@v1` in owner's DB transaction (`process_outcome` + `outbox`); Temporal never writes any feature outbox |

---

## 3. Organization & Process Parameter Decisions (`O-04`, `H-06`)

Every numeric threshold, timeout, concurrency cap, and SLO below is recorded as a `decision` source for `integration-policy.yml` and `integrations.yml`:

| Parameter Key | Decided Value | Rationale |
|---|---|---|
| `retry.max_attempts_cap` | `3` | Harmonizes Structure R-01 ceiling (max 3 attempts per layer) |
| `retry.budget_ratio_cap` | `0.10` | Limits retry amplification to 10% (`1 + rho <= 1.10`, Appendix G.17) |
| `retry.amplification_cap` | `9` | Bounds worst-case `adapter_attempts (3) * engine_dispatches (3) <= 9` (`H-40`) |
| `ask.max_depth` | `2` | Prevents synchronous fan-in cascades (`X-06`, `H-12`) |
| `event.dual_publish_min_releases` | `2` | Minimum overlapping releases for breaking event schema migration (`X-07`) |
| `event.dual_publish_min_days` | `"30d"` | Minimum calendar window for breaking event schema migration (`X-07`) |
| `process.deadline` | `"10m"` | End-to-end ceiling covering pre-deploy gates, K8s rollout, and post-deploy checks (`H-42`) |
| `process.stuck_threshold` | `"5m"` | Half of `process.deadline`; alerts on stalled step/gate progress (`OC-54`) |
| `process.max_attempts_total` | `25` | Caps cumulative attempts across all steps before parking instance (`OC-55`) |
| `process.retention` | `"30d"` | Matches `step_results` retention window (`H-53`, `O-84`) |
| `process.start_rate` | `60` | Admitted process starts per tenant per minute (`OC-07`) |
| `step.deadline` | `"60s"` | Covers 3 adapter attempts x 15s request timeout + backoff (`H-40`, G.19) |
| `step.min_remaining` | `"5s"` | Minimum remaining budget before dispatching a new step (`OC-17`) |
| `step.heartbeat_interval` | `"10s"` | Heartbeat cadence for long-running workload steps (`O-20`) |
| `fanout.max_concurrency` | `10` | Bounded parallel step/item fan-out per instance (`O-41`) |
| `fanout.chunk_size` | `50` | Checkpoint chunk size preventing Temporal history bloat (`O-41`) |
| `queue.max_concurrency.critical` | `32` | Reserved worker slots for `critical` priority processes (`O-33`) |
| `queue.max_concurrency.normal` | `16` | Worker slots for `normal` priority processes (`O-33`) |
| `queue.max_concurrency.background` | `8` | Worker slots for `background` priority processes (`O-33`) |
| `tenant.fair_share` | `0.25` | Max 25% of class worker slots per tenant under contention (`I-157`, `O-33`) |
| `lock.lease_ttl` | `"30s"` | Distributed lock lease TTL for serialized resource keys (`O-34`) |
| `lock.renew_interval` | `"10s"` | One-third of `lock.lease_ttl` (`O-34`) |
| `priority.aging_interval` | `"60s"` | Interval at which waiting tasks gain priority boost (`OC-16`) |
| `gate.timeout.approval` | `"24h"` | Maximum wait for human approval gates (`O-32`) |
| `gate.timeout.signal` | `"1h"` | Maximum wait for external signal gates (`O-32`) |
| `gate.timeout.condition` | `"15m"` | Maximum wait for asynchronous step callback/poll condition gates (`H-103`) |
| `manual.response_deadline` | `"4h"` | SLA for operator resolution of escalated manual items (`O-54`) |
| `polling.interval` | `"15s"` | Fallback lookup interval for asynchronous condition gates (`H-103`) |
| `compensation.retry.max_attempts` | `3` | Maximum engine compensation retries before raising S1 manual item (`O-66`) |
| `compensation.retry.backoff` | `"2s"` | Initial exponential backoff between compensation retries (`OC-46`) |
| `shadow.promotion_criteria` | `"error_rate_delta<=0.001,p99_ratio<=1.10,min_samples>=1000"` | Thresholds for promoting shadowed workflow versions (`O-94`) |
| `slo.success` | `0.999` | Target process completion SLO (`O-21`) |
| `slo.latency` | `"15s"` | Target p95 process execution latency (`O-21`) |

---

## 4. Isolation & Security Guarantees

- **Zero cross-feature imports (`H-13a`):** Workflow definitions reference step contracts by string name (`deployment-orchestrator.<step>@v1`); `src/app/step_bindings.go` wires handlers.
- **No Temporal outbox writes (`H-50`):** `deployment-orchestrator.record-outcome@v1` executes inside `deployment_orchestrator`'s own PostgreSQL transaction to persist `process_outcome` and `outbox`.
- **On-behalf-of claims (`H-110`):** User tokens never enter Temporal workflow histories; tasks carry narrowed `OnBehalfOfClaim` metadata validated by M-04.
- **Replay & Determinism (`O-91`):** All branching reads `rules` pure functions + `workflow.Now(ctx)` + `workflow.SideEffect`/`workflow.GetVersion`.
