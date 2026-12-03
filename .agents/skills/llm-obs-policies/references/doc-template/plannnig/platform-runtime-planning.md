```
PLATFORM RUNTIME ("KERNEL") PLAN
Name: ______________  Owner team: ________  Date: ________
│
├── GATE 0. IS IT NEEDED?  (stop here if the evidence is weak)
│   ├── Repeated code found (concern → # services → hours/month):
│   │   ├── ______________________ → ___ services → ___ h/month
│   │   ├── ______________________ → ___ services → ___ h/month
│   │   └── ______________________ → ___ services → ___ h/month
│   ├── Incidents caused by inconsistent copies (last 6 months): ___
│   ├── Number of services / languages: ___ / ___
│   ├── Cheaper options tried first:
│   │   ├── [ ] Service template / scaffold generator
│   │   └── [ ] Thin shared library per language
│   └── Decision: [ ] Proceed  [ ] Stop (cheaper option is enough)
│
├── GATE 1. BUILD vs ADOPT
│   ├── Candidates evaluated:
│   │   ├── [ ] Dapr       fits ___ % of needs   gaps: ____________
│   │   ├── [ ] Envoy / service mesh   fits ___ %   gaps: _________
│   │   ├── [ ] DB proxies (PgBouncer/ProxySQL)  fits ___ %
│   │   └── [ ] Other: _________________________________________
│   ├── Gaps can be filled by: [ ] Contributing  [ ] Plugin  [ ] Small own component
│   ├── Team able to own a critical distributed system long-term? [ ] Yes  [ ] No
│   └── Decision: [ ] Adopt  [ ] Adopt + extend  [ ] Build (justify): ________
│
├── 2. SCOPE: WHERE EACH CONCERN LIVES
│   ├── concern            runtime | thin library | bypass (direct)
│   ├── Network / mTLS      [ ]        [ ]            [ ]
│   ├── Retries / timeouts  [ ]        [ ]            [ ]
│   ├── REST client calls   [ ]        [ ]            [ ]
│   ├── Kafka pub/sub       [ ]        [ ]            [ ]
│   ├── DB connections      [ ]        [ ]            [ ]
│   ├── DB transactions     [ ]        [ ]            [ ]
│   ├── Logging / config    [ ]        [ ]            [ ]
│   ├── Trace context       [ ]        [ ]            [ ]
│   ├── CLI                 client of runtime: [ ]
│   └── Rule for anything new: _______________________________________
│
├── 3. DEPLOYMENT TOPOLOGY
│   ├── [ ] Sidecar per pod   [ ] Agent per node   [ ] Central cluster
│   ├── Reason for choice: ____________________________________________
│   ├── Blast radius if one instance fails: ___________________________
│   └── [ ] Central cluster rejected for data-path traffic (or justified)
│
├── 4. PROTOCOL & API   (BUILD; ADOPT: document conventions only)
│   ├── Transport: [ ] gRPC  [ ] HTTP  [ ] Unix socket  [ ] Custom
│   ├── Schema format: [ ] Protobuf  [ ] Other: ______
│   ├── Version negotiation at connect (Bolt-style handshake): [ ]
│   ├── Capability discovery (client asks what server supports): [ ]
│   ├── Deadline + cancellation propagated end to end: [ ]
│   ├── Streaming for large results / cursors: [ ]
│   ├── Error model: code | message | retryable | caller-fault flag
│   ├── Idempotency keys on mutating calls: [ ]
│   └── Compatibility rule: [ ] Additive only  [ ] Old clients supported ___ versions
│
├── 5. FAILURE SEMANTICS
│   ├── Runtime unavailable → caller: [ ] Fail fast  [ ] Queue  [ ] Degrade
│   ├── Retries live in exactly one layer: [ ] Runtime  [ ] Client
│   ├── Retry budget per caller: ______
│   ├── Circuit breaker per downstream: [ ]
│   ├── Timeouts layered (client > runtime > downstream): ___ > ___ > ___
│   ├── Load shedding / per-caller rate limits: [ ]
│   └── Behavior during runtime restart / upgrade: ____________________
│
├── 6. SEMANTIC CHANGES & ESCAPE HATCHES
│   ├── Features that change through the runtime (like pooling breaking
│   │   session state): __________________________________________
│   ├── Unsupported DB / broker features: _____________________________
│   ├── Escape hatch (direct access) allowed for: _____________________
│   ├── Escape hatch approval process: ________________________________
│   └── [ ] Every semantic change documented for users
│
├── 7. SECURITY
│   ├── Caller identity: [ ] mTLS  [ ] Workload identity  [ ] Token
│   ├── Per-caller policy (which caller → which resource): ____________
│   ├── Credential storage + rotation: ________________________________
│   ├── [ ] Audit log of caller × resource × action
│   ├── [ ] Secrets never logged or returned in errors
│   ├── [ ] Runtime's own image/dependencies scanned
│   └── Threat model reviewed: [ ]   Reviewer: ____________
│
├── 8. KUBERNETES LIFECYCLE
│   ├── [ ] Native sidecar support available on cluster version
│   ├── Startup: app waits for runtime ready: [ ]
│   ├── Shutdown: runtime outlives app draining: [ ]
│   ├── Runtime readiness probe: ______________________________________
│   ├── Resource requests per sidecar: CPU ____  Mem ____
│   ├── Total overhead = per-sidecar × pod count: ______
│   └── Injection method: [ ] Manual  [ ] Webhook  [ ] Helm/Kustomize
│
├── 9. PERFORMANCE
│   ├── Added latency per call (p50 / p99): ______ / ______
│   ├── Hot-path call pattern (calls per request): ______
│   ├── Large payload cost (serialization): ___________________________
│   ├── Benchmark uses real call patterns, not single requests: [ ]
│   └── Runtime throughput limit per instance: ______
│
├── 10. OBSERVABILITY
│   ├── [ ] Trace context passes through runtime (no broken traces)
│   ├── [ ] Metrics per caller × downstream × operation
│   ├── [ ] Errors labeled: caller fault / runtime fault / downstream fault
│   ├── Dashboards: ___________________________________________________
│   └── Alerts: [ ] Error rate  [ ] Latency  [ ] Saturation  [ ] Version skew
│
├── 11. CONFIGURATION
│   ├── Static vs dynamic config: _____________________________________
│   ├── Config source (GitOps / Argo CD / control plane): _____________
│   ├── Per-caller overrides allowed: [ ] Yes  [ ] No
│   ├── [ ] Config validated before rollout
│   └── Bad config rollback time: ______
│
├── 12. DEVELOPER EXPERIENCE
│   ├── [ ] One-command local runtime
│   ├── [ ] In-memory fake mode for unit tests
│   ├── [ ] Works in CI without cloud access
│   ├── Thin clients per language: [ ] Go  [ ] Kotlin  [ ] Python  [ ] TS
│   ├── [ ] Docs + examples per language
│   └── Time for a new service to integrate: ______ (target: ______)
│
├── 13. VERSIONING & UPGRADES
│   ├── Runtime release cadence: ______
│   ├── Max version skew tolerated across pods: ______
│   ├── Client ↔ runtime compatibility matrix maintained: [ ]
│   ├── Rollout: [ ] Canary namespace first  [ ] Gradual by % of pods
│   └── Rollback tested: [ ]
│
├── 14. OWNERSHIP & SLO
│   ├── Owning team: ____________   On-call: [ ] Yes
│   ├── Runtime SLO: ______ (must exceed every consumer's SLO)
│   ├── Support channel + response time: _____________________________
│   ├── New-feature request / RFC process: ____________________________
│   └── [ ] Staffing confirmed for ≥ 2 years
│
├── 15. TESTING
│   ├── [ ] Protocol compatibility tests (old client × new runtime)
│   ├── [ ] Integration tests against real DB / Kafka / APIs
│   ├── [ ] Chaos: runtime killed, slow, restarted mid-request
│   ├── [ ] Downstream failures (DB down, broker down, API 5xx)
│   ├── [ ] Retry amplification test (no N×N retries)
│   ├── [ ] Load test with real call patterns
│   └── [ ] Security tests: caller A cannot reach caller B's resources
│
├── 16. ADOPTION & MIGRATION
│   ├── Pilot service: ______________   Pilot result: ________________
│   ├── Migration order (lowest risk first): __________________________
│   ├── Old duplicated code removed per service: [ ] Tracked
│   └── Adoption: ___ of ___ services
│
├── 17. EXIT PLAN  (how to back out if this fails)
│   ├── Kill switch: services fall back to direct access: [ ]
│   ├── Time to remove runtime from one service: ______
│   └── Signals that mean "stop": _____________________________________
│
└── 18. ANTI-PATTERNS (check none apply)
    ├── [ ] Central server in every request path (single point of failure)
    ├── [ ] Retries in both client and runtime
    ├── [ ] Lowest-common-denominator API with no escape hatch
    ├── [ ] Runtime holds credentials with no per-caller policy
    ├── [ ] Protocol changes without version negotiation
    ├── [ ] Local development harder than before
    ├── [ ] One person understands the runtime
    └── [ ] Rebuilding what Dapr/Envoy already provide
```