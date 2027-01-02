# Monitoring APIs: shared agent brief

## Requester's words (verbatim)
- "create all please in backend, llm-obs-policies/rules/contracts/contracts-by-task/data, .../integration .../api, stricly follow all the contract stricly ok, deploy agents for this, i want for backend and frontend both actually, write task md so we can keep track of this, we already have feature in that you have to create all, to make larger changes use targeted contract .../etc/targeted-search"
- "i need all apis which i gave you"
- "from web portal in connection we will ask this from user, that is end user detailes not my persnal detailed its platform not my persnal project"

## The API list
`docs/processes/monitoring-apis-tasks.md` (142 rows). Feature: `centralized-observability` (backend `src/features/centralized-observability`, portal `typescript-modules/src/features/centralized-observability`).

## Interfaces (fixed; ask before changing)
- Go: `contracts.SourceEndpoint`, `ports.ConnectionResolver` (already written).
- Source ids: prometheus, grafana, loki, tempo, otel, alertmanager, node_exporter, blackbox, snmp, cadvisor, hubble, calico, apiserver, kubelet, scheduler, controller_manager, etcd, aws, gcp, application.
- Connections API (agent 1):
  - GET /api/v1/monitoring/connections -> data: [{source, baseUrl, hasToken, updatedAt}]
  - PUT /api/v1/monitoring/connections/{source} body {baseUrl, token?} (token is write-only, never returned or logged)
  - DELETE /api/v1/monitoring/connections/{source}
- Monitoring API (agent 2):
  - GET /api/v1/monitoring/catalog -> data: [{id, source, group, title, method, path, params:[{name, required}], configured}]
  - one route per row that the platform does not already serve; source rows live at /api/v1/monitoring/sources/{source}/{operation}, portal rows at the section 7 paths under /api/v1/monitoring
  - a source operation answers data: {contentType, body} (body is parsed JSON or a string)
  - a row the platform already serves is listed in the catalog with the existing path; do not write it twice
  - a source with no saved connection answers with rule SOURCE_NOT_CONFIGURED

## Rules for every agent
- Read `AGENTS.md`, then the contracts for your TASK codes in `../llm-obs-policies/rules/contracts/contracts-by-task/` as `TASKS.md` says. Declare rule IDs; in your report mark each met, not met or not applicable.
- Never invent a URL, limit or timeout: reuse config values that already exist, otherwise report the question.
- No fakes, stubs, mocks or in-memory adapters. A row you cannot implement for real is reported as blocked, never faked.
- Do NOT run go build, go test, go vet, npm run build, make or a deploy. A dev server already rebuilds on save; you may read its log. `npx tsc --noEmit` and `npx tsx --test` on the portal are allowed.
- Do not commit, push, create branches or worktrees, or create new script files. Edit only the files your task owns. Other people's uncommitted work is in this tree: do not revert it.
- Wide repetitive edits follow the targeted-change contract (`../llm-obs-policies/rules/contracts/etc/targeted-search/`): site list, one program, dry run, small batch.
- Code conventions: files in this repo carry a header blueprint comment and no inline comments.

## Return envelope
status (verified | partial | failed | blocked); files changed; evidence per claim; rule IDs met/not met; deviations; out-of-scope findings; questions.
