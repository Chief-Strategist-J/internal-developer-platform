```
API PLAN
API/endpoint: ________________  Owner: ________  Date: ________
│
├── 1. PURPOSE
│   ├── Consumers: ___________________________________________
│   └── Should this be async/event instead? [ ] No  [ ] Yes: __
│
├── 2. CONTRACT
│   ├── Method + path: _______________________________________
│   ├── Request schema: ______________________________________
│   ├── Response schema: _____________________________________
│   ├── Error model (code, message, retryable flag): _________
│   └── Pagination / filtering / sorting: ____________________
│
├── 3. SEMANTICS
│   ├── [ ] Idempotency key on writes
│   ├── Consistency (read-your-writes?): _____________________
│   └── Partial success possible? How reported: ______________
│
├── 4. COMPATIBILITY
│   ├── Versioning: [ ] URL  [ ] Header  [ ] None
│   ├── [ ] Change is additive only (no breaking change)
│   └── Deprecation plan: ____________________________________
│
├── 5. LIMITS
│   ├── Rate limit: ______   Max payload: ______
│   └── Server timeout < client timeout: ______ < ______
│
├── 6. SECURITY
│   ├── Authn: ______________   Authz per resource: [ ]
│   ├── [ ] Tenant isolation checked
│   └── [ ] Input validation at boundary
│
├── 7. RELIABILITY
│   ├── Downstream calls: ____________________________________
│   └── Timeouts / retries / circuit breaker: ________________
│
├── 8. OBSERVABILITY
│   ├── [ ] Request id / trace propagation
│   ├── [ ] Rate / errors / duration metrics
│   └── [ ] No personal data in logs
│
└── 9. TESTS
    ├── [ ] Contract tests with consumers
    ├── [ ] Every error code path
    └── [ ] Auth matrix (role × resource × tenant)
```