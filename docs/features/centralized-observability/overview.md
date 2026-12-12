# Centralized Observability: Overview & Decision Trees

Logs, metrics and tracing are one feature: `centralized-observability`.

---

## Logs

### 1. Architectural Overview & Logging Pipeline Decision Tree

```
CENTRALIZED LOGS ENGINE (INGESTION, BUFFERING & INDEXING DECISION TREE)
│
├── 1. LOG CAPTURE & NODE-LEVEL BUFFERING TIER [P0]
│   └── Real-World: 1,000 Kubernetes Pods emit JSON log lines to `/dev/stdout` and `/dev/stderr`
│       └── Trigger: Container stdout write captured by CRI (containerd) -> Node Log Daemon (FluentBit / Vector)
│           ├── Action: Enrich with Kubernetes Metadata (Namespace, PodName, Container, App, Version, TenantID)
│           ├── Check: Is Log Line Valid JSON?
│           │   ├── YES ──> Parse structured fields (`level`, `message`, `trace_id`, `span_id`)
│           │   └── NO ──> Wrap in unstructured envelope: `{ "raw": log_line, "level": "UNKNOWN" }`
│           ├── Check: Local Node Ring Buffer Utilization > 80%?
│           │   ├── YES ──> [APPLY LOCAL BACKPRESSURE: Flush to disk queue to avoid dropping logs]
│           │   └── NO ──> Dispatch batch to Central Log Collector Gateway
│           │
├── 2. SANITIZATION & FIELD-LEVEL REDACTION TIER [P0]
│   └── Real-World: Developer accidentally logs user request payload containing credit card numbers
│       └── Evaluation: Data Loss Prevention (DLP) Stream Filter
│           ├── Action: Evaluate stream against high-performance regex filters (PAN, SSN, API Tokens, Passwords)
│           ├── Check: Sensitive Pattern Detected in Log Payload?
│           │   ├── YES ──> [MUTATE: Replace matched substring with `[REDACTED_SECRET]` + Emit DLP Audit Metric]
│           │   └── NO ──> Payload Clean
│           │
├── 3. STREAM BUFFERING & RATE-LIMITING TIER [P0 / P1]
│   └── Real-World: Runaway debug loop in a microservice attempts to emit 100,000 logs/second
│       └── Evaluation: Ingestion Rate Limiter & Kafka / Redis Buffer
│           ├── Check: Does Ingestion Rate for Tenant/Service exceed Quota (e.g. > 10 MB/sec)?
│           │   ├── YES
│           │   │   ├── Action: Sample / Rate-Limit (Drop DEBUG logs first, preserve WARN/ERROR)
│           │   │   └── Action: Emit Throttle Warning Log: `[LOG_QUOTA_EXCEEDED: 4500 lines dropped]`
│           │   └── NO ──> Ingest clean batch into Distributed Log Queue (Kafka / Vector Ingress)
│           │
├── 4. HOT INDEXING & REAL-TIME SEARCH TIER [P0]
│   └── Real-World: Writing logs to OpenSearch / Elasticsearch / Grafana Loki for developer debugging
│       └── Evaluation: Index Routing
│           ├── Action: Route to Tenant-Scoped Daily / Time-Partitioned Index (`logs-<tenant>-YYYY.MM.DD`)
│           ├── Action: Index searchable metadata fields (`service`, `trace_id`, `status_code`)
│           └── State: LOG_SEARCHABLE (Available in Portal Log Viewer within 3 seconds of emission)
│
└── 5. RETENTION & MULTI-TIER STORAGE LIFECYCLE TIER [P1]
    └── Real-World: 30-day compliance retention; tiering aged logs to cheap S3 compressed Parquet
        └── Trigger: Scheduled Storage Tiering Daemon (Nightly Cron)
            ├── Hot Storage (OpenSearch / Loki SSD): Retain for 7 Days (Instant interactive search)
            ├── Warm Storage (Compressed Object Storage): Retain for 30 Days (Async query / Athena)
            └── Cold Archive (AWS Glacier / GCS Coldline): Retain for 365 Days (Compliance audit)
                └── Action: Delete index from Hot Cluster cleanly after successful S3 sync
```

---

### 2. Invariants, Real-Life Rationale & Enforcement Trees

