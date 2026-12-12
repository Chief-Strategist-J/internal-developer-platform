# Integration Contract v1.1 - numbered rule list

Source: /home/btpl-lap-22/live/System-Architect/llm-obs-policies/rules/contracts/v1.0-integration-contract.md (1500 lines, read fully in 4 chunks).
Levels: every rule is MUST (or MUST NOT / MAY where stated). No SHOULD rules (Part 0.5 r1).
NW = non-waivable (Part 0.5 r3 table). W = waivable (waiver max_duration/max_renewals, architecture owner + security owner, recorded in context.yml, referenced from registry).
Severity (Part 0.5 r9): S1 = missing signature verification, leaked secret, cross-tenant data path, unprotected deletion of stateful resource (release blocked, incident); S2 = missing timeout, double-layer retries, unregistered integration, no degradation mode (merge blocked); S3 = missing dashboard label, stale runbook link, review overdue. I-152 failed compensation on money/access/provisioning is explicitly S1.
"Check" = how the contract enforces it (Part XIV) or how I verified it.

| # | Rule | Statement | NW? | Check |
|---|------|-----------|-----|-------|
| 1 | I-00 | Registry entry answers 8 design questions (class, direction, channel, criticality, data, contract, identity, exit) before code | W | registry completeness (XIV) |
| 2 | I-01 | Trust zones Z0-Z3; anti-corruption adapter inbound, egress filter outbound | W | review |
| 3 | I-02 | One owning feature per integration; one client per vendor account; CODEOWNERS + oncall; no ownerless | W | review/CODEOWNERS |
| 4 | I-19 | Zero-compromise: deny-by-default, gates blocking, two-person rule, launch checklist, break-glass, agents refuse unregistered boundary code | W | CI |
| 5 | I-19a | Every parameter declared with {value, source}; no value from memory; missing source = missing | W | `check` resolves params |
| 6 | I-03 | One adapter per boundary implementing our port; vendor types never leak | W | import boundary lint |
| 7 | I-04 | Every outbound call has timeout derived from caller deadline | NW | no-timeout lint |
| 8 | I-05 | Retried/redelivered ops idempotent | NW | adapter conformance |
| 9 | I-06 | Degradation mode declared (closed/open/stale/queue/disable) | W | registry + failure-injection |
| 10 | I-07 | Inputs from other zones schema-validated at the adapter | NW | fixture tests |
| 11 | I-08 | Contracts versioned; Part X compatibility | W | schema diff |
| 12 | I-09 | Per-workload least-privilege identity; short-lived/rotated creds; never in code/images/logs | NW | secret scan, IAM lint |
| 13 | I-10 | Trace context propagated; span per crossing | W | trace continuity test |
| 14 | I-11 | Registry entry, owner, SLO or "no SLO", alerts, runbook | W | check |
| 15 | I-12 | Boundary data classified; personal/secret only to approved destination/region | NW | review |
| 16 | I-13 | Other side's rate limits known, client-side limiter, alerts before hit | W | limiter wiring test |
| 17 | I-14 | MUST NOT retry outside permitted layers, or without backoff+jitter+budget | NW | retry-import lint |
| 18 | I-15 | Runtime kill switch per integration, no deploy | W | toggle test |
| 19 | I-16 | Boundary behaviour changes behind flag/versioned path, independently rollbackable | W | review |
| 20 | I-17 | Async (TELL) default; sync (ASK) only with registry justification | W | registry |
| 21 | I-18 | Infra changes declarative reconcile; imperative only via audited workflow | W | review |
| 22 | I-20 | Impact analysis (graph-scan) before changing capability/bridge/event | W | PR |
| 23 | I-21 | Capability conformance suites | W | CI |
| 24 | I-22 | Shadow mode for behaviour changes at a boundary; promotion criteria declared | W | review |
| 25 | I-23 | Dual-run for provider swaps | W | review |
| 26 | I-30 | Cross-package: published contract + generated client; no hand-written internal clients | W | CI |
| 27 | I-31 | Version skew N/N-1 both directions; unknown fields/enums tolerated | W | tests |
| 28 | I-32 | Consumer-driven contract tests | W | CI/deploy gate |
| 29 | I-33 | /vN versioning, Deprecation/Sunset headers, zero-usage removal | W | review |
| 30 | I-34 | Sync calls: addresses from topology, deadline propagation, bounded fan-out, pagination | W | lint |
| 31 | I-35 | Async between packages: producer owns topics, own consumer groups, schema registry, integration events only | W | review |
| 32 | I-36 | No 2PC across packages; sagas | W | review |
| 33 | I-40 | Port named for our capability; adapter named for vendor; SDK types stay inside | W | import lint |
| 34 | I-41 | Pin SDK + API version; upgrades separate PRs; changelog owner; sunset alerts | W | registry |
| 35 | I-42 | Map every vendor status/error; unknown -> `unknown` state; error kind mapping (429 throttled, 401 credential...) | W | fixture tests |
| 36 | I-43 | Deterministic idempotency key stored before call; timeout = unknown, not failed | NW | adapter conformance |
| 37 | I-44 | Client-side token bucket, throttled != breaker trip, quota/cost metrics, per-op call cap | W | limiter test |
| 38 | I-45 | Async vendor ops: webhook AND polling fallback AND reconciliation job | W | review |
| 39 | I-46 | Minimum fields, allow-list egress mapping, DPA/region, redact retained inputs | W | review |
| 40 | I-47 | Sandboxes/fakes in dev/CI; separate vendor accounts per env | W | review |
| 41 | I-48 | Exit plan recorded | W | registry |
| 42 | I-50 | Webhook pipeline: verify -> timestamp -> inbox INSERT unique(tenant,vendor,vendor_event_id) -> 2xx; worker w/ lease+fencing; DLQ+alert | W | webhook tests |
| 43 | I-51 | Signature over raw bytes, constant-time, signed timestamp tolerance, 2 active secrets, per-vendor versioned endpoint /webhooks/{vendor}/v1 isolated from user API | NW | tests: bad sig 401, stale ts rejected |
| 44 | I-52 | 2xx only after durable store; 5xx only on storage failure; unknown event types stored+acked | W | tests |
| 45 | I-53 | Fetch-before-process for money/access/provisioning events; order by state/version | W | review |
| 46 | I-54 | Inbox absorbs bursts; bounded processing concurrency; depth/age monitored | W | review |
| 47 | I-55 | Partner APIs: separate surface, own creds/scopes/quotas, audited, stable problem types | W | review |
| 48 | I-56 | Partner-supplied callback URLs: HTTPS, allow-list, block private/loopback/link-local/metadata AFTER DNS, pin address, signed callbacks, per-partner DLQ | NW | SSRF tests |
| 49 | I-60 | Declarative reconcile, level-triggered, idempotent | W | policy |
| 50 | I-61 | One writer per field; SSA field managers | NW | envtest |
| 51 | I-62 | Ownership labels/ownerRefs; finalizer rules | W | policy |
| 52 | I-63 | Waves, dry-run, one state per blast radius, deletion protection on stateful, no auto-prune | NW | policy |
| 53 | I-64 | Informer caches, backoff, eventual-consistency retries, operation IDs stored | W | review |
| 54 | I-65 | Scheduled drift detection | W | prod |
| 55 | I-66 | Explicit target cluster/account on every call; tenant isolation at control plane | W | policy |
| 56 | I-67 | DB/broker/cache clients central in src/infra with timeouts/pool limits; survive failover | W | review |
| 57 | I-70 | Data contracts for datasets consumed outside owner | W | review |
| 58 | I-71 | CDC only on outbox or via producer transformation | W | review |
| 59 | I-72 | Exports carry contracted fields only; lineage; quality checks | W | review |
| 60 | I-73 | Backfills are throttled workflows, replay-marked, not ad-hoc scripts | W | review |
| 61 | I-74 | Additive schema evolution; destructive needs new version + window | W | schema diff |
| 62 | I-75 | Retention/deletion across all copies tracked in registry; crypto-shredding | W | review |
| 63 | I-80 | Workload identity (mTLS/short-lived tokens), per-integration identity, no static shared API keys inside org | NW | IAM lint |
| 64 | I-81 | End-user identity propagated as verifiable token; no plain-header user id | NW | review |
| 65 | I-82 | Least privilege per integration declared in registry; no wildcards; periodic review | NW | IAM lint |
| 66 | I-83 | Secrets in secret manager only; owner + rotation interval + zero-downtime rotation (2 versions); access audited; scanning | NW | secret scan, registry |
| 67 | I-84 | TLS 1.2+/mTLS; egress deny-by-default w/ declared hosts; gateway for ingress; SSRF protection for data-derived URLs | W | egress policy |
| 68 | I-85 | Every state-changing crossing audited (caller, user, target, op, outcome, trace, ts) via outbox to retained append-only sink | NW | review |
| 69 | I-90 | Degradation mode declared per integration | W | registry + test |
| 70 | I-91 | Failure-mode checklist + tests for starred cases (conn refused, timeout, slow, 429, credential, duplicate) | W | failure-injection |
| 71 | I-92 | Bulkhead per dependency; queue per dependency | W | review |
| 72 | I-93 | Load shedding 503+Retry-After; consumer backpressure | W | review |
| 73 | I-94 | Deadline budgets sum <= route.deadline; retries inside budget | W | registry |
| 74 | I-95 | Bounded drain after recovery; request coalescing; rate-limited auto-recovery | W | review |
| 75 | I-100 | Expand/migrate/contract in separate releases | NW(I-102/103 only; I-100 W) | PR review |
| 76 | I-101 | Compatibility matrix by contract type | W | schema diff |
| 77 | I-102 | Readers before writers | NW | PR review |
| 78 | I-103 | Rollback safety stated; no prod `down`; irreversible vendor effects behind queue mode | NW | PR review |
| 79 | I-104 | Flags scoped, owned, expiring; kill switches separate | W | flag lint |
| 80 | I-105 | Deprecation procedure | W | review |
| 81 | I-106 | Dependency/vendor upgrades via automated PRs, one per PR | W | review |
| 82 | I-110 | Five test layers incl. port conformance | W | CI |
| 83 | I-111 | One maintained fake per port passing conformance incl. nasty cases | W | CI |
| 84 | I-112 | Recorded vendor fixtures for ACL tests | W | CI |
| 85 | I-113 | Infra tests: schema/policy/dry-run, envtest, destructive-path tests | W | CI |
| 86 | I-114 | Game days at gameday.interval | W | schedule |
| 87 | I-120 | Standard signals with labels integration/operation/outcome | W | generated dashboards |
| 88 | I-121 | SLOs measured at our adapter; burn-rate alerts | W | generated alerts |
| 89 | I-122 | "Us or them" dashboard | W | review |
| 90 | I-123 | Runbook per integration linked from alerts (docs/runbooks/{id}.md) | W | link resolves |
| 91 | I-124 | Owner/oncall/vendor contact; periodic review | W | registry |
| 92 | I-130 | Registry schema complete; code<->registry consistent | W | check |
| 93 | I-131 | Undeclared egress/secret/adapter blocked; referenced secret needs rotation interval | W | check |
| 94 | I-140 | Money = integer minor units + ISO 4217 | NW | lint |
| 95 | I-141 | UTC RFC 3339 timestamps with offset at boundaries; monotonic durations | NW | contract lint |
| 96 | I-142 | Integers possibly > 2^53 as strings in JSON | NW | contract lint |
| 97 | I-143 | ID-mapping table unique (integration, external_id) and (tenant, internal_id, integration) | NW | migration check |
| 98 | I-144 | UTF-8, NFC-normalized keys, declared case rules; signatures on raw bytes | NW | tests |
| 99 | I-145 | HTTP-200-with-error bodies mapped as errors | NW | fixture tests |
| 100 | I-146 | No cross-host redirects; drop auth on redirect | NW | adapter tests |
| 101 | I-147 | Response size cap, streaming, decompression limits, scanning | NW | adapter tests |
| 102 | I-148 | TLS cert expiry monitored | NW | prod alerts |
| 103 | I-149 | Connection max lifetime < rotation overlap | NW | check |
| 104 | I-150 | Fencing token (monotonic epoch) on every effect by lease/leader holder; stale epochs rejected | NW | workflow tests |
| 105 | I-151 | Saga total + per-step deadlines; escalation | NW | workflow tests |
| 106 | I-152 | Compensations idempotent, backoff; failure -> manual-resolution item w/ owner; S1 for money/access/provisioning | NW | workflow tests |
| 107 | I-153 | Poison message parks one key, not a partition | NW | workflow tests |
| 108 | I-154 | Consume all schema versions present in DLQ/retention | NW | consumer tests |
| 109 | I-155 | Schema caching tolerates registry outage | NW | tests |
| 110 | I-156 | Vendor creds/accounts/endpoints resolved by tenant from registry/secret store, never request input; cross-tenant test | NW | cross-tenant test |
| 111 | I-157 | Per-tenant fair-share limiter on shared vendor quota | NW | cross-tenant test |
| 112 | I-158 | Tenant ID in every idempotency/cache/inbox/external-ID/audit key | NW | cross-tenant test |
| 113 | I-159 | Schedules UTC or IANA zone, DST behaviour defined | NW | schedule lint |
| 114 | I-160 | Scheduled outbound work jittered | NW | review |
| 115 | I-161 | NTP + drift alert below smallest tolerance | NW | prod |
| 116 | I-162 | Pre-upgrade removed-API scan | NW | CI |
| 117 | I-163 | Admission webhooks: failurePolicy, timeouts, selectors, >=2 replicas, PDB | NW | policy |
| 118 | I-164 | CRD multi-version conversion HA, storage migration, round-trip tests | NW | CI |
| 119 | I-165 | Relist on 410 Gone | NW | test |
| 120 | I-166 | No large payloads in k8s objects (k8s.max_object_bytes) | NW | policy |
| 121 | I-167 | Cloud resources tagged (owner feature, tenant, operation ID, env); orphan sweeper | NW | policy |
| 122 | I-168 | Fixed egress IPs per region incl. DR when IP allow-lists exist | NW | registry |
| 123 | I-170 | Liveness checks process only; readiness only mandatory deps; never vendors | NW | probe lint |
| 124 | I-171 | Serve degraded when non-critical dep down; no startup sync call to other package; startup graph acyclic | NW | CI |
| 125 | I-172 | Control deps (flags, secret manager, KMS, DNS, schema registry) have declared outage behaviour; last-known-good max age; kill switch readable from local fallback | NW | outage tests |
| 126 | I-173 | Envelope encryption, cached DEK lifetime declared, KMS outage behaviour declared, old key versions retained | NW | review |
| 127 | I-174 | Post-restore reconciliation for has_external_state integrations | NW | game day |
| 128 | I-175 | Post-failover reconciliation (rpo/rto declared) | NW | game day |
| 129 | I-176 | DR region has own registered endpoints/creds/egress IPs/webhooks; exercised | NW | game day |
| 130 | I-177 | Tenant onboarding saga across integrations | NW | saga tests |
| 131 | I-178 | Tenant offboarding cascades with proof per integration | NW | saga tests |
| 132 | I-179 | Tenant suspension stops outbound effects, keeps inbound verification/audit/holds | NW | saga tests |
| 133 | I-180 | Events <= broker.max_message_bytes; claim-check | NW | size check |
| 134 | I-181 | Partition-count change is a migration | NW | PR block |
| 135 | I-182 | Topic ACLs by workload identity, no wildcards | NW | ACL policy |
| 136 | I-183 | SDKs/images pinned by version AND checksum, scanned, provenance | NW | lock verify |
| 137 | I-184 | No floating versions in prod builds | NW | lint |
| 138 | I-185 | Telemetry backends are registered integrations (classes, region, retention); scrub before export; export failure never blocks | NW | scrubbing tests |
| 139 | I-186 | Load test per sync integration on user path, headroom recorded | NW | release |
| 140 | I-187 | Maintenance windows in registry; degrade before window | NW | release |
| 141 | I-188 | Retained evidence for every MUST linked to release | NW | release |
| 142 | I-189 | Owner change moves registry/CODEOWNERS/oncall/secret access together | NW | CI |
| 143 | XVI.7 | Vendor/partner/LLM content is Z3: no tool execution/permission change without allow-list; legal holds checked by deletion workflows | NW (Part XVI all non-waivable) | review |

Total: 142 numbered rules (I-00..I-189 as listed) + XVI.7 unnumbered = 143. NW count: I-04,05,07,09,12,14,43,51,56,61,63,80,81,82,83,85,102,103 (18) + I-140..149 (10) + I-150..161 (12) + I-162..168 (7) + I-170..189 (20, incl. 170-187 contiguous + 188 + 189 = 20) + XVI.7 = 68 non-waivable. Note: row 75 I-100 is waivable; I-102/I-103 (rows 77-78) are NW.
Note on Part 0.5 table: it lists I-80..I-83 (not I-84) as NW identity rule; I-84 is waivable.
Procedural gates (not counted as rules): Part 0.5 r5 two-person rule, r6 blocking gates, r7 launch checklist (Appendix A.3) before prod traffic, r8 break-glass; Appendix A.1-A.4 checklists.
