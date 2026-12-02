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

## Permissions to request

Identity needs grants from two owners you don't control — the agency IdP administrators and the Google Cloud org administrators — plus roles inside the dedicated identity project, which you manage.

```text
IDENTITY PERMISSION REQUEST TREE
│
├── A. AGENCY IdP ADMINISTRATORS
│   ├── OIDC client registration for the platform
│   │   ├── Confidential client, auth code + PKCE, exact redirect URIs (from registry)
│   │   ├── Scopes: openid, profile, email, groups (or group claim equivalent)
│   │   └── Back-channel logout URI and/or Shared Signals stream, if supported
│   ├── SCIM provisioning connection to the platform (if supported)
│   ├── Read-only directory client for reconciliation (users + groups)
│   ├── MFA policy: phishing-resistant factor for platform admin and prod groups
│   └── Groups created for platform roles (names from registry, IDs returned to us)
│
├── B. GOOGLE CLOUD ORG ADMINISTRATORS
│   ├── Dedicated identity project under the platform folder
│   ├── sa-identity-admin ── Workload Identity Pool Admin ON identity project only
│   ├── If people need direct Google access (Q-I02): Workforce Identity Federation pool at org,
│   │   created by them, with our IdP as provider
│   └── Org policies: no SA keys; no lifetime extension; allowed workload identity providers
│
└── C. INSIDE THE IDENTITY PROJECT (you manage)
    ├── Pools: one per external provider (CI host, other clouds if any)
    ├── Providers with mandatory attribute conditions
    └── Impersonation grants generated per repository/environment by Terraform
```

| Request | From | Scope | Why |
| --- | --- | --- | --- |
| OIDC confidential client with PKCE | IdP admins | Platform app | Human sign-in |
| SCIM connection | IdP admins | Platform tenant | Push joiner/mover/leaver events |
| Read-only directory client | IdP admins | Users + groups | Reconciliation floor |
| Back-channel logout / Shared Signals | IdP admins | Platform app | Fast revocation |
| Phishing-resistant MFA for privileged groups | IdP admins | Named groups | Step-up and prod access |
| Workload Identity Pool Admin for sa-identity-admin | Org admins | Identity project | Create pools/providers via Terraform |
| Workforce Identity Federation (only if Q-I02 = yes) | Org admins | Organization | People reaching Google directly |

### Email to IdP administrators

```text
Subject: Identity integration request — [platform name] (OIDC client, SCIM, logout signals)

Hi [IdP admin group],

I'm the core developer of [platform name] for [project/agency]. The platform will use
[IdP name] as its only source of staff identity. To integrate securely, I'm requesting:

1. OIDC confidential client: authorization code flow with PKCE; redirect URIs [list];
   scopes openid, profile, email and group membership.
2. SCIM provisioning to [SCIM endpoint] for users and groups (if available).
3. A read-only directory client for nightly reconciliation of users and groups.
4. Back-channel logout to [logout URI] and/or a Shared Signals (CAEP) stream, if supported.
5. Phishing-resistant MFA enforced for groups [list] that can reach production.
6. Groups for platform roles: [list]; please send us their immutable group IDs.

We key users by issuer + subject (never email), never auto-link accounts across
providers, and never self-provision users by email domain.

Could you confirm what your IdP supports for items 2 and 4, and a date for the rest?

Thanks,
[name], [role], [contact]
```

## Terraform integration

Federation configuration is security-critical and changes rarely, so it lives in its own Terraform stack with security as co-approver. Runtime identity data — users, sessions, group snapshots — is never in Terraform.

```text
IDENTITY — WRITER OWNERSHIP
│
├── Terraform stack: identity-federation   (generated by Identity API; security co-approves)
│   ├── Workload identity pools (one per provider)
│   ├── Providers: issuer, audiences, attribute mapping, ATTRIBUTE CONDITION
│   └── Plan check: provider without condition, or condition on mutable names ──> block
│
├── Terraform stack: env-<env_uid>         (from Environment Management)
│   ├── Per-env service accounts
│   └── Impersonation grants to principalSets (repository_id + ref/environment)
│       └── Generated from registry rows: service → repository_id → allowed refs/environments
│
├── Terraform stack: org-identity          (org admins apply)
│   └── Workforce pool (if Q-I02 = yes), org policies on keys and token lifetime
│
└── NOT Terraform (runtime, Identity API owns)
    ├── User records, sessions, revocations, group snapshots
    ├── Group → role mapping rows (registry, approved by security)
    └── Platform role bindings computed from groups
```