#### Invariant P0-01: Zero Plaintext Credentials in Central Log Store
- Real-Life Incident: A backend engineer printed HTTP headers including `Authorization: Bearer <token>`; an internal attacker queried Elasticsearch and gathered 50 valid admin tokens.
- Rationale: Log ingestion pipelines must enforce automatic, irreversible redaction of authentication tokens, passwords, and PII before indexing.
- Enforcement Logic:
```
INVARIANT ENFORCEMENT: LOG REDACTION (P0-01)
Trigger: Ingestion Stream Processing
├── Pattern Match: Bearer tokens, JWT headers, private keys, Credit Card Luhn checksums
├── Check: Match Found?
│   ├── YES ──> [MUTATE: Overwrite target bytes with deterministic redaction tag]
│   └── NO ──> Pass through
```

#### Invariant P0-02: Tenant-Isolated Log Index Boundaries
- Real-Life Incident: An OpenSearch query without index filtering leaked Tenant A's customer query logs to a developer working on Tenant B.
- Rationale: Multi-tenant logs must be partitioned into distinct indexes or tagged with cryptographic tenant labels enforced at query time.
- Enforcement Logic:
```
INVARIANT ENFORCEMENT: TENANT LOG ISOLATION (P0-02)
Trigger: Log Search Query Evaluation
├── Action: Inject mandatory query filter: `tenant_id == :requester_tenant_id`
├── Enforce: Global queries across tenants strictly restricted to Platform SecOps role
```

---

### 3. Real-Life Edge Cases & Decision Trees

#### Case 01: Runaway Log Ingestion Exhausts Disk on Worker Nodes
- Real-Life Incident: A container threw an infinite stacktrace; the node's `/var/log` disk reached 100%, causing Kubernetes to mark the node `DiskPressure` and evict all pods.
- Decision Tree:
```
EDGE CASE 01: LOG DISK PRESSURE
Trigger: Node Root Disk Space < 15%
├── Action: Container Log Rate-Limiting via CRI
├── Action: Kubelet triggers log rotation and truncates oversized log files
└── Action: Throttles container stdout/stderr buffer to protect node stability
```

---

### 4. Phase-Gated Engineering Delivery Roadmap Tree

```
CENTRALIZED LOGS ROADMAP
│
├── PHASE 0: LOG COLLECTION & DLP REDACTION (P0 - WEEKS 1-3)
│   ├── DaemonSet deployment of FluentBit / Vector across all Kubernetes nodes
│   ├── High-performance regex DLP redaction filter for secrets and PII
│   ├── Structured JSON log parser with Kubernetes metadata enrichment
│   └── Deliverable: Secure, standardized log stream ingestion with zero secret leaks
│
├── PHASE 1: OPENSEARCH / GRAFANA LOKI INDEXING (P1 - WEEKS 4-6)
│   ├── Multi-tenant log index routing and tenant-isolated search API
│   ├── Integration with Developer Portal for in-context service log streaming
│   └── Deliverable: Sub-3-second log searchability for developer troubleshooting
│
├── PHASE 2: RATE-LIMITING & COST GOVERNANCE (P2 - WEEKS 7-9)
│   ├── Adaptive log rate-limiting per service to prevent log storms
│   ├── Dynamic log-level adjustment via runtime API (DEBUG on-demand for 15 mins)
│   └── Deliverable: 50% log storage cost reduction with runaway storm protection
│
└── PHASE 3: DISTRIBUTED LOG-TRACE CORRELATION & COLD TIERING (P3 - WEEKS 10-12)
    ├── Seamless 1-click jump between Log lines and OpenTelemetry Traces
    ├── Automated S3 Parquet archiving and Athena serverless query integration
    └── Deliverable: Enterprise-grade compliance archiving with long-term retention
```

---

## Metrics

### 1. Architectural Overview & Metrics Ingestion Decision Tree

