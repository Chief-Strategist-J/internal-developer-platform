# Identity Integration — Invariants, Edge Cases & Failure Points

## Invariants

Fifteen invariants; ID-01 to ID-05 are the ones attackers target first.

| ID | Invariant | Enforce | Detect | Production handling |
| --- | --- | --- | --- | --- |
| ID-01 | Every federation provider on a multi-tenant issuer has an attribute condition on immutable owner ID | Terraform plan check; posture REST check | Provider without condition (target 0) | PAGE security; disable provider until fixed |
| ID-02 | Users keyed by (issuer, subject); email never a key | Unique constraint on (iss, sub) | Accounts sharing email across issuers flagged | TICKET security |
| ID-03 | No automatic linking across issuers | No link code path; linking is an explicit admin action with step-up from both issuers | Links created without approval record | PAGE security |
| ID-04 | No service-account keys or static API tokens | Org policy; WIF only | Key and token inventory (target 0) | PAGE security |
| ID-05 | Token validation checks iss, aud, alg allowlist, signature, time, nonce on every token | One shared validator library; conformance tests | Validator bypass in code review / tests | Block release |
| ID-06 | Suspension removes all access within `cfg.revoke.max_lag` | Signal-driven revocation + per-call session check + reconciliation | Measured lag per event | PAGE if exceeded |
| ID-07 | Reconciliation never mass-suspends on a partial roster | Minimum-ratio guard | Guard trips | PAGE platform; manual review |
| ID-08 | Roles come only from approved group mappings keyed by group ID | Registry + approval | Bindings without mapping row | Evict; TICKET |
| ID-09 | Prod write roles never mapped from groups directly | Mapping validator | Prod write in mapping table | Reject mapping |
| ID-10 | CI impersonation scoped to repository ID + protected ref or deployment environment | Terraform generation + plan check | principalSet broader than one repository | Block plan |
| ID-11 | No self-provisioning by email domain | No auto-join code path | Users ACTIVE without SCIM or approval | PAGE security |
| ID-12 | Phishing-resistant MFA for privileged actions | acr/amr checked at step-up | Privileged action without qualifying amr | Block action |
| ID-13 | Google access tokens ≤ 1 hour; no lifetime extension | Org policy; request lifetime from registry | Extension exception in org policy | PAGE security |
| ID-14 | Signals (logout, CAEP) acted on only if signed by the configured issuer | Shared validator | Unsigned / foreign-issuer signals | Drop + alert |
| ID-15 | Every identity change is attributable and retained | Audit sink with B-1 retention | Gaps in audit stream | PAGE platform |

## Critical edge cases

Fifteen cases, then trees for the five that most often become incidents.

| # | Edge case | Handling |
| --- | --- | --- |
| EC-I01 | IdP outage | Existing sessions continue to their limits; no new sign-ins; break-glass only with two-person activation |
| EC-I02 | IdP rotates signing keys | Unknown kid → single bounded JWKS refresh; old keys honored until their tokens expire |
| EC-I03 | Attacker floods tokens with random kid values | JWKS refresh rate-limited; serve cached keys; reject |
| EC-I04 | Email reused by a new employee | Different subject → different user; old user stays suspended |
| EC-I05 | Same email arrives from a second issuer | Separate account; no link (ID-03) |
| EC-I06 | SCIM deactivate lost | Reconciliation catches it within `cfg.recon.interval`; lag measured |
| EC-I07 | Reconciliation fetch returns a partial roster | Minimum-ratio guard stops mass suspension (ID-07) |
| EC-I08 | Group renamed in IdP | Mappings keyed by group ID; no change in access |
| EC-I09 | Group deleted in IdP | Mapping rows orphaned → eviction for members; TICKET security to retire mapping |
| EC-I10 | CI repository renamed or transferred | Grants keyed by repository ID; transfer to another owner fails the owner-ID condition |
| EC-I11 | Pull request from a fork tries to deploy | No grant for fork contexts; STS or impersonation fails |
| EC-I12 | Clock skew between IdP and platform | Bounded skew `cfg.clock.skew`; larger skew alerts |
| EC-I13 | Back-channel logout arrives before the session exists (race) | Store revocation by sid/sub with TTL; session creation checks it |
| EC-I14 | Person moves teams mid-session | Next role computation evicts old roles; sessions with lost privileged roles killed |
| EC-I15 | Agent acting for a person whose access was revoked | Agent's delegation record checked per call; revoked person → agent action denied |

