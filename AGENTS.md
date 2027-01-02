# Repository Agent Mandates: GitHub `protect-main` & Pre-Push Rules

All coding agents (Claude, Gemini, Codex, Copilot) MUST enforce these rules before committing or pushing:

1. **Protected `main` Branch (Zero Bypass):** Never commit directly to, create, delete, or force-push `main`. Always branch from updated `main` (`feat/...`, `fix/...`, `docs/...`) and merge only via Pull Request.
2. **Signed Commits Required (`required_signatures`):** Every commit MUST be cryptographically signed (`git config commit.gpgsign true` + registered SSH/GPG signing key on GitHub). Abort if no signing key is configured.
3. **Mandatory Pre-Commit & Pre-Push Verification:** Before any `git push` or PR update:
   - Verify no secrets/private keys or `.env` files are staged and no unsigned commits exist in `origin/main..HEAD`.
   - Check only what changed (the full suite with `-race` runs in PR CI, which skips draft PRs): `go test -vet=all` on the changed Go packages only.
   - If `deploy/k8s/` changed, validate `kubectl kustomize` on `deploy/k8s/base/observability`, `deploy/k8s/base/apps`, and `deploy/k8s/overlays/dev`.
   - If `typescript-modules/` changed, run `npm run typecheck && npm test` inside `typescript-modules/`.
4. **PR Merge Gates (`protect-main`):** Do not auto-merge a PR until CI workflows (`.github/workflows/ci-platform-main.yml`, affected `ci-<feature>.yml`), **CodeQL** (`high_or_higher` security / `errors` alerts), and **Code Quality** (`errors` severity) pass, review threads are resolved, and required approvals (including extra approval for unattributed AI/Copilot PRs) are satisfied.

<!-- gortex:communities:start -->
## Community Skills

| Area | Description | Explore |
|------|-------------|---------|
| Environment Management Tests 28 Dirs | 2162 symbols | `analyze(operation:"communities", id:"community-370")` |
| Infrastructure Adapters 68 Dirs | 1636 symbols | `analyze(operation:"communities", id:"community-369")` |
| Automated Rollback Tests 38 Dirs | 1286 symbols | `analyze(operation:"communities", id:"community-243")` |
| Infra Middleware 32 Dirs | 1099 symbols | `analyze(operation:"communities", id:"community-705")` |
| Infrastructure Adapters 26 Dirs | 981 symbols | `analyze(operation:"communities", id:"community-706")` |
| Infrastructure Adapters 41 Dirs | 971 symbols | `analyze(operation:"communities", id:"community-432")` |
| Infrastructure Adapters 59 Dirs | 967 symbols | `analyze(operation:"communities", id:"community-730")` |
| Internal Service 11 Dirs | 912 symbols | `analyze(operation:"communities", id:"community-478")` |
| App Bridges 46 Dirs | 809 symbols | `analyze(operation:"communities", id:"community-497")` |
| Infra Observability 27 Dirs | 791 symbols | `analyze(operation:"communities", id:"community-711")` |
| Kubernetes Workload Provisioning Tests 18 Dirs | 774 symbols | `analyze(operation:"communities", id:"community-756")` |
| Infrastructure Adapters 39 Dirs | 772 symbols | `analyze(operation:"communities", id:"community-317")` |
| Gitops Reconciliation Tests 44 Dirs | 749 symbols | `analyze(operation:"communities", id:"community-391")` |
| Features Environment Management Callcontrolplanetypedjson | 734 symbols | `analyze(operation:"communities", id:"community-352")` |
| Role Based Access Control Tests 12 Dirs | 713 symbols | `analyze(operation:"communities", id:"community-570")` |
| Service Templates Tests 8 Dirs | 666 symbols | `analyze(operation:"communities", id:"community-623")` |
| Infrastructure Adapters 23 Dirs | 647 symbols | `analyze(operation:"communities", id:"community-746")` |
| Rest V1 14 Dirs | 612 symbols | `analyze(operation:"communities", id:"community-314")` |
| Internal Contracts 23 Dirs | 491 symbols | `analyze(operation:"communities", id:"community-745")` |
| Cmd Idp 14 Dirs | 482 symbols | `analyze(operation:"communities", id:"community-752")` |

