# **External Infrastructure Discovery & Observability — Business Flow and Backend API Specification**

I recommend building this as a first-class capability in your infrastructure platform.

Your proposed approach is correct: **first connect to the server, discover what is actually running, classify the environment, and only then decide which monitoring integrations to configure.**

Do not ask users whether they have Docker, Kubernetes, Nginx, PostgreSQL or other software. Discover it automatically and let them review the results.

The feature should support infrastructure your platform provisioned as well as infrastructure deployed independently by someone else.

The core lifecycle is:

Discover first, configure second

**Register → Connect → Discover → Classify → Assess permissions → Generate monitoring plan → Approve → Configure collectors → Verify → Monitor → Diagnose**

I would divide the implementation into eight backend capabilities:

1. External infrastructure registry
2. Secure connection management
3. Discovery and fingerprinting engine
4. Resource and dependency inventory
5. Monitoring plan generator
6. Agent and collector management
7. Observability data integration
8. Health, alerting and troubleshooting engine

# **1. Complete business flow**

## **Step 1 — Register an external server**

The user opens:

`Infrastructure → External Infrastructure → Add Server`

They provide only the connection information initially.

**Add external server**

Server IP / hostname

SSH port

Username

Authentication

SSH private key

Password (secret reference)

Existing monitoring agent

Environment

Production

Staging

Development

Use these example settings

Illustrative form. It does not connect to or transmit credentials to a server.

The backend creates a server registration with status:

`PENDING_CONNECTION`

Important: credentials should be sent directly to your backend over TLS and stored in a secrets manager. The browser should not retain them.

## **Step 2 — Verify the connection**

Backend checks:

- DNS resolution
- TCP connectivity
- SSH handshake
- Host-key verification
- Authentication
- Server identity
- OS and architecture
- User privileges
- Sudo capability, if authorized

Possible statuses:

| Status               | Meaning                             |
| -------------------- | ----------------------------------- |
| `PENDING_CONNECTION` | Not yet tested                      |
| `CONNECTING`         | Connection attempt running          |
| `CONNECTED`          | SSH or agent connection succeeded   |
| `AUTH_FAILED`        | Authentication failed               |
| `UNREACHABLE`        | Server unavailable                  |
| `PERMISSION_LIMITED` | Connected, insufficient privileges  |
| `HOST_KEY_CHANGED`   | Host identity requires verification |

Do not silently trust a new SSH host key. Verify it on first connection and flag unexpected changes.

## **Step 3 — Run automatic discovery**

This is the most important step.

Your discovery engine should identify the server's environment without assuming what has been installed.

**Discovery engine**

1. **Operating system discovery**

   Distribution, version, kernel, architecture, package manager.
2. **Infrastructure discovery**

   CPU, memory, disk, filesystems, interfaces, routes and listening ports.
3. **Runtime discovery**

   Docker, containerd, CRI-O, Podman, Kubernetes tools and runtimes.
4. **Workload discovery**

   Containers, pods, processes, systemd services and scheduled tasks.
5. **Application discovery**

   Nginx, Apache, Node.js, Java, Python, Go, PostgreSQL, MySQL, Redis and other identifiable software.
6. **Log discovery**

   journald, container logging drivers, configured log files and accessible application logs.
7. **Network discovery**

   Interfaces, routes, DNS, listening ports, connection statistics and reachable dependencies.
8. **Permission discovery**

   Determine which resources and logs can actually be read.

The engine should distinguish between:

- Installed software
- Running software
- Reachable services
- Configured but inactive software
- Software detected but inaccessible
- Software whose presence could not be verified

For example, finding `kubectl` does not prove that a Kubernetes cluster is running. Finding Docker does not prove that any containers are running.

## **Step 4 — Classify the discovered environment**

Example discovery result:

**VPS: production-app-01**

Discovery complete

Operating system

**Ubuntu Linux**

Architecture

**x86_64**

CPU

**8 cores**

Memory

**16 GB**

**Detected components**

Docker Engine

Running

Nginx

Running

PostgreSQL

Running

Redis

Running

Kubernetes

Not detected

Node.js application

Running

**Discovered log sources**

- Docker container stdout/stderr
- Nginx access and error logs
- PostgreSQL logs
- System journal

  **Monitoring coverage**

  Example assessment
  # **78%**
  Host and container metrics are available. Application traces and internal business metrics are not instrumented.