```text
CHANGE FLOW — ADD A CI REPOSITORY THAT MAY DEPLOY A SERVICE
Trigger: POST /v1/ci-trust {service, env, repository_id, refs | environment}
├── Requester owns the service? approver = service owner + security for prod
├── Repository ID resolved via Git host API (immutable ID, not name)
├── Identity API writes registry row ──> regenerates env stack JSON ──> PR
├── Plan shows ONLY the new principalSet grant on that env's deployer SA
├── Approve (hash-bound) ──> apply saved plan
└── Verify via REST: getIamPolicy on the SA shows exactly the expected member
```

## REST call reference (curl only)

All identity operations are plain HTTPS; values in capitals come from the registry. The token chain itself is the same as in the Environment Management doc and is not repeated here.

```bash
# OIDC discovery for the configured issuer (cache; refresh on schedule)
curl -sS --fail-with-body "${ISSUER}/.well-known/openid-configuration"

# Signing keys (use jwks_uri from discovery; refresh at most every cfg.jwks.min_interval)
curl -sS --fail-with-body "${JWKS_URI}"

# Code exchange with PKCE (server-side; client auth per IdP registration)
curl -sS --fail-with-body -X POST "${TOKEN_ENDPOINT}" \
  -H "Content-Type: application/x-www-form-urlencoded" \
  --data-urlencode "grant_type=authorization_code" \
  --data-urlencode "code=${AUTH_CODE}" \
  --data-urlencode "redirect_uri=${REDIRECT_URI}" \
  --data-urlencode "code_verifier=${PKCE_VERIFIER}" \
  --data-urlencode "client_id=${CLIENT_ID}" \
  --config "${CLIENT_SECRET_CURL_CONFIG}"     # secret read from file, never argv

# Platform SA token with explicit short lifetime (≤ 1 h; no extension)
curl -sS --fail-with-body -X POST -H @"${AUTH_HEADER_FILE}" -H "Content-Type: application/json" \
  "https://iamcredentials.googleapis.com/v1/projects/-/serviceAccounts/${SA_EMAIL}:generateAccessToken" \
  -d "{\"scope\":[\"https://www.googleapis.com/auth/cloud-platform\"],\"lifetime\":\"${TOKEN_LIFETIME}\"}"

# Verify a federation provider still has its attribute condition (posture check)
curl -sS --fail-with-body -H @"${AUTH_HEADER_FILE}" \
  "https://iam.googleapis.com/v1/projects/${IDENTITY_PROJECT}/locations/global/workloadIdentityPools/${POOL}/providers/${PROVIDER}"

# Who can impersonate a service account (verify after each Terraform apply)
curl -sS --fail-with-body -X POST -H @"${AUTH_HEADER_FILE}" -H "Content-Type: application/json" \
  "https://iam.googleapis.com/v1/projects/${PROJECT_ID}/serviceAccounts/${SA_EMAIL}:getIamPolicy" \
  -d '{"options":{"requestedPolicyVersion":3}}'
```

```text
INBOUND ENDPOINTS THE PLATFORM EXPOSES (called by the IdP)
├── POST /scim/v2/Users · PATCH /scim/v2/Users/{id} · POST/PATCH /scim/v2/Groups
│   └── Authenticated SCIM client only; idempotent by resource version
├── POST /oidc/backchannel-logout          ── logout token, signed by issuer
└── POST /ssf/events                       ── Shared Signals push delivery (if used)
```

## Identity API surface

Mutations require an Idempotency-Key, a step-up-fresh session for anything privileged, and are audited with the acting person.