<!-- gortex:communities:end -->

## Mandatory: never build without asking

- Never build anything without asking the owner first and getting a yes. This covers image builds, `go build`, `go vet`, `go test`, `npm run build`, `cargo build`, `make` and any deploy that builds, such as `scripts/run/dev.sh cluster`. One yes covers one build.
- To show frontend changes, run `scripts/run/dev.sh portal`: it reloads as files are saved and builds no image. It compiles the Go backend if that changed, so ask first, or set `BUILD_SERVER_ENABLED=false` to run the frontend alone.

## Mandatory: no hardcoded values, no fake or in-memory adapters

- Never write hardcoded strings, numbers, URLs, ports, limits or timeouts in code. Read them from config, constants files or the contracts, and ask the owner when a value has no source.
- Never write in-memory, fake, stub or mock adapters or repositories in production code. Adapters talk to the real backing system (Postgres, NATS, Kubernetes, Docker, cloud APIs). If one already exists, delete it first. No fakes anywhere, tests included: every test uses the real database, broker and APIs.
- Contract order when rules conflict: integration, then data, then API, then domain. The harmonization contract settles any conflict between them.

## Mandatory: platform settings come from the user

- Never set, fill in or seed a value that a person using the platform must provide (repository, branch, manifest path, Argo CD application, tokens, domains, server details) in env files, scripts or code. They enter it in the portal. If the portal has no field for it, add one.

## Trigger: `deploy agent`

Whenever the user says `"deploy agent"`, OR whenever you internally spawn, invoke, or delegate work to any subagent or swarm worker in any repository:
1. **Mandatory Read Gate:** Read `../llm-obs-policies/rules/contracts/agent-contract/v1.0-decomposition-contract/v1.0-decomposition-contract.md` and `v1.0-part-ix-multi-agent-delegation-and-handoff.md` before invoking any subagent or swarm worker.
2. **Decompose First:** Break the task into explicit sub-problems with typed interfaces, dependency order, and verification criteria per `v1.0-part-iv-interfaces-between-sub-problems.md` and `v1.0-part-vi-solving-and-verifying-each-piece.md` before calling `invoke_subagent` or `swarm`.
3. **Attest:** State the decomposition graph and handoff contracts before spawning agents.

## Load only what the task needs

Questions, chat and status checks load no contract. For a code change, load only the matched sections, when you need them.

1. **Contracts by task:** the gates below, always with TASK-00.
2. **Wide changes (TASK-15):** never edit file by file. Read past lessons, list all files, pin the target (ask if it has two readings), find sites two ways, write one program with a site list and dry-run diff, try a small batch, test what is affected, search again for leftovers.
3. **Agents:** spawn only when the user asks, after the agent contract (see "Trigger: `deploy agent`").

## Contracts by task

The contracts are the files in `../llm-obs-policies/rules/contracts/contracts-by-task/`; edit the part that holds the rule. Run these gates before any change. A word such as "api" selects its TASK code; do not wait to be told which files apply.

