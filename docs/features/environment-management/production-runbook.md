# Environment Management — Production Handling & Go-Live Gates

## Production handling

The security boundary is checked continuously, not only at creation: drift in IAM, perimeters, regions or flows is treated as an incident.

### SLIs (targets are `cfg.*`)

| SLI | Target |
| --- | --- |
| Request → READY (static env) | ≤ `cfg.env.ready_static` |
| Request → READY (preview) | ≤ `cfg.env.ready_preview` |
| Rendered-vs-live drift (flows, perimeters, IAM) | 0 |
| Resources outside allowed regions | 0 |
| Standing privileged prod bindings | 0 |
| Service-account keys | 0 |
| Previews past reap\_at | 0 |
| Adoptions blocked with open findings older than `cfg.adopt.sla` | 0 |

### Alerts

- **PAGE security:** cross-class traffic attempt; unregistered perimeter or IAM rule; resource in disallowed region; key created; break-glass used; factory identity acting outside a request.
- **PAGE platform:** env creation stuck past `cfg.env.stuck`; reaper failing; external-IP resource found; registry signature failure.
- **TICKET:** flow expiring within `cfg.flow.warn`; IAM Recommender excess-permission findings; adoption findings.

```text
RUNBOOK TREE — DRIFT DETECTED
Trigger: rendered config ≠ live config
├── Which control? (perimeter rule · IAM binding · mesh policy · org policy)
├── Who changed it? (audit log principal)
│   ├── Platform identity via pipeline ──> registry bug; fix registry, re-render
│   ├── Human with PAM grant           ──> check justification; revert unless registered
│   └── Unknown / unexpected principal  ──> SEV-1 security; revert; rotate; investigate
├── Did the drift open a cross-env or cross-class path?
│   ├── YES ──> review flow logs for use during drift window; evidence record
│   └── NO  ──> revert and close
└── Re-render and verify zero drift
```

```text
RUNBOOK TREE — ENVIRONMENT STUCK IN PROVISIONING
Trigger: state not READY after cfg.env.stuck
├── Read ledger: last completed step
├── Step failed on quota / billing / API enablement?
│   ├── YES ──> fix cause; resume from that step (idempotent)
│   └── NO  ──> continue
├── Posture verify failed?
│   └── YES ──> show diff; fix baseline; re-verify (never mark READY manually)
└── Unrecoverable ──> retire cleanly; new request
```

### Cadence and ownership

- **Daily:** drift, region, key and external-IP scans; reaper report.
- **Weekly:** flow expiry review; adoption backlog.
- **Monthly:** IAM Recommender review; PAM entitlement review; perimeter dry-run review.
- **Quarterly:** cross-env penetration test (nonprod → prod attempts); break-glass drill.
- **Owners:** platform (API, factory, registry, reaper), security (perimeters, deny policies, flows, PAM), tenants (their environments and flow requests).

## Roadmap and go-live gates

The security boundary ships before any self-service; the template's "virtual environments via header routing" phase is left out, because sharing one runtime between environments weakens exactly the isolation this design depends on.

```text
ENVIRONMENT MANAGEMENT — ROADMAP TREE (exit gates, no dates)
│
├── PHASE 0 — BOUNDARY FIRST [P0]
│   ├── Folders per env class; org policies (regions, no keys, no external IPs)
│   ├── Deny policies on prod and nonprod folders; PAM entitlements
│   ├── Perimeters per class in dry-run, then enforced
│   ├── Shared VPC hosts per class and region set; no inter-class routes
│   └── EXIT: nonprod → prod penetration test fails at network, perimeter and IAM layers
│
├── PHASE 1 — REGISTRY & FACTORY [P0]
│   ├── Registry API (classes, types, environments) with versioning
│   ├── Project factory: create + adopt (quarantine, audit), billing link, baseline, verify
│   ├── Function-scoped platform identities; no Owner anywhere
│   └── EXIT: static env from scratch and an adopted project both reach READY with zero posture findings
│
├── PHASE 2 — DYNAMIC CONFIG & PROMOTION [P0]
│   ├── Renderer resolving all env values; hardcoding scans in CI and admission
│   ├── Promotion API with registry-defined gates and emergency path
│   └── EXIT: same digest promoted dev → staging → prod with zero env-specific literals in repos
│
├── PHASE 3 — CROSS-ENV FLOWS & MULTI-REGION [P1]
│   ├── Flow API rendering perimeter rules, IAM and mesh policy together, with expiry
│   ├── Add-region workflow (keys, subnets, clusters, cross-region mTLS)
│   └── EXIT: flow revoke removes all three controls; inter-region traffic verified internal + mTLS
│
└── PHASE 4 — PREVIEWS [P1]
    ├── Preview namespaces with TTL clamp, reaper, DNS-first teardown, identity-aware access
    └── EXIT: reopen-during-teardown drill and reaper-down drill pass
```