```text
IDENTITY API
│
├── ISSUERS (security role only)
│   ├── GET/POST/PATCH /v1/issuers          ── issuer URL, client ID ref, alg allowlist, MFA rules
│   └── Changes take effect for new sessions; existing sessions re-validated
│
├── USERS
│   ├── GET  /v1/users/{user_id}            ── (iss, sub), attributes, state, groups, roles
│   ├── POST /v1/users/{user_id}:approve    ── PENDING_APPROVAL → ACTIVE (tenant admin)
│   └── POST /v1/users/{user_id}:suspend    ── immediate revocation path
│
├── GROUP → ROLE MAPPINGS
│   ├── POST /v1/role-mappings              ── group_id, role, scope; requires security approval
│   ├── POST /v1/role-mappings/{id}:approve
│   └── DELETE /v1/role-mappings/{id}       ── triggers eviction for affected users
│
├── SESSIONS
│   ├── GET    /v1/sessions?user={id}       ── active sessions, auth time, acr
│   └── DELETE /v1/sessions/{sid}           ── revoke one session
│
├── CI TRUST
│   ├── POST /v1/ci-trust                   ── service, env, repository_id, refs/environment
│   ├── POST /v1/ci-trust/{id}:approve      ── service owner (+ security for prod)
│   └── DELETE /v1/ci-trust/{id}            ── removes grant via Terraform
│
├── TOKENS
│   └── POST /v1/token:exchange             ── user session → audience-restricted platform token
│
└── ERRORS
    ├── 400 bad signal / malformed · 401 invalid token · 403 not permitted / step-up needed
    ├── 409 conflict (mapping exists, session already revoked) · 422 validation
    └── 503 IdP unavailable (sign-in only; existing sessions unaffected)
```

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

## Endpoints

All 22 REST endpoints for `identity-integration` (matching `src/shared/constants/system.constants.go`):

- **Human Sign-in, Sessions & Revocation**
  - `GET /api/v1/identity/oidc/authorize`
  - `GET /api/v1/identity/oidc/callback`
  - `POST /api/v1/identity/sessions:refresh`
  - `POST /api/v1/identity/sessions:logout`
  - `POST /api/v1/identity/oidc/backchannel-logout`
  - `POST /api/v1/identity/ssf/events`
- **SCIM, Reconciliation & Role Mappings**
  - `GET|POST /api/v1/identity/scim/v2/Users`
  - `GET|PATCH|DELETE /api/v1/identity/scim/v2/Users/`
  - `GET|POST /api/v1/identity/scim/v2/Groups`
  - `GET|PATCH|DELETE /api/v1/identity/scim/v2/Groups/`
  - `POST /api/v1/identity/reconcile:trigger`
  - `GET|POST /api/v1/identity/group-mappings`
  - `POST /api/v1/identity/group-mappings:approve`
- **CI Federation, Workload/Agent Exchange & Break-Glass**
  - `GET|POST /api/v1/identity/providers`
  - `GET|POST /api/v1/identity/ci-trust`
  - `DELETE /api/v1/identity/ci-trust/`
  - `POST /api/v1/identity/tokens:exchange`
  - `POST /api/v1/identity/break-glass:activate`
- **Approvals, MFA Step-Up, WIF & Audit**
  - `POST /api/v1/identity/users:approve`
  - `POST /api/v1/identity/mfa:step-up`
  - `GET|POST /api/v1/identity/workload-identities`
  - `GET /api/v1/identity/audit-logs`

## Endpoints

All 22 REST endpoints for `identity-integration` (matching `src/shared/constants/system.constants.go`):

- **Human Sign-in, Sessions & Revocation**
  - `GET /api/v1/identity/oidc/authorize`
  - `GET /api/v1/identity/oidc/callback`
  - `POST /api/v1/identity/sessions:refresh`
  - `POST /api/v1/identity/sessions:logout`
  - `POST /api/v1/identity/oidc/backchannel-logout`
  - `POST /api/v1/identity/ssf/events`
- **SCIM, Reconciliation & Role Mappings**
  - `GET|POST /api/v1/identity/scim/v2/Users`
  - `GET|PATCH|DELETE /api/v1/identity/scim/v2/Users/`
  - `GET|POST /api/v1/identity/scim/v2/Groups`
  - `GET|PATCH|DELETE /api/v1/identity/scim/v2/Groups/`
  - `POST /api/v1/identity/reconcile:trigger`
  - `GET|POST /api/v1/identity/group-mappings`
  - `POST /api/v1/identity/group-mappings:approve`
- **CI Federation, Workload/Agent Exchange & Break-Glass**
  - `GET|POST /api/v1/identity/providers`
  - `GET|POST /api/v1/identity/ci-trust`
  - `DELETE /api/v1/identity/ci-trust/`
  - `POST /api/v1/identity/tokens:exchange`
  - `POST /api/v1/identity/break-glass:activate`
- **Approvals, MFA Step-Up, WIF & Audit**
  - `POST /api/v1/identity/users:approve`
  - `POST /api/v1/identity/mfa:step-up`
  - `GET|POST /api/v1/identity/workload-identities`
  - `GET /api/v1/identity/audit-logs`