The percentages are an example. Your real coverage score should be calculated from the telemetry sources that were actually verified.

## **Step 5 — Generate a monitoring plan**

Do not immediately install every exporter you know.

Generate a plan based on discovery.

For example:

| Discovered component | Proposed integration        | Data                            |
| -------------------- | --------------------------- | ------------------------------- |
| Linux                | Node Exporter               | Host metrics                    |
| Docker               | cAdvisor                    | Container metrics               |
| Docker               | Fluent Bit                  | Container logs                  |
| Nginx                | Log collector + HTTP probes | Access/error logs, availability |
| PostgreSQL           | PostgreSQL Exporter         | Database metrics                |
| Redis                | Redis Exporter              | Cache metrics                   |
| Systemd              | journald collector          | Service logs                    |
| Network              | Blackbox Exporter           | DNS, TCP, HTTP checks           |

The plan must also show:

- What will be installed
- What is already available
- Which ports are needed
- Which permissions are needed
- Which configuration files will be modified
- Which data will be collected
- Estimated resource consumption
- Whether a service restart is required

**Require approval before making changes to the external server.**

For monitoring that can be done without installation, offer an agentless mode with its reduced coverage clearly indicated.

## **Step 6 — Approve and configure monitoring**

After approval:

1. Create the monitoring configuration.
2. Install or configure collectors.
3. Configure log collection.
4. Register the agent or scrape target.
5. Assign an identity to the server.
6. Connect it to the telemetry backend.
7. Verify telemetry ingestion.
8. Mark monitoring as active.

A successful SSH connection is not a successful monitoring setup. Require actual telemetry verification.

## **Step 7 — Continuous monitoring**

Your platform now continuously collects:

- Infrastructure metrics
- Docker metrics
- Kubernetes metrics
- System and application logs
- Network metrics
- Service availability
- Events and failures
- Database metrics where authorized

## **Step 8 — Detect problems and investigate**

When a problem occurs:

1. Detect an abnormal metric or failure event.
2. Identify the affected service.
3. Retrieve relevant logs.
4. Check container or process restarts.
5. Check dependencies such as databases.
6. Inspect recent deployment and configuration changes.
7. Correlate the evidence.
8. Create an incident or diagnostic finding.
9. Display likely causes and recommended actions.

Do not automatically restart, kill or modify an external workload unless the owner has explicitly enabled that remediation policy.

# **2. Backend architecture**

I would split this into the following backend modules. They can initially live in your existing backend as modular components; you do not need eight separate microservices.

| Module                    | Responsibility                                    |
| ------------------------- | ------------------------------------------------- |
| `external-infrastructure` | Server registration and lifecycle                 |
| `connection-manager`      | SSH and agent connectivity                        |
| `discovery-engine`        | OS, runtime and application discovery             |
| `inventory-manager`       | Discovered resources and relationships            |
| `monitoring-planner`      | Generate monitoring installation plans            |
| `agent-manager`           | Agent installation, upgrade and removal           |
| `collector-manager`       | Configure metrics and log collection              |
| `observability-service`   | Metrics, logs and traces                          |
| `health-engine`           | Health checks and anomaly detection               |
| `alerting-service`        | Alert rules, notifications and incidents          |
| `diagnostic-engine`       | Failure correlation and root-cause assistance     |
| `audit-service`           | Record access, changes and administrative actions |

A useful design decision: discovery and installation should be asynchronous jobs. SSH commands and collector installation can take time. Your API should return a job ID and expose job progress rather than holding an HTTP request open.

# **3. Complete backend API inventory**

Suggested base path:

`/api/v1`

I would organize the endpoints into these groups.

## **A. External server management**

Prefix: `/external-servers`

| Method | Endpoint                                          | Purpose                 |
| ------ | ------------------------------------------------- | ----------------------- |
| POST   | `/external-servers`                               | Register a server       |
| GET    | `/external-servers`                               | List registered servers |
| GET    | `/external-servers/{serverId}`                    | Server details          |
| PATCH  | `/external-servers/{serverId}`                    | Update metadata         |
| DELETE | `/external-servers/{serverId}`                    | Remove registration     |
| POST   | `/external-servers/{serverId}/connect`            | Test connection         |
| GET    | `/external-servers/{serverId}/connection`         | Connection status       |
| POST   | `/external-servers/{serverId}/disconnect`         | Disconnect session      |
| POST   | `/external-servers/{serverId}/credentials/rotate` | Rotate credentials      |
| GET    | `/external-servers/{serverId}/activity`           | Server activity history |

