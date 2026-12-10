// "What happens inside" each step, in step order, summarised from docs/features/<id>/ (diagrams and business rules).
export const FEATURE_DETAILS: Readonly<Record<string, ReadonlyArray<readonly string[]>>> = {
  "deployment-orchestrator": [
    ["You call POST /api/v1/deployments with an Idempotency-Key, so a retry never deploys twice.", "The body names the image digest, service, namespace, environment, port, replicas and strategy."],
    ["The handler binds tenant and user from your verified token.", "A pre-deploy governance hook must approve before the run starts."],
    ["Security gate: is the image allowed to run?", "Policy gate: does the request break a rule?", "Identity gate: may this caller deploy here?", "Any rejection marks the run FAILED and returns 403 or 422."],
    ["When every gate passes, the desired state is rendered as manifests.", "They are committed so Git holds exactly what should run."],
    ["The cluster rolls out the new version.", "You follow it with GET /api/v1/deployments/{id}."]
  ],
  "deployment-strategies": [
    ["A rollout plan lists traffic weights and the metric thresholds for each step.", "StartRollout creates an execution record in state INIT."],
    ["Canary replicas are scaled up.", "Nothing is routed until all of them report ready."],
    ["The traffic weight is set to the current step.", "The execution moves from ROUTING_STEP to ANALYZING."],
    ["Error rate and p99 latency are queried.", "A pass moves to the next weight; a fail moves to ABORTING."],
    ["On success the new revision becomes stable and gets 100% of traffic.", "On failure canary weight goes to 0 immediately, then canary pods are scaled to 0."]
  ],
  "gitops-reconciliation": [
    ["A change is proposed as manifests, never applied by hand."],
    ["A SHA-256 hash tree of the manifests is computed.", "They are pushed to main as a signed commit."],
    ["An app sync is triggered for the new commit.", "Argo CD fetches Git and compares it with what is live."],
    ["Only the differences are applied (Deployment, Service, cloud resources).", "The state is marked synchronized."],
    ["Live state is compared with Git again and again.", "A difference is reported as drift."]
  ],
  "environment-management": [
    ["POST /v1/environments creates a new environment or adopts an existing one."],
    ["The tenant quota is checked.", "A network range (/22) is reserved in the database, retrying if another tenant took it."],
    ["The environment and operation are saved as PROVISIONING.", "A regional KMS key and a private GKE cluster with workload identity are ensured.", "Terraform is generated with encrypted remote state."],
    ["The platform uses short-lived federated tokens, not stored keys.", "Elevated access is granted for a limited time and then expires."],
    ["A release must soak in one environment before moving to the next."]
  ],
  "infrastructure-as-code": [
    ["You ask for an outcome: a database, bucket, queue, cluster, network or cache.", "The same request shape works for AWS and Google Cloud.", "The cheapest compliant option is the default."],
    ["A plan is generated and checked against policy: required tags, encryption, no open networks, no broad roles."],
    ["The monthly cost of the plan is estimated and compared with the tenant budget."],
    ["Normal changes can be approved by the owner.", "Destroying data needs the data owner and security."],
    ["The approved plan is applied by a runner using a role limited to that kind of resource.", "Drift is checked on a schedule.", "Nothing is created outside code."]
  ],
  "kubernetes-workload-provisioning": [
    ["You send a tenant provisioning request, not YAML."],
    ["Deployment, Service and disruption budget manifests are rendered."],
    ["An admission gate enforces restricted pod security, default-deny networking and the service mesh."],
    ["Manifests go to Git; GitOps is the only writer to the cluster."],
    ["Cloud resources are bound: workload identity, private DNS record, database user.", "A ledger tracks them to find orphans and protect against deletion."]
  ],
  "autoscaling": [
    ["Traffic or queue depth grows."],
    ["For queues, the number of topic partitions is read first."],
    ["A maximum above the partition count is rejected (422): extra pods would sit idle."],
    ["The accepted scaling object is applied and owns the replica count."],
    ["Nodes are added when pods cannot be scheduled."]
  ],
  "disaster-recovery": [
    ["The primary region becomes unusable."],
    ["The failure is confirmed against the recovery plan."],
    ["POST /api/v1/dr/failovers returns 202: a second person must approve."],
    ["Old primary access is revoked and the fencing epoch is raised, so it cannot write again.", "The replica is promoted and reserved nodes are activated.", "Traffic switches to the recovery region; automatic fail-back is locked."],
    ["Every operation and drill leaves an evidence record."]
  ],
  "policy-as-code": [
    ["Each rule has an ID and a failure message."],
    ["Rules are versioned in Git and reviewed."],
    ["The same rules run in CI before merge."],
    ["Every rule is evaluated against the workload inside a trace span.", "A false result adds a violation.", "An evaluation error counts as a blocking violation: it fails closed."],
    ["The decision and violation count are recorded."]
  ],
  "image-security": [
    ["The image is identified by its digest."],
    ["Scan results are read from the registry's artifact analysis."],
    ["A Cosign signature or attestation is attached."],
    ["The signature is verified before admission, for every container in the pod."],
    ["Inventory records which images are running."]
  ],
  "role-based-access-control": [
    ["A signed token is issued with your subject, tenant and roles."],
    ["The signature and expiry are verified.", "The revocation list is checked; if it cannot be reached the request is refused (401)."],
    ["The request is enriched with context.", "Referenced change tickets are verified."],
    ["A policy sidecar is asked for a decision.", "If it is unavailable, built-in role rules decide the same way every time."],
    ["The result and policy version are written to an audit record."]
  ],
  "identity-integration": [
    ["People and groups come from your identity provider."],
    ["The login callback consumes a one-time state value, blocking replays.", "The code is exchanged with PKCE and the ID token verified against the provider's keys."],
    ["A federated session is minted and stored."],
    ["CI pipelines prove who they are with a signed claim matched to a trust policy."],
    ["Workloads are bound to cloud identities, so no keys are stored."]
  ],
  "secrets-management": [
    ["A certificate or secret is declared as a resource."],
    ["A signing request is generated; the private key stays in the cluster."],
    ["A private CA or ACME challenge signs it.", "The certificate and key are written to a Kubernetes secret."],
    ["The pod mounts the secret."],
    ["Expiry is checked and renewal starts at about two thirds of the lifetime."]
  ],
  "self-service-provisioning": [
    ["Your intent is recorded."],
    ["Names such as DNS records are reserved, with a cooldown after release."],
    ["Approval is recorded when required."],
    ["Steps run through a workflow that is safe to retry."],
    ["A sweeper, one pod elected leader, finds stalled intents and duplicate resources and pages."]
  ],
  "service-templates": [
    ["An author pushes a signed version tag.", "Signature, secret scan, symlink check and test renders must pass."],
    ["The version becomes ACTIVE and the previous one DEPRECATED."],
    ["Your parameters are validated; undefined variables are an error.", "Files are rendered in memory with safe defaults."],
    ["Policy checks and a sandbox build run, then the repo is created with a signed first commit.", "The workload is requested through the workload API."],
    ["The repo records which template version made it, so upgrades can be offered."]
  ],
  "service-catalog": [
    ["You POST the service description with an Idempotency-Key."],
    ["Content type, rate limit, token and permission are checked.", "The tenant in the body must match your token or it is refused (403)."],
    ["The record is saved with row level security for your tenant."],
    ["Dependencies between services are linked."],
    ["Searches only ever return your tenant's services."]
  ],
  "developer-portal": [
    ["You open the portal."],
    ["Sign-in uses OIDC with PKCE; there are no guest users."],
    ["Sensitive actions require signing in again and typing the resource name in production."],
    ["Your token is exchanged for one limited to the target API.", "An intent record is written first; if that fails, nothing happens."],
    ["The target API authorises you again and replies 202 with an operation ID."]
  ],
  "cost-allocation": [
    ["Cloud usage is billed to a billing account."],
    ["Each tenant's billing account is looked up with a 2 second deadline."],
    ["If the lookup fails or no account exists, the environment is quarantined: it fails closed."],
    ["Costs are shown per tenant."],
    ["Budgets are compared and approvals raised."]
  ],
  "platform-regime": [
    ["A regime sets key custody, audit retention and allowed regions."],
    ["It is stored per tenant with row level security."],
    ["A workload asks to be admitted."],
    ["The active policy is loaded.", "Encrypted secrets, KMS key and retention days are validated.", "Any violation blocks admission."],
    ["Compliant workloads proceed."]
  ],
  "platform-audit-trail": [
    ["Middleware or an outbox listener catches the action."],
    ["It records a time-ordered ID, actor, action, target and outcome.", "Secrets and personal data are masked."],
    ["Events are checked for tampering."],
    ["They are stored so they cannot be changed."],
    ["Auditors search by actor, resource or time."]
  ],
  "health-checks": [
    ["Dependency checkers are registered."],
    ["GET /api/v1/health evaluates the system."],
    ["Each dependency is inspected."],
    ["A failed dependency returns 503."],
    ["A healthy report returns 200."]
  ],
  "centralized-logs": [
    ["Your service writes a log line."],
    ["An agent tails it and adds namespace, pod, app and tenant."],
    ["A disk queue absorbs bursts.", "Secrets and card numbers are redacted.", "Over quota, DEBUG is dropped first; errors are kept."],
    ["Logs go to a per-tenant daily index.", "Old data moves from hot to warm to archive."],
    ["Lines are searchable within seconds."]
  ],
  "centralized-metrics": [
    ["Services expose /metrics."],
    ["They are scraped with a timeout; failures show as up = 0.", "High-cardinality labels such as user IDs are dropped."],
    ["Each tenant has a series limit.", "Old data is downsampled."],
    ["Alert rules are evaluated."],
    ["A rule must stay true before it fires, which avoids noisy pages."]
  ],
  "distributed-tracing": [
    ["A request without a trace header gets a new trace ID."],
    ["The W3C traceparent header is passed to every service and queued event."],
    ["Each service sends its spans asynchronously."],
    ["Spans wait briefly so the whole trace can be judged.", "Errors are always kept; normal traces are sampled at about 5%."],
    ["Traces are shown as one timeline and feed service graphs."]
  ],
  "slo-management": [
    ["A service declares a target such as 99.9% of requests succeeding over 30 days."],
    ["The success ratio is computed every minute."],
    ["Allowed errors minus actual errors gives the remaining budget."],
    ["Alerts fire when the budget burns too fast over several windows."],
    ["A spent budget slows or stops releases."]
  ],
  "incident-management": [
    ["Alerts arrive by webhook."],
    ["Alerts with the same fingerprint within 5 minutes join one incident."],
    ["Severity is scored and the on-call person paged."],
    ["Responders mitigate, for example by rolling back."],
    ["The timeline becomes the review."]
  ]
};