**Go-live gates**

- [ ] Q-01 to Q-04 answered in writing; Q-05 to Q-13 confirmed or overridden
- [ ] EM-01 to EM-15 enforced with detection
- [ ] Nonprod → prod penetration test passed
- [ ] Adoption of one real existing project completed end to end

## Sources checked

| Claim used in this doc | Source |
| --- | --- |
| Project IDs are permanent, 6–30 chars, never reusable even after deletion; don't put sensitive data in IDs; create needs `resourcemanager.projects.create` | [Resource Manager: Create projects](https://docs.cloud.google.com/resource-manager/docs/creating-managing-projects) |
| `projects.create` needs permission on the parent and doesn't attach billing | [Resource Manager API: projects.create](https://cloud.google.com/resource-manager/reference/rest/v1/projects/create) |
| Linking billing needs `billing.resourceAssociations.create` on the billing account and billing-assignment permission on the project; links can be locked | [Cloud Billing: Modify project billing](https://support.google.com/cloud/answer/6293499) |
| Shutdown leaves a 30-day DELETE\_REQUESTED window; some services delete data sooner | [Resource Manager: Delete and restore projects](https://docs.cloud.google.com/resource-manager/docs/delete-restore-projects) |
| Deny policies attach to org, folder or project and are inherited | [IAM: Deny policies](https://docs.cloud.google.com/iam/docs/deny-overview) |
| New orgs enforce no-key constraints by default; PAM is GA | [IAM release notes](https://docs.cloud.google.com/iam/docs/release-notes) |
| Deny policies plus PAM for exceptions; org policies as preventive guardrails | [Google Cloud blog: IAM Deny and Org Policies](https://cloud.google.com/blog/products/identity-security/just-say-no-build-defense-in-depth-with-iam-deny-and-org-policies) |
| A project can be in one perimeter; cross-perimeter needs ingress/egress rules; dry-run logs without blocking | [VPC Service Controls: Service perimeters](https://docs.cloud.google.com/vpc-service-controls/docs/service-perimeters) |
| Keep perimeter designs simple; avoid multiple bridges; no route to the non-restricted VIP | [VPC Service Controls: Architect perimeters](https://docs.cloud.google.com/vpc-service-controls/docs/architect-perimeters) |
| VM-to-VM traffic within and across peered VPCs is encrypted; external-IP VM connections aren't automatically encrypted | [Google Cloud: Encryption in transit](https://docs.cloud.google.com/security/encryption-in-transit) |

**Added with the permissions, Terraform and REST sections.**

| Claim used in this doc | Source |
| --- | --- |
| `generateAccessToken` endpoint on iamcredentials.googleapis.com; disabling that API disables IAM API | [IAM Credentials API reference](https://docs.cloud.google.com/iam/docs/reference/credentials/rest) |
| Impersonation needs Service Account Token Creator on the target account | [IAM: Create short-lived credentials](https://docs.cloud.google.com/iam/docs/create-short-lived-credentials-direct) |
| STS token exchange endpoint and request fields for Workload Identity Federation | [Example STS exchange (gist)](https://gist.github.com/wvanderdeijl/28c736b55f7977baae1cf5d3f9aee377) |
| batchEnable is atomic, project-number parent, maximum 20 services, minimum 2 | [Service Usage: services.batchEnable](https://docs.cloud.google.com/service-usage/docs/reference/rest/v1beta1/services/batchEnable) |
| IAM read-modify-write with etag; 409 ABORTED on conflict; re-read rather than resend | [Update IAM policies using optimistic concurrency](https://docs.cloud.google.com/swift/optimistic-concurrency-control-iam) |
| Role names: Project Creator, Billing Account User, Org Policy Admin, Shared VPC Admin, Logs Configuration Writer | [Recommended IAM groups](https://docs.cloud.google.com/docs/security/security-best-practices-genai/recommended-iam-groups) |
| Shared VPC Admin granted at org or folder holding host projects | [IAM roles for networking job functions](https://docs.cloud.google.com/iam/docs/job-functions/networking) |
| Access Context Manager Admin / Editor / Reader roles | [VPC Service Controls: Access control with IAM](https://docs.cloud.google.com/vpc-service-controls/docs/access-control) |
| GCS backend supports state locking, versioning recommended, KMS key option, accepts an access token | [Terraform: gcs backend](https://developer.hashicorp.com/terraform/language/backend/gcs) |