```
CENTRALIZED METRICS ENGINE (SCRAPING, COMPACTION & ALERTING DECISION TREE)
│
├── 1. TARGET DISCOVERY & METRIC SCRAPING TIER [P0]
│   └── Real-World: Prometheus Operator discovers new pod with `prometheus.io/scrape: "true"`
│       └── Trigger: Scraping Interval (Every 15 seconds)
│           ├── Action: Discover Pod IP & Metric Port via Kubernetes API ServiceMonitor
│           ├── Action: Execute HTTP GET `/metrics` with 10-second timeout
│           ├── Check: Does Target respond with Valid OpenMetrics / Prometheus Text Format?
│           │   ├── NO (Timeout / HTTP 500 / Malformed Text)
│           │   │   ├── Action: Increment `up{service="app"} = 0`
│           │   │   └── State: TARGET_UNREACHABLE
│           │   └── YES
│           │       ├── Action: Increment `up{service="app"} = 1`
│           │       └── Ingest Metric Series (Counters, Gauges, Histograms)
│           │
├── 2. HIGH-CARDINALITY & SANITIZATION TIER [P0 / P1]
│   └── Real-World: Developer adds `user_id` or `email` as a metric label, creating 1,000,000 unique series
│       └── Evaluation: Cardinality Guard Filter
│           ├── Action: Count Unique Active Time Series per Metric Name
│           ├── Check: Does Metric contain High-Cardinality Labels (`user_id`, `request_id`, `ip_address`)?
│           │   ├── YES
│           │   │   ├── Action: Drop High-Cardinality Label immediately at scraper level
│           │   │   └── Action: Emit Cardinality Violation Warning to Service Owner
│           │   └── NO ──> Check: Has Service exceeded Maximum Series Quota (e.g. 10,000 series)?
│           │       ├── YES ──> [DROP NEW SERIES: Prevent Prometheus Time-Series DB (TSDB) out-of-memory crash]
│           │       └── NO ──> Series Ingested Cleanly
│           │
├── 3. TSDB STORAGE & DOWNSAMPLING TIER [P0 / P1]
│   └── Real-World: Storing billions of metric points in Thanos / Mimir / VictoriaMetrics
│       └── Evaluation: Storage Lifecycle & Compaction
│           ├── Raw Resolution (15s): Stored in In-Memory WAL + Local SSD for 48 Hours
│           ├── 5-Minute Downsampling: Compacted after 48 Hours -> Shipped to Object Storage (S3)
│           └── 1-Hour Downsampling: Retained for 13 Months (Year-over-Year trend capacity planning)
│           └── State: METRIC_PERSISTED
│
└── 4. ALERT EVALUATION & ESCALATION TIER [P0]
    └── Real-World: PromQL evaluates `rate(http_requests_total{status=~"5.."}[5m]) > 0.05`
        └── Trigger: Alert Rule Evaluation Loop (Every 30 seconds)
            ├── Action: Execute PromQL query against active TSDB engine
            ├── Check: Does Metric expression evaluate to TRUE?
            │   ├── NO ──> State: INACTIVE (Clear active alert if present)
            │   └── YES ──> State: PENDING (Wait for `for: 2m` duration to prevent flukes)
            │       ├── Check: Has Condition persisted for entire 2-minute pending window?
            │       │   ├── NO ──> Fluke resolved; return to INACTIVE
            │       │   └── YES ──> State: FIRING ──> Dispatch Alert to Alertmanager / PagerDuty / Slack
```

---

### 2. Invariants, Real-Life Rationale & Enforcement Trees

#### Invariant P0-01: Cardinality Explosion Prevention (TSDB Protection)
- Real-Life Incident: A microservice appended dynamic credit card numbers to metric labels; Prometheus RAM usage surged from 16 GB to 256 GB, crashing the cluster monitoring system during an outage.
- Rationale: High cardinality kills time-series databases. The metrics ingestion layer must drop unauthorized labels and clamp the maximum number of series per service.
- Enforcement Logic:
```
INVARIANT ENFORCEMENT: CARDINALITY LIMIT (P0-01)
Trigger: Metric Ingestion Scrape
├── Check: Total Active Series for Service > MaxAllowedSeries (10,000)?
│   ├── YES ──> [HARD CLAMP: Reject new unique metric series; retain existing series; emit warning]
│   └── NO ──> Ingest metric series
```

#### Invariant P0-02: Alert Rule Determinism & Zero Flapping
- Real-Life Incident: A raw metric rule fired without a `for:` stabilization duration; temporary network blips woke up engineers 12 times a night with self-resolving false alarms.
- Rationale: Alerting rules must include a minimum pending stabilization period (`for: 2m` or `for: 5m`) to ensure alerts represent sustained failures.
- Enforcement Logic:
```
INVARIANT ENFORCEMENT: ALERT STABILIZATION (P0-02)
Trigger: Alert Rule Registration
├── Check: Does Alert Rule define `for >= 2m`?
│   ├── NO ──> [REJECT: Alert Rule Lint Error — All alert rules must define stabilization window]
│   └── YES ──> Register Alert Rule
```

---

### 3. Real-Life Edge Cases & Decision Trees

#### Case 01: Scrape Timeout on Memory-Constrained Pod
- Real-Life Incident: A Java pod undergoing major GC paused for 15 seconds; Prometheus scrape timed out, falsely reporting the service as dead (`up == 0`).
- Decision Tree:
```
EDGE CASE 01: SCRAPE TIMEOUT HANDLING
Trigger: Prometheus Scrape Times Out
├── Check: Did Service respond to previous 2 consecutive scrapes?
│   ├── YES ──> Mark single missed scrape without triggering immediate service dead alert
│   └── NO (3 consecutive timeouts) ──> Confirm Service Unreachable (`up = 0`)
```

---