## **B. Connection management**

Prefix: `/connections`

| Method | Endpoint                                  | Purpose                      |
| ------ | ----------------------------------------- | ---------------------------- |
| POST   | `/connections/ssh/test`                   | Test SSH connectivity        |
| POST   | `/connections/ssh/validate-host-key`      | Verify host identity         |
| POST   | `/connections/agents/register`            | Register an existing agent   |
| GET    | `/connections/{connectionId}`             | Connection details           |
| GET    | `/connections/{connectionId}/health`      | Connection health            |
| POST   | `/connections/{connectionId}/reconnect`   | Reconnect                    |
| DELETE | `/connections/{connectionId}`             | Revoke connection            |
| GET    | `/connections/{connectionId}/permissions` | Inspect granted capabilities |

Do not put private keys or passwords in ordinary server records. Use a secrets manager reference, and redact credentials from all logs and job output.

## **C. Discovery engine**

Prefix: `/discovery`

| Method | Endpoint                          | Purpose                      |
| ------ | --------------------------------- | ---------------------------- |
| POST   | `/discovery`                      | Start full discovery         |
| GET    | `/discovery`                      | List discovery jobs          |
| GET    | `/discovery/{jobId}`              | Discovery job details        |
| GET    | `/discovery/{jobId}/status`       | Job progress                 |
| GET    | `/discovery/{jobId}/results`      | Full discovery results       |
| POST   | `/discovery/{jobId}/retry`        | Retry failed discovery       |
| POST   | `/discovery/{jobId}/cancel`       | Cancel discovery             |
| GET    | `/discovery/{jobId}/capabilities` | Detected server capabilities |
| GET    | `/discovery/{jobId}/permissions`  | Permission assessment        |
| GET    | `/discovery/{jobId}/warnings`     | Discovery limitations        |

Discovery should be broken into independently executable probes, so failure to inspect Kubernetes does not prevent host and Docker discovery from succeeding.

## **D. Operating system and host inventory**

Prefix: `/inventory/hosts`

| Method | Endpoint                                  | Purpose              |
| ------ | ----------------------------------------- | -------------------- |
| GET    | `/inventory/hosts/{serverId}`             | Host information     |
| GET    | `/inventory/hosts/{serverId}/cpu`         | CPU inventory        |
| GET    | `/inventory/hosts/{serverId}/memory`      | Memory inventory     |
| GET    | `/inventory/hosts/{serverId}/disks`       | Disk inventory       |
| GET    | `/inventory/hosts/{serverId}/filesystems` | Filesystem inventory |
| GET    | `/inventory/hosts/{serverId}/interfaces`  | Network interfaces   |
| GET    | `/inventory/hosts/{serverId}/routes`      | Network routes       |
| GET    | `/inventory/hosts/{serverId}/ports`       | Listening ports      |
| GET    | `/inventory/hosts/{serverId}/processes`   | Process inventory    |
| GET    | `/inventory/hosts/{serverId}/services`    | Systemd services     |
| GET    | `/inventory/hosts/{serverId}/packages`    | Installed packages   |

## **E. Runtime and container discovery**

Prefix: `/inventory/runtimes`

| Method | Endpoint                                    | Purpose                  |
| ------ | ------------------------------------------- | ------------------------ |
| GET    | `/inventory/runtimes`                       | Detected runtimes        |
| GET    | `/inventory/runtimes/{serverId}`            | Runtime details          |
| GET    | `/inventory/runtimes/{serverId}/docker`     | Docker information       |
| GET    | `/inventory/runtimes/{serverId}/containers` | Container inventory      |
| GET    | `/inventory/runtimes/{serverId}/images`     | Image inventory          |
| GET    | `/inventory/runtimes/{serverId}/networks`   | Docker network inventory |
| GET    | `/inventory/runtimes/{serverId}/volumes`    | Docker volume inventory  |
| GET    | `/inventory/runtimes/{serverId}/containerd` | containerd information   |
| GET    | `/inventory/runtimes/{serverId}/podman`     | Podman information       |

## **F. Kubernetes discovery**

