
## 10. Portal frontend

Location: `typescript-modules/src/features/source-control-integration/` (models, controller, adapter, ui, tests), registered in `src/app/{flows.ts,sources.ts,page.tsx}` under Delivery.

- **Views**: Connections (register wizard, list, detail with state badge and verify/suspend/resume/revoke behind a confirmation dialog), Repositories (register with purposes taken from the provider's capabilities, capability/webhook display, remove), CI and runs (bind, trigger, runs table with a state timeline).
- **No raw credentials**: the wizard's credential is a pick-list of active secrets-management paths. The draft type has no token field, validation rejects any value that is not a listed secret, and the adapter sends only declared fields.
- **Catalogue-driven**: providers, auth schemes, capabilities and CI systems come from `GET /api/v1/source-control/providers`; repository-URL detection pre-fills provider and host via `POST /api/v1/source-control/detect`.
- **Adapter contract rules**: `Idempotency-Key` on every unsafe call, `If-Match` (resource `version`) on connection actions and repository delete, `cache: no-store`, RFC 9457 problem+json parsed into `ScmError` (kind, code, retryable, traceId, field problems), `Retry-After` surfaced for 429/503, cursor pagination followed to the end (with a repeat-cursor and page-count guard).
- **Accessibility**: labelled inputs, Mantine modal with focus trap and Escape, every state shown as glyph plus text, timelines as ordered lists.
- **History and branches**: the "Branches and commits" tab lists a repository's branches (default and protected flagged) and its commits page by page, each commit showing the environments currently running it. "Build this commit" pre-fills the CI trigger (branch plus exact commit), and choosing a branch in the trigger pre-fills its head commit, so multi-branch builds are explicit. Rolling back to a commit needs this list as its source of truth; wiring a rollback action to the automated-rollback feature is an open backend contract item (both `.../branches` and `.../commits` routes now exist in `src/api/contracts/openapi/source-control-integration/v1/openapi.yaml`).
