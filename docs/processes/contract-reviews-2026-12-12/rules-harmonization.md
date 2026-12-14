# Harmonization Contract v1.0 - rule list (read fully, lines 1-2820)
NW = non-waivable (H-03 list: Structure 0.4 data rules+G-01, Integration 0.5r3, Orchestration 0.4, H-01,H-05,H-13,H-30,H-40,H-50,H-81; Integration amendment adds H-110,H-112,H-113). All H- are MUST. Severity mapping used by this review: S1 = NW or level-1/2 (security/isolation); S2 = other MUST; S3 = MAY/hygiene.

H-00 load order/supremacy; contract set pinned (.package-meta.yaml contract_set) - check: file
H-01 (NW) one precedence order; stop-and-ask on same-level conflict - REVIEW
H-02 no SHOULD in I-/O-/H- text - n/a to features
H-03 waivers only in context.yml `waivers:` records (id <feature>-W<nnn>, rule, reason, owner, approvers, granted, expires<=policy.waiver.max_duration, renewals, tracking); non-waivable never waived - check context.yml
H-04 every rule has AUTO/REVIEW enforcement - contract-level
H-05 (NW) rule IDs unique, prefix scheme (OT- for tracing, OC- checks) - contract-level
H-06 every number is a parameter {value, source in vendor_doc|regulation|measured|decision}; org values integration-policy.yml, package values .package-meta.yaml thresholds & integrations.yml; no literal in code/rules - check code constants/config
H-07 `<name>` placeholders; references resolve - docs
H-08 normative text language-agnostic (contract-level; docs of features only informative)
H-10 five channels TELL/SHARE/ASK/STEP/RECONCILE; declared in context.yml events.produces/consumes, projections, asks(with reason), processes
H-11 channel decision flow (TELL default)
H-12 STEP not ASK hop; no ASK inside process/rule
H-13 (NW, level 2) isolation: a no import of other features (tests incl); b process def imports only kernel; c share only published contracts; d step handler calls only own service; e delete-feature breaks only src/app; f no cross-schema DB grants
H-20 Workflow<Ctx> only single feature; cross-feature/deadline/wait/compensate = Process (role 20)
H-21 sagas are Processes
H-22 process def at orchestration/<owner>.<process>.process; rules role 07; diagram generated/
H-23 recurring work: lifecycle in-feature, Process if cross-feature/operable
H-24 complex logic placement (routing in owner rules, truth in provider)
H-30 (NW) one kernel PortError, nine kinds: not_found conflict unavailable throttled unknown credential invalid rejected internal; retryable derived; cause never crosses boundary
H-31 (NW) kind->HTTP/gRPC/retry mapping table; vendor 400=invalid, business decline=rejected
H-32 adapters map every vendor status; services tag domain errors with one kind; handlers use table
H-33 vocabulary changes are majors
H-40 (NW) retries only in adapters (same key, max_attempts<=cap, within deadline) and engine; never in service/handler/step handler/bridge/client/process def/rule/middleware; amplification cap
H-41 one retry budget per provider shared by layers
H-42 nested deadlines process>step>task>operation>adapter>attempt
H-50 (NW) engine never writes outbox; outcome step in owner feature writes outcome + outbox in one UnitOfWork
H-51 event naming <owner>.<process>.<outcome>.v<n>; schemas in contracts/asyncapi/<owner>/v<n>/ and context.yml events.produces
H-52 every produced event declares visibility internal|integration, schema, retention in context.yml
H-53 three inbox tables: <feature>.processed_events (event_id), webhook_inbox, step_results; retention > redelivery window
H-54 ordering/versions: don't order by event arrival; aggregate versions
H-60 ingress chain M-01..M-04 declared per route in context.yml ingress.*; omissions per route never package-wide; `.package-meta.yaml middleware_omissions` removed; security middleware never omissible
H-61 M-03 webhook chain order (recover, trace, deadline, limits, per-vendor rate limit, signature on raw body, timestamp, tenant, inbox store, access audit)
H-62 M-04 step task chain
H-63 startup verify asserts chain order; per-failure-row tests
H-70 step contracts at contracts/steps/<provider>/v<n>/<step>.step.yaml with fields
H-71 step handler role 02s at api/steps/v<n>/<feature>.steps.handler, thin
H-72 consumer expectations files
H-73 fragments are data contracts
H-74a compatibility table for step/process/fragment contracts
H-74 package tree/paths (contracts/, docs/runbooks, docs/exit, src/infra/orchestration, src/app/step-bindings, tests/kernel/...)
H-75 closed file set roles: 02 handler api/<protocol>/v<n>/<feature>.<protocol>.handler, 02w, 02s, 15 module, 19 generated, 20 process
H-76 orchestrating feature owns outcome entity; processes-owned size signal
H-76a migrations <yyyymmddhhmmss>_<desc>.up/.down; required tables: outbox+processed_events (events), operation_ledger (effectful vendor/other-package calls), external_id_map, webhook_inbox, step_results, process_outcome
H-77 orchestration-worker process role when subsystems.orchestration
H-78 test tiers tests/<feature>.<tier>.test: architecture(always), rules, machine, workflow, schema, port-conformance, integration, events-handler (dup+out-of-order), failure-injection, webhook, tenant-isolation, step-conformance, process
H-79 Module interface adds steps(), processes(); context.yml gains steps/processes/ingress; context.yml vs integrations.yml agree (XC-05)
H-80 one record per kind of progress: operation_ledger row (state requested/pending_confirmation/confirmed/failed/reversed, idempotency key, params digest, external ref) written in UnitOfWork BEFORE each effectful vendor call
H-81 (NW) one idempotency key template (<tenant>:<feature>:<operation-id> for request path; vendor call <parent>:v:<integration>:<ordinal>); no PII; no ':' in parts; bound to params digest; reused key w/ different params = invalid (422 IDEMPOTENCY_KEY_REUSED)
H-82 bridges thin, dual-run via resilience decorator
H-83 readiness probes check only declared critical_for_readiness deps (own DB, broker for workers); never vendors/other packages/optional deps
H-84 kernel types only; conformance suites under tests/kernel/capabilities/<c>/conformance; capability file <capability>.contract
H-85 audit records: access (middleware->platform.access_audit buffer), state-changing boundary crossing via feature outbox event <feature>.audit.<verb_past>.v<n> visibility integration, operator actions
H-86 vendor clients import only by owning feature; generated clients types only
H-100 ProcessControl injected via module; start only owned processes
H-101 triggers declared
H-102 step bindings local/remote
H-103 async completion w/ lookup and gate timeout
H-104 kill switches/degradation modes per integration compatible w/ step side effect; fail-closed -> unavailable attemptsExhausted reason disabled
H-105 user status served by owner feature, not engine store
H-110 (NW) on-behalf-of claim, no user token in state
H-111 step authorization; reauthorize:true for revocable perms
H-112 (NW) tenant isolation; DB roles svc_<feature>, svc_platform, svc_outbox_relay, svc_orchestration; tenant in every key/row/event
H-113 (NW) process data classes/retention/erasure; no secrets in state/fixtures/corpus
H-114 restore/failover reconcile order - REVIEW
H-120 versions pinned in .package-meta.yaml contract_set
H-121 phases
H-122 no stale old contract files
H-123 definition of done for set (XC-01..09 green; no Workflow crosses a feature; etc.)
XC-01..XC-09 cross checks (id unique, contract-only sharing, refs, profile, declaration agreement context/integrations/package-meta/disk, process control scope, degradation compat, data in process artifacts, path coverage)
INV-01..31 invariants (J.1); HE-01..42 edge cases; CQ-01..27 questions (informative)