Prefix: `/inventory/kubernetes`

| Method | Endpoint                                                      | Purpose             |
| ------ | ------------------------------------------------------------- | ------------------- |
| GET    | `/inventory/kubernetes/clusters`                              | Discovered clusters |
| GET    | `/inventory/kubernetes/clusters/{clusterId}`                  | Cluster information |
| GET    | `/inventory/kubernetes/clusters/{clusterId}/nodes`            | Nodes               |
| GET    | `/inventory/kubernetes/clusters/{clusterId}/namespaces`       | Namespaces          |
| GET    | `/inventory/kubernetes/clusters/{clusterId}/pods`             | Pods                |
| GET    | `/inventory/kubernetes/clusters/{clusterId}/deployments`      | Deployments         |
| GET    | `/inventory/kubernetes/clusters/{clusterId}/services`         | Services            |
| GET    | `/inventory/kubernetes/clusters/{clusterId}/ingresses`        | Ingresses           |
| GET    | `/inventory/kubernetes/clusters/{clusterId}/events`           | Kubernetes events   |
| GET    | `/inventory/kubernetes/clusters/{clusterId}/storage`          | Storage resources   |
| GET    | `/inventory/kubernetes/clusters/{clusterId}/network-policies` | Network policies    |

These are your platform's inventory APIs, not direct Kubernetes API replacements. The backend obtains their data using authorized Kubernetes access.

## **G. Application and service discovery**

Prefix: `/inventory/applications`

| Method | Endpoint                                                | Purpose                         |
| ------ | ------------------------------------------------------- | ------------------------------- |
| GET    | `/inventory/applications`                               | Discovered applications         |
| GET    | `/inventory/applications/{applicationId}`               | Application details             |
| GET    | `/inventory/applications/{applicationId}/processes`     | Application processes           |
| GET    | `/inventory/applications/{applicationId}/dependencies`  | Detected dependencies           |
| GET    | `/inventory/applications/{applicationId}/ports`         | Application ports               |
| GET    | `/inventory/applications/{applicationId}/log-sources`   | Discovered log sources          |
| GET    | `/inventory/applications/{applicationId}/health-checks` | Available health checks         |
| POST   | `/inventory/applications/{applicationId}/health-checks` | Configure health check          |
| GET    | `/inventory/applications/{applicationId}/technology`    | Runtime and framework detection |

## **H. Monitoring plan management**

Prefix: `/monitoring-plans`

| Method | Endpoint                               | Purpose                      |
| ------ | -------------------------------------- | ---------------------------- |
| POST   | `/monitoring-plans/generate`           | Generate plan from discovery |
| GET    | `/monitoring-plans`                    | List plans                   |
| GET    | `/monitoring-plans/{planId}`           | Plan details                 |
| PATCH  | `/monitoring-plans/{planId}`           | Modify plan                  |
| POST   | `/monitoring-plans/{planId}/validate`  | Validate requirements        |
| POST   | `/monitoring-plans/{planId}/approve`   | Approve installation         |
| POST   | `/monitoring-plans/{planId}/reject`    | Reject plan                  |
| POST   | `/monitoring-plans/{planId}/execute`   | Execute approved plan        |
| GET    | `/monitoring-plans/{planId}/execution` | Installation progress        |
| POST   | `/monitoring-plans/{planId}/rollback`  | Revert managed changes       |

A plan should be versioned. If the discovery result changes between approval and execution, validate the plan again.

## **I. Agent management**

Prefix: `/agents`

| Method | Endpoint                      | Purpose                    |
| ------ | ----------------------------- | -------------------------- |
| GET    | `/agents`                     | List agents                |
| GET    | `/agents/{agentId}`           | Agent details              |
| POST   | `/agents/enrollment-tokens`   | Generate enrollment token  |
| POST   | `/agents/register`            | Agent registration         |
| GET    | `/agents/{agentId}/health`    | Agent health               |
| GET    | `/agents/{agentId}/version`   | Agent version              |
| POST   | `/agents/{agentId}/upgrade`   | Upgrade agent              |
| POST   | `/agents/{agentId}/restart`   | Restart agent              |
| POST   | `/agents/{agentId}/config`    | Update agent configuration |
| GET    | `/agents/{agentId}/config`    | Read agent configuration   |
| POST   | `/agents/{agentId}/uninstall` | Uninstall agent            |
| POST   | `/agents/{agentId}/revoke`    | Revoke agent identity      |

