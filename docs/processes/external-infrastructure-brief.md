# External infrastructure: shared agent brief

Repo: `internal-developer-platform`. Spec: `external-infrastructure-spec.md`. Tracker: `external-infrastructure-tasks.md`.

## What the requester asked, verbatim
- "i know i need all and in same flow actually we already have for that"
- "start all please and start creating apis all, and also one more thing stricly follow apis contracts"
- "stricly follow all the edge cases and api contracts please"
- "deploy 2 agents for this task and start compliting all apis and endpoints please"

## Already built (copy its shape)
`server-deployment`: server registration, host key trust, SSH, secrets, and discovery: `*discovery*` files (types, rules, queries, adapter, service, handler, migration `20261231150000`, OpenAPI). Spec paths map under `/api/v1/server-deployment/servers/{id}/...`; there is no second server registry.

## Rules
- Contracts: run the gates in `AGENTS.md` with `../llm-obs-policies/rules/contracts/contracts-by-task/TASKS.md`. Read in full the files that apply, including all of `api/` with `004` (every API-EC-* case and API-INV-* invariant), plus data, integration, orchestration and security where your work touches them. State TASK codes and rule IDs before editing; report each as met, not met or not applicable.
- At minimum: contract-first OpenAPI with descriptions and examples; closed request bodies; unknown query parameters and limit above maximum are 400; signed cursor pagination (`middleware.ParsePageRequest`, `FinalizeCursorPage`); Idempotency-Key on state-changing POST/PATCH; `If-Match`/`ETag` with 428/412 on versioned resources; long work is 202 with `Location` and a job resource; `meta.next`; `:validate` twins for effectful operations; destructive operations need an applied plan; no internal error text, host or secret in responses or stored failures; UTC timestamps; outbox in the same transaction; FORCE RLS; other tenant is 404.
- No fake, stub, mock or in-memory adapters, in tests too. A row with no real backing system is reported as blocked, never faked.
- No hardcoded strings, numbers, URLs or limits. Never fill in a value the platform's user must provide.
- No cross-feature imports; declare a port and report the bridge for the orchestrator to write.
- Anything that changes a customer's server runs only for an approved monitoring plan, through an allowlisted command, with a validate step and an audit record. Discovery and reads never use sudo.
- Code files have the header blueprint comment and no inline narration.
- Do NOT run `go build`, `go vet`, `go test` or any build. The dev server rebuilds on save: read its log. Do not restart it, connect to any external server, apply anything to a cluster, commit or push.
- Edit only your own files. The module, `src/app` and `database/roles.sql` are the orchestrator's: report the lines you need. Re-read a shared file (OpenAPI, tracker) right before editing and change only your own parts.
- For many similar sites use one script (targeted-change contract), scripts in your scratchpad.

## Tracker marks
`[~]` written but not proven, `[x]` verified against a running system. Never mark `[x]` without evidence.
