```
PERFORMANCE PLAN
Service/feature: ________________  Owner: ________  Date: ________
Risk level: [ ] Low  [ ] Medium  [ ] High
│
├── 1. GOALS (SLOs)
│   ├── Throughput normal / peak: __________ / __________ per sec
│   ├── Latency p50 / p95 / p99: ______ / ______ / ______ ms
│   ├── Error rate budget: ______ %
│   ├── Resource/cost budget: ________________________________
│   └── What the user notices if missed: _____________________
│
├── 2. BASELINE (measure before changing anything)
│   ├── Current throughput / p99: __________ / __________
│   ├── Measured where: [ ] Prod  [ ] Staging  [ ] Local
│   ├── Tool + date: _________________________________________
│   └── [ ] Numbers measured, not guessed
│
├── 3. WORKLOAD MODEL
│   ├── Traffic shape: [ ] Steady  [ ] Bursty  [ ] Daily peak
│   ├── Read/write ratio: ______
│   ├── Payload size avg / max: ______ / ______
│   ├── Key distribution (hot keys?): ________________________
│   ├── Data volume now / in 12 months: ______ / ______
│   └── Concurrent users/clients: ______
│
├── 4. BOTTLENECK HYPOTHESES (suspected? → how to verify)
│   ├── [ ] CPU: _____________________________________________
│   ├── [ ] Memory / GC: _____________________________________
│   ├── [ ] Disk I/O: ________________________________________
│   ├── [ ] Network: _________________________________________
│   ├── [ ] DB (slow queries, locks, connection pool): _______
│   ├── [ ] Downstream calls: ________________________________
│   ├── [ ] Serialization: ___________________________________
│   └── [ ] Lock contention in code: _________________________
│
├── 5. CAPACITY MATH
│   ├── Throughput per instance (measured): ______
│   ├── Instances at peak = peak ÷ per-instance × headroom: ______
│   ├── Headroom target: ______ %
│   └── Monthly cost at peak: ______
│
├── 6. TEST PLAN
│   ├── [ ] Load    (expected peak, ___ min)
│   ├── [ ] Stress  (increase until break) → breaking point: ______
│   ├── [ ] Soak    (___ hours) → leaks? ______
│   ├── [ ] Spike   (sudden 10×) → recovery time: ______
│   ├── [ ] Scale-out (2× nodes ≈ 2× throughput?) ______
│   ├── [ ] Prod-like environment   [ ] Prod-like data volume
│   └── Tool: ________________________________________________
│
├── 7. BEHAVIOR UNDER OVERLOAD
│   ├── Backpressure mechanism: ______________________________
│   ├── Timeouts + retries (risk of retry storm?): ___________
│   ├── Circuit breakers: ____________________________________
│   ├── Graceful degradation (what gets shed first): _________
│   └── Autoscaling reaction time vs spike duration: _________
│
├── 8. OBSERVABILITY
│   ├── Request metrics (rate / errors / duration): [ ]
│   ├── Resource metrics (utilization / saturation / errors): [ ]
│   ├── Profiling ready (pprof / async-profiler): [ ]
│   └── Tracing on critical path: [ ]
│
├── 9. RESULTS & DECISION
│   ├── Target vs measured: __________________________________
│   ├── Bottleneck found: ____________________________________
│   ├── Fix applied + re-test result: ________________________
│   └── Decision: [ ] Go  [ ] No-go  [ ] Go with limits
│
└── 10. REGRESSION GUARD
    ├── [ ] Perf test in CI / nightly
    └── Alert threshold: _____________________________________

```