Agent enrollment tokens should be short-lived, single-use and scoped to a specific server or onboarding operation.

## **J. Collector management**

Prefix: `/collectors`

| Method | Endpoint                              | Purpose                      |
| ------ | ------------------------------------- | ---------------------------- |
| GET    | `/collectors`                         | List collectors              |
| GET    | `/collectors/{collectorId}`           | Collector details            |
| POST   | `/collectors`                         | Register collector           |
| GET    | `/collectors/{collectorId}/status`    | Collection status            |
| POST   | `/collectors/{collectorId}/configure` | Configure collection         |
| GET    | `/collectors/{collectorId}/config`    | Get collection configuration |
| POST   | `/collectors/{collectorId}/validate`  | Validate configuration       |
| POST   | `/collectors/{collectorId}/restart`   | Restart collector            |
| GET    | `/collectors/{collectorId}/targets`   | Monitored targets            |
| GET    | `/collectors/{collectorId}/errors`    | Collector errors             |

## **K. Log management**

Prefix: `/observability/logs`

| Method | Endpoint                                 | Purpose              |
| ------ | ---------------------------------------- | -------------------- |
| GET    | `/observability/logs`                    | Search logs          |
| POST   | `/observability/logs/query`              | Advanced log query   |
| GET    | `/observability/logs/tail`               | Live log stream      |
| GET    | `/observability/logs/sources`            | Log source inventory |
| GET    | `/observability/logs/sources/{sourceId}` | Log source details   |
| POST   | `/observability/logs/sources`            | Register log source  |
| PATCH  | `/observability/logs/sources/{sourceId}` | Update source        |
| DELETE | `/observability/logs/sources/{sourceId}` | Remove source        |
| GET    | `/observability/logs/labels`             | Available labels     |
| GET    | `/observability/logs/fields`             | Discover log fields  |
| GET    | `/observability/logs/errors`             | Error log search     |

The backend should support filters for:

- Server and application
- Container and pod
- Namespace and environment
- Severity and error type
- Time range
- Text search
- Trace ID
- Deployment ID

Use Loki as the storage/query backend, and return paginated results or a streaming response for live logs.

## **L. Metrics management**

Prefix: `/observability/metrics`

| Method | Endpoint                                    | Purpose                   |
| ------ | ------------------------------------------- | ------------------------- |
| GET    | `/observability/metrics/catalog`            | Available metrics         |
| GET    | `/observability/metrics/query`              | Instant metric query      |
| POST   | `/observability/metrics/query`              | Complex metric query      |
| POST   | `/observability/metrics/query-range`        | Historical metrics        |
| GET    | `/observability/metrics/targets`            | Scrape targets            |
| GET    | `/observability/metrics/targets/{targetId}` | Target details            |
| GET    | `/observability/metrics/health`             | Metrics collection health |
| GET    | `/observability/metrics/coverage`           | Monitoring coverage       |
| GET    | `/observability/metrics/recording-rules`    | Recording rules           |
| GET    | `/observability/metrics/available-labels`   | Metric labels             |

## **M. Network monitoring**

Prefix: `/observability/network`

| Method | Endpoint                                         | Purpose                  |
| ------ | ------------------------------------------------ | ------------------------ |
| GET    | `/observability/network/interfaces`              | Interface inventory      |
| GET    | `/observability/network/interfaces/{id}/metrics` | Interface traffic        |
| GET    | `/observability/network/connections`             | Connection inventory     |
| GET    | `/observability/network/ports`                   | Listening ports          |
| GET    | `/observability/network/dns`                     | DNS checks               |
| GET    | `/observability/network/probes`                  | Connectivity probes      |
| POST   | `/observability/network/probes`                  | Create probe             |
| GET    | `/observability/network/flows`                   | Network flow data        |
| GET    | `/observability/network/errors`                  | Network errors and drops |
| GET    | `/observability/network/latency`                 | Network latency          |
| GET    | `/observability/network/routes`                  | Route information        |

Network flow visibility requires a suitable source such as eBPF, Cilium Hubble, NetFlow or IPFIX. It cannot be reconstructed completely from ordinary SSH access.

## **N. Health and availability**

Prefix: `/health-monitoring`

