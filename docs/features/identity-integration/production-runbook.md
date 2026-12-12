# Identity Integration — Production Handling & Go-Live Gates

## Production handling

The one number that matters most is revocation lag: time from the IdP suspending someone to that person having zero platform access.

### SLIs (targets are `cfg.*`, owned by security)

| SLI | Target |
| --- | --- |
| Revocation lag (signal path) | ≤ `cfg.revoke.signal_lag` |
| Revocation lag (reconciliation path) | ≤ `cfg.recon.interval` + processing |
| Sign-in success rate (excluding user error) | ≥ `cfg.signin.success` |
| Static credentials in use | 0 |
| Providers without attribute condition | 0 |
| Role bindings without approved mapping | 0 |
| Break-glass uses without review | 0 |

### Alerts

- **PAGE security:** provider condition missing or changed; unsigned/foreign signal accepted; break-glass used; privileged leaver caught only by reconciliation; key or static token found.
- **PAGE platform:** IdP unreachable beyond `cfg.idp.outage_after`; session store down; reconciliation guard tripped; JWKS refresh failing.
- **TICKET:** mapping orphaned by group deletion; shared-email accounts; clock skew warnings.

```text
RUNBOOK TREE — SUSPECTED COMPROMISED ACCOUNT
Trigger: security report or anomaly on a person
├── POST /v1/users/{id}:suspend (platform-side, immediate)
├── Ask IdP admins to suspend at source; confirm signal received
├── Revoke PAM grants; remove from privileged groups
├── Query audit: actions by this identity in cfg.forensics.window
├── Any CI-trust or mapping created by this person? ──> review and revert
└── Restore only after IdP re-verification + security approval
```

```text
RUNBOOK TREE — IdP KEY ROTATION BREAKS SIGN-IN
Trigger: spike in 401 "unknown kid"
├── JWKS refresh succeeding?
│   ├── NO  ──> network / egress allowlist / TLS issue ──> fix path to IdP
│   └── YES ──> kid present in fresh JWKS?
│       ├── YES ──> cache not updated ──> force refresh, check rate limiter
│       └── NO  ──> tokens from another issuer? ──> check issuer config / attack
└── Never: disable signature verification or widen alg allowlist to recover
```

### Cadence and ownership

- **Daily:** revocation lag report; reconciliation diff; static credential scan.
- **Weekly:** new mappings and CI-trust rows reviewed by security.
- **Monthly:** leaver drill (suspend a test user, measure lag); break-glass access check.
- **Quarterly:** access review of every privileged mapping; validator negative-test refresh.
- **Owners:** platform (sign-in, validator, sessions, federation stacks), security (mappings, MFA, break-glass, providers), IdP admins (people, groups, signals).

## Roadmap and go-live gates

Machine identity ships first: it removes keys, which is the largest standing risk, and it doesn't depend on the IdP questions being answered.

```text
IDENTITY INTEGRATION — ROADMAP TREE (exit gates, no dates)
│
├── PHASE 0 — MACHINE IDENTITY [P0]
│   ├── Dedicated identity project; pools per provider; providers with conditions
│   ├── CI trust per repository ID + protected ref / environment (Terraform-generated)
│   ├── GKE workload identity per app per env; mesh identities
│   └── EXIT: zero keys and static tokens; fork-PR and foreign-org tokens rejected in drill
│
├── PHASE 1 — HUMAN SIGN-IN [P0]
│   ├── OIDC code + PKCE; shared validator with negative tests; server-side sessions
│   ├── (iss, sub) keying; PENDING_APPROVAL for unknown users; no domain auto-join
│   └── EXIT: validator rejects every case in the negative suite
│
├── PHASE 2 — LIFECYCLE & ROLES [P0]
│   ├── SCIM endpoints; reconciliation with minimum-ratio guard
│   ├── Group-ID → role mappings with security approval; eviction
│   └── EXIT: leaver drill meets cfg.revoke targets on both paths
│
├── PHASE 3 — FAST REVOCATION & STEP-UP [P1]
│   ├── Back-channel logout and/or Shared Signals (CAEP)
│   ├── Step-up with phishing-resistant factors; PAM integration
│   └── EXIT: signal-path lag within cfg.revoke.signal_lag; privileged action without step-up blocked
│
└── PHASE 4 — BREAK-GLASS & AGENTS [P1]
    ├── Two-person break-glass with hardware keys
    ├── Agent identities with delegation records (if Q-I12)
    └── EXIT: IdP-outage drill completed; agent-for-revoked-person drill denied
```

**Go-live gates**

- [ ] Q-I01 to Q-I04 answered in writing
- [ ] ID-01 to ID-15 enforced with detection
- [ ] Leaver drill and IdP-outage drill passed
- [ ] Permission email answered by IdP and org admins

## Sources checked

| Claim used in this doc | Source |
| --- | --- |
| Use attribute conditions for multi-tenant providers like GitHub and Terraform Cloud; dedicated project for pools | [Google Cloud: Best practices for Workload Identity Federation](https://docs.cloud.google.com/iam/docs/best-practices-for-using-workload-identity-federation) |
| CI token claims (repository\_id, repository\_owner\_id), google.subject mapping, Workload Identity Pool Admin role | [Google Cloud: WIF with deployment pipelines](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines) |
| Prefer immutable IDs over names; one pool per external provider to avoid subject collisions | [Google Cloud blog: WIF for GitHub Actions and Terraform Cloud](https://cloud.google.com/blog/products/identity-security/secure-your-use-of-third-party-tools-with-identity-federation) |
| Access tokens default to 1 hour; up to 12 hours only with lifetime-extension org policy | [IAM Credentials: generateAccessToken](https://docs.cloud.google.com/iam/credentials/reference/rest/v1/projects.serviceAccounts/generateAccessToken) |
| Shared Signals Framework, CAEP and RISC approved as Final Specifications | [OpenID Foundation press release](https://openid.net/press-release-openid-foundation-finalizes-global-standards-for-real-time-identity-security/) |
| Back-Channel Logout is a Final OpenID specification; iGov profile exists as implementer's draft | [OpenID specifications](https://openid.net/developers/specs/) |
| Implicit grant deprecated; audience-restricted tokens (OAuth security BCP) | [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700.html) |
