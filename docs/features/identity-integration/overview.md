# Identity Integration — People, CI, Workloads and Platform

Dec 2, 2026 · @Chief

## Doubts I need answered

Twelve doubts change this design. The first three decide which identity system is the source of truth for people, so they come before anything else.

| # | Doubt | Why it matters | Provisional default used in this doc |
| --- | --- | --- | --- |
| Q-I01 | Which identity provider holds government staff identities (Google Cloud Identity, Microsoft Entra, Okta, a government IdP)? | Decides the issuer we trust, group source and how people reach Google Cloud | One corporate IdP as the only human issuer; read from registry, not code |
| Q-I02 | Do people reach the Google Cloud console/APIs directly, or only through the platform? | Direct access needs Workforce Identity Federation or Cloud Identity accounts | Only through the platform; break-glass identities are the exception |
| Q-I03 | Does the IdP support SCIM provisioning to us, or only group claims in tokens? | Decides whether deprovisioning is push (SCIM) or pull (reconcile) | Both: SCIM where available plus scheduled full reconciliation |
| Q-I04 | Will vendors, contractors or other agencies sign in? | External users need a separate issuer and stricter roles | Separate issuer per external party; never auto-linked to staff accounts |
| Q-I05 | Is MFA enforced by the IdP, and which factors (phishing-resistant keys?) | Step-up and prod access depend on it | Phishing-resistant MFA required for prod-capable roles; checked via token claims |
| Q-I06 | Which CI system (D-CI) and Git host (D-SCM)? | CI identity federation conditions are provider-specific | Federation conditions generated per provider from registry |
| Q-I07 | Maximum session length allowed by policy? | Session and refresh token lifetimes | Short access tokens; session bounded by `cfg.session.max` |
| Q-I08 | Does the IdP send back-channel logout or security events (shared signals)? | Decides how fast a suspended user loses access | Back-channel logout if offered; otherwise short tokens + reconciliation |
| Q-I09 | Are user identifiers allowed to leave the country (B-1)? | Identity logs and stores contain personal data | Identity store and logs in the allowed region |
| Q-I10 | Who approves new group-to-role mappings? | Mapping is privilege; must not be self-served | Security approves; registry records mapping, approver, date |
| Q-I11 | Is a break-glass identity allowed, and who holds its factors? | IdP outage must not stop incident response | Two break-glass identities, hardware keys held by two named people |
| Q-I12 | Will AI agents call platform APIs on behalf of people? | Agents need their own identity and delegation rules | Agents get their own workload identity; never reuse a person's session |

## Pending selections

Twelve decisions; D-ID-IDP and D-ID-GROUPS carry the most weight because every authorization decision downstream reads from them.

| ID | Decision | Options | Provisional default | Decider |
| --- | --- | --- | --- | --- |
| D-ID-IDP | Human issuer of record | Cloud Identity · Entra · Okta · government IdP | The agency's existing IdP; one issuer for staff | Escalate (Q-I01) |
| D-ID-GROUPS | Source of group membership | IdP groups via SCIM · groups claim in tokens · both | SCIM for lifecycle + groups claim for each session, reconciled | Core developer (after Q-I03) |
| D-ID-MAP | Group → platform role mapping | Hardcoded · registry rows with approval | Registry rows; security approves each mapping | Core developer + security |
| D-ID-SESSION | Session model | Server-side session + short access token · long JWT | Server-side session id; access tokens ≤ `cfg.token.user_ttl`; refresh bound to session | Core developer |
| D-ID-REVOKE | Revocation signal | Back-channel logout · Shared Signals (CAEP) · reconciliation only | Whatever the IdP supports, plus scheduled reconciliation as floor | Core developer (after Q-I08) |
| D-ID-MFA | MFA requirement per action class | IdP-wide · step-up per action | Step-up with phishing-resistant factor for SENSITIVE/DESTRUCTIVE and prod access | Escalate (security) |
| D-ID-CI | CI federation scope | Org-wide · per repository · per repository + branch/environment | Per repository ID + protected ref or deployment environment | Core developer |
| D-ID-WIFPROJ | Where federation pools live | Each env project · one dedicated identity project | Dedicated identity project, as Google recommends | Core developer |
| D-ID-EXT | External parties | Same issuer · separate issuer per party | Separate issuer, separate roles, never linked to staff | Escalate (Q-I04) |
| D-ID-BREAKGLASS | Break-glass identities | None · two hardware-key identities | Two identities, two holders, use pages security | Escalate (Q-I11) |
| D-ID-AGENT | AI agents acting for people | Not allowed · own workload identity + delegation record | Own identity; actions attributed to agent and requesting person | Core developer (after Q-I12) |
| D-ID-PROFILE | OIDC security profile | Plain OIDC · OAuth security BCP · government profile (iGov) | OAuth security BCP baseline; adopt iGov profile if the IdP supports it | Core developer + security |