| Method | Endpoint                                 | Purpose                       |
| ------ | ---------------------------------------- | ----------------------------- |
| GET    | `/health-monitoring/overview`            | Overall infrastructure health |
| GET    | `/health-monitoring/servers/{id}`        | Server health                 |
| GET    | `/health-monitoring/services/{id}`       | Application health            |
| GET    | `/health-monitoring/containers/{id}`     | Container health              |
| GET    | `/health-monitoring/clusters/{id}`       | Cluster health                |
| GET    | `/health-monitoring/dependencies/{id}`   | Dependency health             |
| GET    | `/health-monitoring/checks`              | Health check inventory        |
| POST   | `/health-monitoring/checks`              | Create health check           |
| PATCH  | `/health-monitoring/checks/{id}`         | Update health check           |
| GET    | `/health-monitoring/checks/{id}/results` | Check history                 |

## **O. Alerts and incidents**

Prefix: `/alerts` and `/incidents`

| Method | Endpoint                           | Purpose           |
| ------ | ---------------------------------- | ----------------- |
| GET    | `/alerts`                          | List alerts       |
| GET    | `/alerts/{alertId}`                | Alert details     |
| GET    | `/alerts/rules`                    | Alert rules       |
| POST   | `/alerts/rules`                    | Create rule       |
| PATCH  | `/alerts/rules/{ruleId}`           | Update rule       |
| DELETE | `/alerts/rules/{ruleId}`           | Delete rule       |
| POST   | `/alerts/{alertId}/acknowledge`    | Acknowledge       |
| POST   | `/alerts/{alertId}/silence`        | Silence           |
| GET    | `/incidents`                       | List incidents    |
| GET    | `/incidents/{incidentId}`          | Incident details  |
| POST   | `/incidents`                       | Create incident   |
| PATCH  | `/incidents/{incidentId}`          | Update incident   |
| POST   | `/incidents/{incidentId}/resolve`  | Resolve incident  |
| GET    | `/incidents/{incidentId}/timeline` | Incident timeline |

## **P. Diagnostic and troubleshooting engine**

Prefix: `/diagnostics`

| Method | Endpoint                                           | Purpose                   |
| ------ | -------------------------------------------------- | ------------------------- |
| POST   | `/diagnostics/investigate`                         | Start investigation       |
| GET    | `/diagnostics/investigations`                      | List investigations       |
| GET    | `/diagnostics/investigations/{id}`                 | Investigation results     |
| GET    | `/diagnostics/investigations/{id}/evidence`        | Supporting evidence       |
| GET    | `/diagnostics/investigations/{id}/timeline`        | Correlated events         |
| GET    | `/diagnostics/investigations/{id}/recommendations` | Suggested actions         |
| POST   | `/diagnostics/investigations/{id}/feedback`        | Record developer feedback |
| POST   | `/diagnostics/investigations/{id}/recheck`         | Re-run checks             |
| GET    | `/diagnostics/root-causes`                         | Root-cause findings       |
| GET    | `/diagnostics/dependencies/{id}/impact`            | Dependency impact         |

An investigation should return structured evidence rather than just an AI-generated paragraph.

## **Q. Monitoring integrations and coverage**

Prefix: `/monitoring`

| Method | Endpoint                               | Purpose                |
| ------ | -------------------------------------- | ---------------------- |
| GET    | `/monitoring/integrations`             | Available integrations |
| GET    | `/monitoring/integrations/{id}`        | Integration details    |
| GET    | `/monitoring/integrations/{id}/status` | Integration health     |
| GET    | `/monitoring/coverage`                 | Overall coverage       |
| GET    | `/monitoring/coverage/{serverId}`      | Server coverage        |
| GET    | `/monitoring/recommendations`          | Missing integrations   |
| GET    | `/monitoring/data-retention`           | Retention policies     |
| PATCH  | `/monitoring/data-retention`           | Update retention       |

## **R. Audit and operational history**

Prefix: `/audit`

| Method | Endpoint                                 | Purpose                |
| ------ | ---------------------------------------- | ---------------------- |
| GET    | `/audit/external-servers/{serverId}`     | Server audit history   |
| GET    | `/audit/discovery/{jobId}`               | Discovery audit        |
| GET    | `/audit/agent-actions/{agentId}`         | Agent activity         |
| GET    | `/audit/collector-actions/{collectorId}` | Collector activity     |
| GET    | `/audit/remote-commands`                 | Remote command history |
| GET    | `/audit/monitoring-changes`              | Configuration changes  |