```text
EC-I01 — IdP OUTAGE
Trigger: discovery / token endpoint failing for cfg.idp.outage_after
├── Existing sessions: continue until idle/absolute limits (no extension)
├── New sign-ins: 503 with status message
├── Incident needs prod access?
│   ├── YES ──> break-glass: two holders activate; hardware key; time-boxed; PAGE security
│   └── NO  ──> wait; communicate
└── After recovery: review every break-glass action; rotate break-glass factors if used
```

```text
EC-I06 / EC-I07 — DEPROVISIONING THROUGH RECONCILIATION
Trigger: scheduled reconciliation
├── Fetch roster (paged, complete?)                ── incomplete ──> stop, alert
├── Size ≥ cfg.recon.min_ratio × last good size?  ── no ──> stop, alert (likely IdP/API issue)
├── For each platform ACTIVE user not ACTIVE in IdP
│   ├── Suspend; revoke sessions; evict roles; revoke PAM grants
│   └── Held prod roles? ──> PAGE security (SCIM path failed for a privileged user)
└── Record lag between IdP change time and our action
```

```text
EC-I10 / EC-I11 — CI IDENTITY ABUSE ATTEMPTS
Trigger: STS or impersonation request from CI
├── Token issuer == configured CI issuer?                 NO ──> reject
├── repository_owner_id == our org ID (provider condition)? NO ──> reject (other tenant / transfer)
├── repository_id has a CI-trust row for this service+env?   NO ──> reject
├── ref protected or environment approved?                  NO ──> reject (fork PR, feature branch)
└── YES ──> short-lived token; audit with run ID
```

```text
EC-I13 — LOGOUT BEFORE SESSION (race)
Trigger: logout token for sid/sub not found
├── Store revocation marker (sid or sub + iat) with TTL = max session length
├── Any session created for that sid/sub with auth time ≤ marker iat ──> rejected
└── Respond 200 (idempotent) so the IdP doesn't retry forever
```

```text
EC-I15 — AGENT ACTING FOR A REVOKED PERSON
Trigger: agent calls platform API
├── Agent workload identity valid?                         NO ──> 401
├── Delegation record: person, scopes, expiry present?     NO ──> 403
├── Person still ACTIVE with required roles right now?     NO ──> 403; delegation revoked
└── YES ──> act; audit as agent-for-person
```

## Critical failure points

Twelve failures, ordered by blast radius.

| # | Failure | Impact | Handling | Detection |
| --- | --- | --- | --- | --- |
| CF-I01 | Federation provider without attribute condition | Any tenant of the CI host can deploy as you | Condition mandatory (ID-01); provider disabled on drift | Posture check |
| CF-I02 | Validator bug accepts bad tokens (alg, aud, iss) | Forged or misdirected tokens accepted | One shared validator; negative-test suite in CI | Conformance tests; anomaly on unknown iss/aud |
| CF-I03 | Leaver keeps access | Data exposure, audit finding | Signals + reconciliation + per-call session checks | Revocation lag SLI |
| CF-I04 | Mass suspension from bad roster | Everyone locked out | Minimum-ratio guard (ID-07) | Guard trip alerts |
| CF-I05 | Group mapping widened by mistake | Many users gain privilege | Security approval; diff preview of affected users | Role-count spike per mapping |
| CF-I06 | IdP outage during incident | No one can act | Break-glass with two holders | IdP health checks |
| CF-I07 | Session store unavailable | Can't check revocation | Fail closed for privileged actions; read-only for others | Session store health |
| CF-I08 | Break-glass credentials misused | Unaudited privileged access | Two-person activation; PAGE on use; factors rotated after | Break-glass use alert |
| CF-I09 | SCIM endpoint abused (fake creates/updates) | Rogue accounts or changed attributes | Authenticated SCIM client; no roles without group mapping | SCIM calls from unknown client |
| CF-I10 | Cross-issuer account takeover via email | One person's access handed to another | No linking (ID-03) | Shared-email report |
| CF-I11 | Clock drift on platform nodes | Valid tokens rejected or expired ones accepted | Time sync; bounded skew | Skew metric |
| CF-I12 | Identity data or logs outside residency | Compliance breach | Region per B-1 | Location audit |