## Business tree

Identity integration exists so every action on the platform — by a person, a pipeline, a workload or the platform itself — is done by a known identity with only the access it needs right now, and stops the moment that need ends.

```text
IDENTITY INTEGRATION — BUSINESS TREE
│
├── 1. PURPOSE & VALUE
│   ├── One trusted source for who a person is (the agency IdP)
│   ├── No long-lived secrets for machines; everything federated and short-lived
│   ├── Access follows the person's current groups, not a stale copy
│   ├── Leavers and suspended users lose access within a bounded time
│   └── Every action attributable to a person or a named workload
│
├── 2. ACTORS & WHAT THEY OWN
│   ├── Agency IdP administrators → people, groups, MFA, suspension
│   ├── Security → group-to-role mappings, MFA rules, break-glass, external parties
│   ├── Platform team (core developer) → sign-in, token validation, federation, session store
│   ├── Service owners → which CI repositories may deploy their services
│   └── Auditors → read-only identity and access history
│
├── 3. OFFERINGS
│   ├── Single sign-on to portal, API and CLI-less REST clients
│   ├── Group-driven roles with automatic eviction on group loss
│   ├── CI federation per repository and protected ref
│   ├── Workload identity per app per environment
│   ├── Step-up for sensitive actions; JIT elevation for prod
│   └── Break-glass path when the IdP is down
│
├── 4. BUSINESS RULES
│   ├── People are keyed by (issuer, subject), never by email
│   ├── No automatic account linking across issuers
│   ├── No self-sign-up: new users wait for approval or arrive via SCIM
│   ├── No service-account keys or static API tokens
│   ├── Group-to-role mappings are data, approved by security
│   └── Agents never borrow a person's session
│
├── 5. LIFECYCLE
│   ├── Joiner → SCIM create or approved first login → groups → roles
│   ├── Mover  → group change → roles re-evaluated → old roles evicted
│   ├── Leaver → SCIM deactivate / logout event / reconciliation → sessions killed
│   └── Machine → federation config per repo/env → retired with the service
│
├── 6. BUSINESS RISKS
│   ├── Leaver keeps access because a deprovisioning event was lost
│   ├── Any repository on a shared CI host can impersonate your deployer
│   ├── Email reuse or cross-issuer linking hands one person's access to another
│   ├── IdP outage blocks incident response
│   └── Identity data stored outside allowed residency
│
└── 7. KPIs
    ├── Time from IdP suspension to zero platform access
    ├── Static credentials in use (target 0)
    ├── Unmapped or unapproved role bindings (target 0)
    ├── Federation providers without attribute conditions (target 0)
    └── Break-glass uses (each reviewed)
```

## At a glance

People, pipelines, workloads and the platform itself each prove who they are differently, and each ends up with something short-lived and narrowly scoped.

&#91;embedded content: the four identity planes\]

The highlighted step is the one most often misconfigured in practice: a federation provider for a shared CI host without an owner-ID condition trusts every customer of that host.

## Human sign-in and token validation

People sign in with the authorization code flow plus PKCE; the implicit flow is never used, following the OAuth security best current practice. Two of the template's mechanisms are replaced: certificate pinning of the IdP becomes exact-issuer configuration plus normal TLS validation (pins break on every IdP certificate rotation), and authorization-code replay protection is the IdP's job — the platform's job is PKCE, state and nonce.

