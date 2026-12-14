# Infrastructure as Code — Permissions & Terraform Integration

## Permissions to request

AWS has the same shape as Google: you ask the organization's management-account owners for narrow, delegated pieces and never for the management account itself. The Google side is already covered in the Environment Management doc; this section adds AWS and the cost-specific asks.

```text
AWS PERMISSION REQUEST TREE
│
├── A. AWS ORGANIZATION OWNERS (management account)
│   ├── One-time setup they perform
│   │   ├── OUs: prod-class · nonprod-class · preview-class · platform
│   │   ├── SCPs on those OUs (regions, no IAM users/keys, protect logging, require tags)
│   │   ├── Platform accounts: runners/identity, state, security tooling, log archive
│   │   └── Activate cost allocation tag keys + account tags (management account only)
│   ├── Account vending: a role that may create accounts ONLY into the env-class OUs
│   │   └── or: they vend accounts on our API request (if they won't delegate)
│   ├── In every vended account (via StackSets / baseline they own):
│   │   ├── IAM OIDC trust for accounts.google.com
│   │   ├── Roles tf-network / tf-data / tf-compute / tf-iam / tf-readonly
│   │   │   └── trust: our runner GSA unique ID only; permissions boundary attached
│   │   └── Billing/cost read role for the cost engine
│   └── NOT requested: management-account access, OrganizationAccountAccessRole, AdministratorAccess
│
├── B. AWS BILLING / FINANCE
│   ├── Read access to Cost Explorer / cost and usage data for cost engine (read-only role)
│   ├── Budgets per account with notifications to platform
│   └── Commitments (savings plans) decided by finance, not by the platform
│
└── C. GOOGLE CLOUD (see Environment Management doc) + cost asks
    ├── Billing export to BigQuery (detailed) in allowed region
    └── Billing viewer on billing accounts for cost engine (read-only)
```

| Request | From | Scope | Why |
| --- | --- | --- | --- |
| OUs + SCPs per environment class | AWS org owners | Organization | Guardrails that hold even if the platform is bypassed |
| Account vending limited to env-class OUs | AWS org owners | Organization | Account per tenant per env, created via API |
| Baseline roles + Google OIDC trust in each account | AWS org owners | Each vended account | Keyless runner access, one role per stack kind |
| Permissions boundary on every platform-created role | AWS org owners | Each vended account | Caps what generated IAM can ever do |
| Cost allocation tags + account tags activated | AWS org owners | Management account | Per-tenant cost attribution |
| Cost read role | AWS billing | Management or billing account | Cost gate and reports |
| Billing export + billing viewer | Google billing admins | Billing accounts | Same for Google |

### Email to AWS organization owners

```text
Subject: AWS access request — [platform name] multi-cloud IaC (least privilege)

Hi [AWS org owners],

I'm the core developer of [platform name] for [project/agency]. The platform will
create tenant infrastructure in AWS through Terraform/OpenTofu, run from our GKE
runners with no stored AWS keys (Google workload identity → AWS STS web identity).

Requested (no management-account or administrator access):
1. OUs: [prod-class, nonprod-class, preview-class, platform] with SCPs:
   allowed regions [from B-1], deny IAM users/access keys, protect CloudTrail/Config,
   require tags [owner, cost-center, env, tenant, request-id].
2. Account vending into those OUs only, by a role we can call — or you vend on request.
3. In each vended account: IAM OIDC trust for accounts.google.com and roles
   [tf-network, tf-data, tf-compute, tf-iam, tf-readonly], each trusting only our
   runner identity [Google SA unique ID], with permissions boundary [name].
4. Activate cost allocation tag keys [list] and account tags in the management account.
5. Read-only access to cost data for our cost engine.

All changes go through reviewed plans with cost estimates and policy checks;
state is encrypted with our KMS key; every run is logged with a run ID.

Could you confirm by [date], or tell me what needs a different scope?

Thanks,
[name], [role], [contact]
```