### 4. Phase-Gated Engineering Delivery Roadmap Tree

```
CENTRALIZED METRICS ROADMAP
│
├── PHASE 0: PROMETHEUS SCRAPING & SERVICE MONITORS (P0 - WEEKS 1-3)
│   ├── Prometheus Operator deployment with standard ServiceMonitor CRDs
│   ├── Default infrastructure and Kubernetes cluster dashboards in Grafana
│   ├── High-cardinality label dropping filters
│   └── Deliverable: Robust multi-cluster metric collection and visualization
│
├── PHASE 1: LONG-TERM STORAGE WITH THANOS / MIMIR (P1 - WEEKS 4-6)
│   ├── Thanos Sidecar and Store Gateway deployment with S3 backend
│   ├── Automated 5-minute and 1-hour downsampling pipelines
│   └── Deliverable: Cost-effective 13-month metric retention with sub-second queries
│
├── PHASE 2: ALERTING HYGIENE & ALERTMANAGER ROUTING (P2 - WEEKS 7-9)
│   ├── Unified Alertmanager routing rules (Slack for warnings, PagerDuty for Sev-1)
│   ├── Automated metric rule linter in CI/CD (blocking non-deterministic rules)
│   └── Deliverable: Zero false-alarm noise with actionable on-call alerts
│
└── PHASE 3: ADAPTIVE SAMPLING & ANOMALY DETECTION (P3 - WEEKS 10-12)
    ├── Dynamic scrape frequency adjustment based on service criticality
    └── Deliverable: Optimized telemetry cost with zero visibility loss on tier-0 services
```

---

## Tracing

### 1. Architectural Overview & Tracing Pipeline Decision Tree

```
DISTRIBUTED TRACING ENGINE (SPAN PROPAGATION & SAMPLING DECISION TREE)
│
├── 1. CONTEXT PROPAGATION & INGRESS INGESTION TIER [P0]
│   └── Real-World: Mobile app calls API gateway; request spans 8 downstream microservices
│       └── Trigger: Ingress HTTP / gRPC Request Received
│           ├── Check: Does Request contain W3C Trace Context headers (`traceparent`, `tracestate`)?
│           │   ├── YES ──> Extract `trace_id` and parent `span_id` (Preserve Distributed Context)
│           │   └── NO ──> Action: Generate New Root `trace_id` (UUID / 128-bit random hex)
│           ├── Action: Create Root Span (`server` span kind)
│           └── Inject: Forward `traceparent` header to all outgoing downstream HTTP/gRPC calls
│           │
├── 2. SAMPLING STRATEGY & TAIL-BASED DECISION TIER [P0 / P1]
│   └── Real-World: System handles 50,000 requests/sec; saving 100% of traces would overwhelm storage
│       └── Evaluation: Multi-Stage Sampling Engine
│           ├── HEAD-BASED SAMPLING (API Gateway):
│           │   ├── Rule 1: High-Priority Routes (`/checkout`, `/payment`) ──> Sample Rate: 100%
│           │   ├── Rule 2: Synthetic Health Probes (`/healthz`) ──> Sample Rate: 0.1%
│           │   └── Rule 3: Standard Traffic ──> Deterministic Probabilistic Sample (e.g. 1%)
│           ├── TAIL-BASED SAMPLING (OpenTelemetry Collector Buffer):
│           │   ├── Action: Hold Spans in Memory Ring Buffer for 30 seconds
│           │   ├── Check: Did ANY Span in Trace encounter HTTP 5xx or Error Status?
│           │   │   ├── YES ──> [FORCE RETAIN: 100% Sampling for Error Traces — Ingest entire trace]
│           │   │   └── NO ──> Check: Did Trace Latency exceed P99 threshold (> 1000ms)?
│           │   │       ├── YES ──> [FORCE RETAIN: 100% Sampling for High-Latency Traces]
│           │   │       └── NO ──> Apply Standard Probabilistic Sample (Discard non-sampled traces)
│           │   └── State: SAMPLING_DECISION_FINALIZED
│           │
├── 3. SPAN ENRICHMENT & ATTRIBUTE REDACTION TIER [P0]
│   └── Real-World: Developer records database query and HTTP parameters in span attributes
│       └── Evaluation: Sanitization & Metadata Injection
│           ├── Action: Inject Platform Metadata (`k8s.pod.name`, `k8s.namespace.name`, `host.id`, `service.version`)
│           ├── Action: SQL Sanitizer (Normalize `SELECT * FROM users WHERE id = 123` to `WHERE id = ?`)
│           ├── Check: Does Span Attribute contain Raw Authorization Headers or PII?
│           │   ├── YES ──> [REDACT: Strip sensitive attribute values]
│           │   └── NO ──> Attributes Clean
│           └── State: SPAN_READY_FOR_EXPORT
│
└── 4. STORAGE & SERVICE GRAPH GENERATION TIER [P1]
    └── Real-World: Persisting spans to Tempo / Jaeger and generating live service dependency map
        └── Evaluation: Export Pipeline (OTLP over gRPC)
            ├── Action: Batch spans (1000 spans or 5 seconds)
            ├── Action: Write to Distributed Trace Store (Tempo / ClickHouse backend)
            ├── Action: Feed Trace Spans into Real-Time Service Graph Generator
            └── State: TRACE_SEARCHABLE (Available for developer root-cause analysis)
```