```text
SIGN-IN — DECISION TREE (portal, API clients)
│
├── 1. START
│   ├── Issuer, client ID, redirect URIs, scopes read from registry (never in code)
│   ├── Generate state, nonce, PKCE verifier (S256); bind to a pre-session cookie
│   └── Redirect to IdP authorization endpoint from the issuer's discovery document
│
├── 2. CALLBACK
│   ├── state matches pre-session?                         NO ──> 400, log as CSRF attempt
│   ├── redirect URI exact match (no wildcards)?           NO ──> 400
│   ├── Exchange code + PKCE verifier at token endpoint (server-side, TLS validated)
│   │   └── IdP unreachable ──> 503; no fallback login
│   └── Receive ID token (+ access/refresh per IdP)
│
├── 3. ID TOKEN VALIDATION (every check, in order)
│   ├── iss == configured issuer exactly                 NO ──> 401
│   ├── aud contains our client ID; azp if multiple aud   NO ──> 401
│   ├── alg ∈ allowlist for this issuer (asymmetric only; never "none", never HMAC)
│   ├── kid found in cached JWKS?
│   │   ├── NO ──> one refresh per cfg.jwks.min_interval; still missing ──> 401
│   │   └── YES ──> verify signature
│   ├── exp > now − skew; nbf/iat ≤ now + skew (skew = cfg.clock.skew)
│   ├── nonce == session nonce                            NO ──> 401
│   └── acr/amr satisfy MFA requirement for this client?  NO ──> re-auth with higher level
│
├── 4. SUBJECT RESOLUTION
│   ├── Key = (iss, sub). Email is an attribute only
│   ├── Known subject? ──> update attributes, continue
│   └── Unknown subject?
│       ├── Provisioned by SCIM? (should be)       YES ──> continue
│       └── NO ──> PENDING_APPROVAL (no roles); notify tenant admin; never auto-join by domain
│
└── 5. SESSION
    ├── Server-side session record (sid, iss, sub, groups snapshot, auth time, acr)
    ├── Cookie: HttpOnly, Secure, SameSite, session id only (no tokens in browser storage)
    └── Platform access tokens minted per downstream audience, ≤ cfg.token.user_ttl
```

**API calls from REST clients.** Scripts and tools without a browser use a device or PKCE flow to get a user token, then call the platform with an audience-restricted platform token; the same validation chain applies at every API, and every API re-checks authorization rather than trusting the gateway.

## Provisioning, groups and role mapping

Groups decide roles, and roles decide everything else, so group data arrives through two independent paths that check each other: SCIM pushes changes as they happen, and a scheduled full reconciliation catches whatever SCIM missed.

```text
JOINER / MOVER / LEAVER — DECISION TREE
│
├── SCIM PUSH (from IdP)
│   ├── Authenticate SCIM caller (dedicated client, mTLS or bearer from registry, rotated)
│   ├── User create   ──> record (iss, sub, attributes); state ACTIVE; no roles until groups map
│   ├── User update   ──> attributes only; email change never changes identity key
│   ├── User deactivate ──> state SUSPENDED; revoke sessions; remove role bindings
│   ├── Group membership change ──> recompute roles for affected users (below)
│   └── Every event idempotent by SCIM resource version; duplicates ignored
│
├── RECONCILIATION (every cfg.recon.interval, independent of SCIM)
│   ├── Pull full active-user and group roster from IdP (read-only client)
│   ├── Platform ACTIVE user absent or disabled in IdP?   ──> SUSPENDED + PAGE if they held prod roles
│   ├── Group membership differs?                         ──> recompute roles
│   ├── Roster fetch failed or returned suspiciously few users (< cfg.recon.min_ratio of last)?
│   │   └── STOP: never mass-suspend on a partial roster; alert platform
│   └── Record diff and actions in audit sink
│
└── ROLE COMPUTATION (same code path for SCIM, reconciliation and sign-in)
    ├── Input: user's current IdP groups
    ├── Mapping rows from registry: group_id → role × scope (tenant, env class), approved_by
    │   └── Mapping keyed by immutable IdP group ID, never display name
    ├── Desired roles = union of mapped roles; prod write roles never mapped directly ──> PAM only
    ├── Remove bindings not in desired set (eviction)
    ├── Add missing bindings
    └── Kill sessions whose groups snapshot lost a privileged role
```

**Where roles land.** Platform roles are enforced by the platform APIs and the portal; Google Cloud roles for people are granted only to Google groups or workforce principal sets that mirror IdP groups, never to individual users, matching the identity model in the Environment Management doc.

## Workload and CI identity

Machines never hold keys. CI pipelines and outside workloads federate their own OIDC tokens through Workload Identity Federation; GKE workloads use Workload Identity Federation for GKE. The dangerous part is the trust condition: hosted CI providers use one issuer for every customer, so without an attribute condition any repository on that host could present a valid token. Google recommends attribute conditions for such multi-tenant providers, a dedicated project for pools, and immutable IDs over names.

&#91;embedded content: CI trust gates\]