- **GATE-1 Match.** Compare the request with the triggers below. Take every TASK code that matches, and check its "also load when" condition. TASK-13 applies before you say work is done. If nothing matches, ask.
- **GATE-2 Read.** Take the TASK-00 files and every file of each matched task (`api/001` means `api/001-*.md`, `api/*` means the whole folder) and read them as `../llm-obs-policies/rules/contracts/contracts-by-task/TASKS.md` says: every heading and rule line, and in full every section that holds a rule that applies or might apply. For `TASK-03` endpoints, see also `../llm-obs-policies/rules/contracts/contracts-by-task/build-api-endpoint.md` (checklist only; if it differs from a cited rule, the rule wins). For TASK-14 read the files in full. A summary does not count, and a matched line without its section does not count.
- **GATE-3 Declare.** Before editing, state the TASK codes, the file codes read, and the rule IDs and inline codes (such as `[API-001.01]`) that apply to this change. An inline code labels a line that uses must, never, forbidden or required; obey it where it states a rule. Codes are permanent: a new rule takes the next free number in its file.
- **GATE-4 Obey.** Every MUST and MUST NOT applies. If two rules disagree, contract-harmonization wins; if it does not settle it, stop and ask. Never invent a value: ask.
- **GATE-5 Prove.** Before saying done, list each declared rule ID as `met` (file:line or test run), `not met` or `not applicable` (reason). No evidence means `not met`.
- **GATE-6 Report.** Any `not met`, unread section or unrun check goes first in your reply.

A citation of a file named `vN.N-<name>-contract.md` means the folder `<name>/`.

| Code | When the request mentions | Read | Also load when |
|---|---|---|---|
| TASK-00 | every task | contract-harmonization/001,002 | - |
| TASK-01 | new feature, new module, scaffold | package-feature-structure/001,002,003; core-domain/003,007; contract-harmonization/001,003 | - |
| TASK-02 | business rule, validation, state, workflow, service, domain | core-domain/001,003,004,005,006,007 | - |
| TASK-03 | api, endpoint, route, REST, gRPC, GraphQL, handler, request, response, status code, OpenAPI, webhook | api/*; package-feature-structure/002,003; observability-and-debuggability/001,002; core-domain/003,004; testing/*; security-scanning-and-vulnerability-discovery/003 | it reads or writes the database: TASK-04; it publishes or consumes events: TASK-05; it calls anything outside: TASK-06 |
| TASK-04 | database, table, column, index, query, migration, schema, tenant | data/*; package-feature-structure/003 | - |
| TASK-05 | event, topic, queue, consumer, producer, outbox, inbox | package-feature-structure/002,003; contract-harmonization/002,003; integration/002,003; core-domain/004 | - |
| TASK-06 | vendor, third party, external API, SDK, cloud, webhook, retry, timeout | integration/*; contract-harmonization/002,004; integration-measurement/001,002 | - |
| TASK-07 | saga, process, orchestration, compensation, multi-step | orchestration/*; contract-harmonization/002,003,004 | - |
| TASK-08 | UI, portal, page, component | package-feature-structure/003; api/001,002 | - |
| TASK-09 | test, coverage, conformance | testing/*; integration/004; core-domain/004; security-scanning-and-vulnerability-discovery/006,007,008 | - |
| TASK-10 | trace, span, log, metric, alert | observability-and-debuggability/* | - |
| TASK-11 | auth, permission, secret, scan, vulnerability, encryption | security-scanning-and-vulnerability-discovery/*; data/005; integration/003; api/003 | - |
| TASK-12 | incident, outage, stuck, production bug | core-domain/008; observability-and-debuggability/003; security-scanning-and-vulnerability-discovery/004,009 | - |
| TASK-13 | review, PR, merge, done, release | contract-harmonization/005,010; package-feature-structure/004; integration/005; api/004; data/005; core-domain/006; contract-adoption-and-gap-register/* | - |
| TASK-14 | change a contract, appendix, proof, formula, decision record, or a rule in another list cites one of these sections | contract-harmonization/006,007,008,009,011; core-domain/002,009; integration-measurement/003; package-feature-structure/005,006,007 | - |
| TASK-15 | wide change: about 20+ sites or 10+ files, rename, migration of a pattern, "change everywhere", target name unclear, several file types | the TASK-15 command in TASKS.md (`../llm-obs-policies/rules/contracts/etc/targeted-search/`) | the change also matches another task: load that too |