---

### 2. Invariants, Real-Life Rationale & Enforcement Trees

#### Invariant P0-01: W3C Context Propagation Across Network Boundaries
- Real-Life Incident: A microservice used a proprietary tracing library that dropped standard headers; downstream spans appeared as disconnected orphan traces, blinding on-call engineers.
- Rationale: All services must adhere to W3C Trace Context specifications (`traceparent`), ensuring seamless end-to-end trace stitching across heterogeneous languages and frameworks.
- Enforcement Logic:
```
INVARIANT ENFORCEMENT: W3C TRACE PROPAGATION (P0-01)
Trigger: Outgoing RPC / HTTP Call
├── Check: Is `traceparent` header present in outgoing request headers?
│   ├── NO ──> [INJECT: OpenTelemetry SDK auto-injects current active trace context]
│   └── YES ──> Context Preserved
```

#### Invariant P0-02: 100% Retention for Error and Latency Anomalies (Tail Sampling)
- Real-Life Incident: A rare concurrency deadlock affected 1 in 10,000 payments; a 1% head-based sampling strategy failed to capture any traces of the failure for 3 months.
- Rationale: High-throughput platforms must use tail-based sampling to guarantee that any trace containing an error or severe latency degradation is retained regardless of base sample rates.
- Enforcement Logic:
```
INVARIANT ENFORCEMENT: TAIL ERROR PRESERVATION (P0-02)
Trigger: Trace Completion in Collector Buffer
├── Check: Trace Contains Error (`status.code == ERROR`) OR Latency > 1000ms?
│   ├── YES ──> [FORCE RETAIN: Override sample rate to 100%]
│   └── NO ──> Follow base probabilistic sampling
```

---

### 3. Real-Life Edge Cases & Decision Trees

#### Case 01: High-Frequency Clock Drift Across Distributed Nodes
- Real-Life Incident: Server clock skew caused child spans to appear to finish 50ms before their parent span started, breaking trace visualization tools.
- Decision Tree:
```
EDGE CASE 01: DISTRIBUTED CLOCK DRIFT
Trigger: Trace Stitching in UI Explorer
├── Check: Child Span Start Time < Parent Span Start Time?
│   ├── YES ──> [TIME SKEW ADJUSTMENT: Align child span within parent boundaries based on network RTT]
│   └── NO ──> Standard rendering
```

---

### 4. Phase-Gated Engineering Delivery Roadmap Tree

```
DISTRIBUTED TRACING ROADMAP
│
├── PHASE 0: OPENTELEMETRY SDK INJECTION & W3C HEADERS (P0 - WEEKS 1-3)
│   ├── Golden path templates pre-configured with OpenTelemetry instrumentation
│   ├── W3C traceparent context propagation across HTTP and gRPC frameworks
│   ├── OpenTelemetry Collector daemon deployment across all clusters
│   └── Deliverable: End-to-end trace propagation across all platform services
│
├── PHASE 1: TAIL-BASED SAMPLING & ERROR RETENTION (P1 - WEEKS 4-6)
│   ├── OpenTelemetry Collector tail-sampling configuration
│   ├── 100% retention for all HTTP 5xx errors and P99 latency anomalies
│   └── Deliverable: High-value diagnostic trace capture with 70% storage reduction
│
├── PHASE 2: TEMPO / JAEGER INTEGRATION & SERVICE GRAPHS (P2 - WEEKS 7-9)
│   ├── High-scale Grafana Tempo / ClickHouse trace storage integration
│   ├── Automated real-time service topology and dependency graph rendering
│   └── Deliverable: Visual trace explorer embedded in Developer Portal service pages
│
└── PHASE 3: DISTRIBUTED CRITICAL-PATH LATENCY ANALYSIS (P3 - WEEKS 10-12)
    ├── Automated bottleneck identification (Highlighting slow database queries/lock waits)
    └── Deliverable: Autonomous performance profiling pointing directly to offending spans
```
