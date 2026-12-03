```
PLATFORM SDK ("KERNEL") PLAN
Name: ______________  Owner team: ________  Date: ________
│
├── 1. PURPOSE & SCOPE
│   ├── Repeated code today (concrete examples):
│   │   ├── ____________________________ copied in ___ services
│   │   └── ____________________________ copied in ___ services
│   ├── Consumers: ___ services, ___ teams
│   ├── Success metric: [ ] Lines removed  [ ] Time to new service
│   │                   [ ] Incidents from inconsistent config
│   └── Non-goals (what this will NOT do): ________________________
│
├── 2. INCLUSION RULE (what may enter the SDK)
│   ├── [ ] Used (or copy-pasted) in ≥ 3 services
│   ├── [ ] Cross-cutting, not business logic
│   ├── [ ] Behavior is stable and agreed
│   ├── [ ] Wraps a proven library instead of reimplementing it
│   └── Rejected candidates + reason: _____________________________
│
├── 3. LANGUAGE STRATEGY
│   ├── Languages in use: [ ] Go  [ ] Kotlin/JVM  [ ] Python  [ ] TS
│   ├── Approach:
│   │   [ ] One SDK per language, shared written spec
│   │   [ ] Codegen from shared definitions (proto/OpenAPI/config schema)
│   │   [ ] Sidecar / service mesh for network concerns (mTLS, retries)
│   │   [ ] Mix: ______________________________________________
│   └── Cross-language parity checked by: ________________________
│
├── 4. ARCHITECTURE
│   ├── core  (required, tiny)
│   ├── modules (each optional, versioned together or separately?)
│   │   ├── [ ] net     [ ] db      [ ] http-client  [ ] http-server
│   │   ├── [ ] kafka   [ ] cli     [ ] cache        [ ] auth
│   │   └── [ ] other: ____________________________________________
│   ├── Dependency rules:
│   │   ├── [ ] Modules depend on core only, never on each other
│   │   ├── [ ] Core has (almost) no third-party dependencies
│   │   └── [ ] No module forced on a service that doesn't need it
│   └── Escape hatch: [ ] Every wrapper exposes the underlying client
│
├── 5. CORE MODULE
│   ├── Config loading (env, file, secrets; validation at startup): ___
│   ├── Structured logging (standard fields): ______________________
│   ├── Error model (codes, retryable flag, wrapping): ______________
│   ├── Context / cancellation / deadlines: ________________________
│   ├── Lifecycle (start, ready, graceful shutdown hooks): __________
│   ├── Health / readiness registry: _______________________________
│   ├── Metrics + tracing setup (OpenTelemetry?): __________________
│   ├── Resilience primitives (retry+backoff+jitter, breaker): ______
│   └── Clock / ID abstractions (for testability): _________________
│
├── 6. PER-MODULE CHECKLIST (copy for each module)
│   ├── Module: ______________   Wraps library: __________________
│   ├── Default timeouts: connect ____ / request ____ / idle ____
│   ├── Pool sizes / limits: ______________________________________
│   ├── Retry policy (idempotent ops only): _______________________
│   ├── Config keys (documented, validated): ______________________
│   ├── Health check provided: [ ]
│   ├── Metrics emitted (names follow convention): ________________
│   ├── Trace propagation: [ ]
│   ├── Errors mapped to core error model: [ ]
│   ├── Graceful shutdown (drain, close): [ ]
│   ├── Test fake / in-memory version for consumers: [ ]
│   └── Escape hatch to raw client: [ ]
│
├── 7. NETWORK MODULE
│   ├── Protocols: [ ] TCP  [ ] gRPC  [ ] WebSocket  [ ] UDP
│   ├── TLS / mTLS defaults + cert rotation: _______________________
│   ├── Keepalive settings (below LB/NAT idle timeouts): ___________
│   ├── DNS caching / re-resolution: ______________________________
│   ├── Connection reuse / pooling: _______________________________
│   └── Backpressure / max in-flight: _____________________________
│
├── 8. DATABASE MODULE
│   ├── Engines: [ ] Postgres  [ ] MySQL  [ ] Other: _____________
│   ├── Driver wrapped: _______________   Pool: min ___ / max ___
│   ├── Query timeout default: ______
│   ├── Transaction helper (with automatic rollback): [ ]
│   ├── Retry on serialization/deadlock errors: [ ]
│   ├── Read replica routing: [ ] Yes  [ ] No
│   ├── Migrations tool + pattern (expand/contract): ______________
│   ├── Slow query logging threshold: ______
│   └── [ ] No query text with sensitive values in logs
│
├── 9. REST MODULE
│   ├── Client
│   │   ├── Timeouts (connect / total): ______ / ______
│   │   ├── Retries only on idempotent methods + backoff: [ ]
│   │   ├── Circuit breaker per downstream host: [ ]
│   │   ├── Auth injection (tokens, refresh): ______________________
│   │   └── Correlation/trace id propagated: [ ]
│   └── Server
│       ├── Middleware: [ ] Auth  [ ] Logging  [ ] Panic/exception recovery
│       │               [ ] Rate limit  [ ] Validation  [ ] Metrics
│       ├── Standard error response format: ________________________
│       └── Request size limits / timeouts: ________________________
│
├── 10. CLI MANAGEMENT MODULE
│   ├── Framework: [ ] cobra  [ ] clikt  [ ] typer/click  [ ] other: __
│   ├── Standard flags: [ ] --config  [ ] --env  [ ] --output json|table
│   │                   [ ] --verbose  [ ] --dry-run  [ ] --yes
│   ├── Auth / context switching (like kubectl contexts): __________
│   ├── [ ] Confirmation required for destructive commands
│   ├── Consistent exit codes: _____________________________________
│   ├── Machine-readable output for scripts: [ ]
│   └── Shell completion + help generated: [ ]
│
├── 11. OTHER CONNECTIONS
│   ├── [ ] Kafka (producer/consumer defaults, DLQ helper)
│   ├── [ ] Cache (Redis: timeouts, stampede protection)
│   ├── [ ] Cloud SDKs (auth, retries, quotas)
│   ├── [ ] Object storage
│   └── [ ] ______________________________________________________
│
├── 12. PUBLIC API & STABILITY
│   ├── [ ] Smallest possible public surface (internal packages hidden)
│   ├── Versioning: [ ] Semver   Breaking-change process: __________
│   ├── Deprecation policy (warn → remove after ___ releases): _____
│   └── Changelog + migration notes per release: [ ]
│
├── 13. VERSIONING & DISTRIBUTION
│   ├── Repo: [ ] Monorepo  [ ] Separate SDK repo per language
│   ├── Release process: __________________________________________
│   ├── Artifact registry: ________________________________________
│   ├── Supported versions at once: ______
│   ├── Automated upgrade PRs (e.g. Renovate/Dependabot): [ ]
│   └── Dependency conflict policy (diamond deps on JVM): ________
│
├── 14. OWNERSHIP & GOVERNANCE
│   ├── Owner team: ____________   Backup owner: ____________
│   ├── Contribution process (anyone can PR?): ____________________
│   ├── New-module proposal / RFC required: [ ]
│   ├── Review SLA so SDK doesn't block teams: ______
│   └── Who handles SDK bugs in production: ______________________
│
├── 15. TESTING
│   ├── [ ] Unit tests for core + each module
│   ├── [ ] Integration tests against real deps (Testcontainers)
│   ├── [ ] Failure injection (timeouts, resets, DB down)
│   ├── [ ] Backward-compatibility tests vs previous version
│   ├── [ ] Benchmarks (overhead the wrapper adds): ______
│   └── [ ] Fakes tested to behave like real implementations
│
├── 16. SECURITY
│   ├── [ ] Secrets never logged (redaction in core logger)
│   ├── [ ] Secure TLS defaults, no "skip verify" in prod
│   ├── [ ] Dependency scanning on SDK itself
│   └── [ ] Security fixes back-ported to supported versions
│
├── 17. ADOPTION & MIGRATION
│   ├── Pilot service: ______________   Pilot result: ____________
│   ├── Migration guide written: [ ]
│   ├── Service template / scaffold generator using SDK: [ ]
│   ├── Old copy-pasted code removed in: ______________________
│   └── Adoption tracked: ___ of ___ services
│
└── 18. ANTI-PATTERNS (check none apply)
    ├── [ ] God library: everything in one artifact
    ├── [ ] Reimplementing drivers / HTTP / protocols
    ├── [ ] Hiding the underlying client completely (no escape hatch)
    ├── [ ] Business logic leaking into the SDK
    ├── [ ] Heavy reflection / magic auto-configuration
    ├── [ ] Forced upgrades across all services at once
    ├── [ ] One person / team as permanent bottleneck
    └── [ ] Go / Kotlin / Python versions drifting apart silently
```