# **4. How the APIs work together**

The endpoints above are not independent CRUD operations. They form a workflow.

Here is the actual request sequence when a new server is onboarded:

A single onboarding operation may launch several discovery tasks. For example, if Docker is unavailable but OS discovery succeeds, do not fail the entire operation.

## **Example API sequence**

| Order | Request                                | Result               |
| ----- | -------------------------------------- | -------------------- |
| 1     | `POST /external-servers`               | Server ID            |
| 2     | `POST /external-servers/{id}/connect`  | Connection job       |
| 3     | `POST /discovery`                      | Discovery job        |
| 4     | `GET /discovery/{jobId}/results`       | Discovered resources |
| 5     | `POST /monitoring-plans/generate`      | Monitoring plan      |
| 6     | `POST /monitoring-plans/{id}/approve`  | Approved plan        |
| 7     | `POST /monitoring-plans/{id}/execute`  | Installation job     |
| 8     | `GET /monitoring-plans/{id}/execution` | Execution result     |
| 9     | `GET /monitoring/coverage/{serverId}`  | Verified coverage    |
| 10    | `GET /health-monitoring/servers/{id}`  | Current health       |

# **5. Database entities you will need**

Inspect your existing schemas before adding these. These are proposed logical entities.

| Entity                      | Purpose                                        |
| --------------------------- | ---------------------------------------------- |
| `external_servers`          | Server registration                            |
| `server_connections`        | SSH/agent connection metadata                  |
| `server_credentials`        | Secret-manager references                      |
| `discovery_jobs`            | Discovery executions                           |
| `discovery_results`         | Discovery results                              |
| `discovered_resources`      | Hosts, processes, runtimes and services        |
| `resource_relationships`    | Application-to-container-to-host relationships |
| `discovered_log_sources`    | Log files, journals and container sources      |
| `monitoring_plans`          | Generated monitoring plans                     |
| `monitoring_plan_items`     | Individual integrations and changes            |
| `monitoring_approvals`      | Owner approvals                                |
| `monitoring_jobs`           | Installation and configuration jobs            |
| `monitoring_agents`         | Agent registration and status                  |
| `monitoring_collectors`     | Collector inventory                            |
| `collector_configurations`  | Collector configurations and versions          |
| `monitoring_targets`        | Metrics scrape targets                         |
| `health_checks`             | Configured checks                              |
| `health_check_results`      | Check history                                  |
| `alerts`                    | Alert state                                    |
| `incidents`                 | Incident lifecycle                             |
| `diagnostic_investigations` | Troubleshooting runs                           |
| `diagnostic_evidence`       | Logs, metrics and events supporting findings   |
| `audit_events`              | Administrative and remote actions              |

For high-volume metrics, logs and traces, use the appropriate observability storage backends instead of putting every telemetry record in your relational database.

## **6. Resource relationship model**

This is particularly important for making troubleshooting useful.

You need to know which application belongs to which container, which container belongs to which host, and which dependencies that application uses.

Use stable resource IDs and relationships rather than relying only on names, IP addresses or container IDs, which can change.

# **7. Critical implementation requirements**

There are several things I would enforce from the beginning.

**1. Discovery must be read-only by default.**

Discovery can inspect the server but must not install software, change configuration, restart services or alter firewall rules without approval.

**2. Support partial discovery.**

If the monitoring account can inspect Linux but cannot access Docker, record Docker as inaccessible. Do not classify it as absent.

**3. Make remote access safe.**

Use SSH host-key verification, encrypted secret storage, least privilege, command allowlists, audit records and short-lived agent enrollment tokens. Never expose an unrestricted remote shell through your public API.

**4. Protect log data.**

Logs may contain credentials, authorization headers, personal data or database connection strings. Apply redaction, access controls, retention limits and tenant isolation before exposing logs in the portal.

**5. Verify telemetry.**

Do not mark monitoring active merely because a collector installed successfully. Verify that it is reporting metrics and that expected log sources are producing data.

**6. Track monitoring coverage.**

For each server, report which capabilities are available, unavailable, unsupported or permission-restricted.

**7. Keep monitoring separate from remediation.**