```text
CI FEDERATION — TRUST DECISION TREE
Trigger: CI job presents its OIDC token to STS
│
├── 1. POOL / PROVIDER (generated by Terraform from registry)
│   ├── One pool per external provider (no subject collisions across providers)
│   ├── Issuer URL exact; allowed audiences exact
│   ├── Attribute mapping: google.subject = assertion.sub, plus repository_id,
│   │   repository_owner_id, ref, environment (provider-specific names from registry)
│   └── ATTRIBUTE CONDITION (mandatory, provider-level)
│       └── owner ID == your organization's immutable ID (never the display name)
│
├── 2. STS EXCHANGE
│   ├── Condition false?                     ──> rejected by Google before any token
│   └── True ──> federated token for principal(Set)
│
├── 3. IMPERSONATION GRANT (per service account, Terraform-owned)
│   ├── Token Creator / Workload Identity User granted to a principalSet scoped to:
│   │   repository_id == <repo id from registry>
│   │   AND (ref == protected ref  OR  environment == approved deployment environment)
│   ├── Deployer for prod: only the prod deployment environment, which needs CI-side approval
│   └── Pull-request workflows from forks: no grant at all
│
└── 4. USE
    ├── Access token lifetime ≤ cfg.token.ci_ttl (default 1 h is the platform maximum; never extended)
    └── Every call carries the job's run ID in request metadata for audit correlation
```

```text
WORKLOAD IDENTITY (in cluster)
├── One Kubernetes service account per app per environment (names derived from env_uid)
├── Bound to one Google service account, or granted roles directly via principal identifiers
├── Mesh identity (SPIFFE-style) issued by the managed mesh CA for service-to-service mTLS
├── Authorization between services = mesh policy on those identities (default deny)
└── No workload reads another workload's secrets or impersonates another service account
```

## Sessions, revocation and logout

A suspended person must lose access within a known bound. Three signals feed one revocation path, from fastest to slowest: Shared Signals / CAEP events (now final OpenID standards), back-channel logout, and scheduled reconciliation — which is the floor that still works if the IdP sends nothing.

&#91;embedded content: revocation signals and effects\]

```text
REVOCATION — DECISION TREE
│
├── SIGNAL IN
│   ├── CAEP session-revoked / credential-change event (if IdP supports Shared Signals)
│   ├── Back-channel logout token (if IdP supports it)
│   ├── SCIM deactivate
│   └── Reconciliation finds user disabled
│
├── VALIDATE SIGNAL
│   ├── Signed by configured issuer; alg allowlisted; aud = us; fresh (iat within cfg.signal.max_age)
│   ├── Logout token: has events claim for back-channel logout; has sub or sid; has NO nonce
│   └── Invalid ──> 400, log; never act on unsigned events
│
├── ACT (idempotent)
│   ├── Mark sessions for (iss, sub) or sid revoked in session store
│   ├── Refuse refresh for those sessions immediately
│   ├── Close open streams (SSE / WebSocket) bound to those sessions
│   ├── Platform access tokens: every API checks session status on each call
│   │   (short TTL is the backstop, not the mechanism)
│   ├── Active PAM grants for the person ──> revoke
│   └── Record revocation with signal source and timings
│
└── GOOGLE-SIDE ACCESS
    ├── Impersonated access tokens can't be recalled; permissions are checked per request
    ├── So revocation = remove group membership / PAM grant ──> next request fails
    └── Token lifetimes kept at the 1-hour default or lower to bound any gap
```

**Lifetimes (all `cfg.*`, owned by security).** User access token ≤ `cfg.token.user_ttl`; session idle timeout `cfg.session.idle`; absolute session `cfg.session.max`; step-up freshness `cfg.stepup.max_age`; CI token ≤ `cfg.token.ci_ttl`; platform service-account tokens default one hour, never extended past it.

## Platform-to-Google identities

The platform talks to Google as a set of function-scoped service accounts (listed in the Environment Management doc), reached only by impersonation. Access tokens default to one hour; extending to as much as twelve hours needs an org-policy exception, which this design never requests.

```text
PLATFORM IDENTITY CHAIN
│
├── Runtime identity of the platform service (GKE workload identity)
│   └── Holds ONLY Service Account Token Creator on the specific sa-* it needs
│
├── Function service accounts (sa-project-factory, sa-iam-binder, sa-terraform-<stack> …)
│   ├── Each has roles on its own scopes only
│   ├── No keys (org policy)
│   └── Token lifetime ≤ 1 h (no lifetime-extension exception)
│
├── Delegation chains
│   ├── Avoided; if unavoidable, each hop granted Token Creator on the next only
│   └── Maximum chain length cfg.delegation.max (default 1 hop)
│
└── Acting on behalf of a person
    ├── The person's identity is recorded with every call (request ID → actor)
    ├── Authorization decided by the platform using the person's roles BEFORE impersonating
    └── The service account is the tool, never the authority
```


## Split Reference Documents

- [Permissions & Terraform Integration](./iac-and-permissions.md)
- [API & REST Call Reference](./api-reference.md)
- [Invariants, Edge Cases & Failure Points](./invariants-and-edge-cases.md)
- [Production Handling & Go-Live Gates](./production-runbook.md)