Finding a failing process and restarting it are different permissions. Monitoring should not imply permission to modify the external server.

# **8. Additional APIs I would include before calling this complete**

The inventory above is a strong core, but I would add these to make the observability module more complete.

### **Distributed tracing**

Prefix: `/observability/traces`

| Method | Endpoint                                | Purpose                    |
| ------ | --------------------------------------- | -------------------------- |
| GET    | `/observability/traces`                 | Search traces              |
| GET    | `/observability/traces/{traceId}`       | Trace details              |
| GET    | `/observability/traces/{traceId}/spans` | Trace spans                |
| GET    | `/observability/traces/services`        | Services seen in traces    |
| GET    | `/observability/traces/dependencies`    | Trace-derived dependencies |

These work when instrumentation exists. Do not promise distributed traces for uninstrumented applications.

### **Dashboards**

Prefix: `/dashboards`

| Method | Endpoint                     | Purpose             |
| ------ | ---------------------------- | ------------------- |
| GET    | `/dashboards`                | List dashboards     |
| POST   | `/dashboards`                | Create dashboard    |
| GET    | `/dashboards/{id}`           | Dashboard details   |
| PATCH  | `/dashboards/{id}`           | Update dashboard    |
| DELETE | `/dashboards/{id}`           | Delete dashboard    |
| POST   | `/dashboards/{id}/duplicate` | Duplicate dashboard |

### **SLO management**

Prefix: `/slos`

| Method | Endpoint                  | Purpose                |
| ------ | ------------------------- | ---------------------- |
| GET    | `/slos`                   | List SLOs              |
| POST   | `/slos`                   | Create SLO             |
| GET    | `/slos/{id}`              | SLO details            |
| PATCH  | `/slos/{id}`              | Update SLO             |
| GET    | `/slos/{id}/history`      | Historical performance |
| GET    | `/slos/{id}/error-budget` | Error budget status    |

### **Background job management**

Prefix: `/jobs`

| Method | Endpoint            | Purpose              |
| ------ | ------------------- | -------------------- |
| GET    | `/jobs`             | List background jobs |
| GET    | `/jobs/{id}`        | Job details          |
| GET    | `/jobs/{id}/events` | Execution events     |
| GET    | `/jobs/{id}/logs`   | Job execution logs   |
| POST   | `/jobs/{id}/cancel` | Cancel job           |
| POST   | `/jobs/{id}/retry`  | Retry job            |

This is useful because discovery, installation, agent upgrades and diagnostic investigations are all long-running operations.

# **9. Recommended implementation order**

Don't implement all endpoints simultaneously. Build a working end-to-end flow first.

## **Implementation roadmap**

1. **Phase 1 — External server onboarding**

   P0

   Server registry, credentials, SSH connectivity, host-key verification and connection jobs.
2. **Phase 2 — Automatic discovery**

   P0

   OS, CPU, memory, disk, processes, Docker, Kubernetes, applications and log-source discovery.
3. **Phase 3 — Monitoring plan**

   P0

   Integration selection, permissions, installation preview and approval workflow.
4. **Phase 4 — Metrics and logs**

   P0

   Node Exporter, cAdvisor, Fluent Bit, Prometheus and Loki integration.
5. **Phase 5 — Health and alerting**

   P1

   Application availability, resource thresholds, log-based alerts and incident lifecycle.
6. **Phase 6 — Troubleshooting**

   P1

   Correlate logs, metrics, events, dependencies and deployment history.
7. **Phase 7 — Advanced observability**

   P2

   Distributed traces, eBPF, network flows, SLOs and AI-assisted diagnosis.

## **10. Final API scope**

The core inventory above contains approximately **180 proposed backend endpoints**. The additional tracing, dashboard, SLO and job APIs add another 20.

Recommended initial API specification

# **200**

**Proposed backend endpoints**

Approximate inventory across onboarding, discovery, inventory, monitoring, observability, alerting and diagnostics. Some may be combined or implemented through shared handlers.

My recommendation is to implement the first four phases before building the diagnostic engine. You need reliable discovery and reliable telemetry first; otherwise, troubleshooting will produce misleading results.

**One architectural decision I would preserve throughout:** your platform must be able to onboard an unknown server, discover its actual environment, and provide useful host, container and application logs without requiring the application owner to change application code. Instrumentation should improve observability, not be a prerequisite for it.
