# `quick-deploy` (Portal Module)

Frontend-only module under `typescript-modules/src/features/quick-deploy/` that provides the single-screen **Deploy** workflow in the developer portal.

## Backend APIs Used

Declared in `typescript-modules/src/features/quick-deploy/context.yml`:

- `/api/v1/deployments`
- `/api/v1/apps`
- `/api/v1/source-control/repositories`
- `/api/v1/identity/ci-trust`

## Structure

| Layer | File | Responsibility |
|---|---|---|
| `adapter/` | `quick-deploy.adapter.ts` | Fetches repositories, apps, environments/clusters, CI trusts, and triggers/polls deploys |
| `controller/` | `quick-deploy.controller.ts` | Handles repository/branch/service/application selection, CI trust approval, and polling |
| `models/` | `quick-deploy.model.ts` | Form types, step titles, blocker checks, and trust-matching rules |
| `state/` | `quick-deploy.state.ts` | Client-side state for form inputs, lookups, step statuses, errors, and active run |
| `ui/` | `quick-deploy.view.tsx` | Form UI, expandable "More options" (existing app, service name, namespace, port, rollout plan), trust warning alert, and step tracker |
| `tests/` | `quick-deploy.model.test.ts` | Unit tests for model/blocker logic |

## User Flow

1. **Pick source:** select a connected repository and branch (commit SHA resolves automatically on branch load/blur).
2. **Pick target:** select a discovered service (`Dockerfile`), environment, and cluster.
3. **Optional overrides:** open **More options** to attach an existing application, override service name/namespace/port, or choose a rollout plan.
4. **Trust check:** if the repository is not `APPROVED` for `(serviceName, environment)`, the UI shows a warning. If status is `PENDING_APPROVAL`, an **Approve** action is offered inline.
5. **Deploy & poll:** starts the deployment and polls status automatically using the backoff callback passed from `page.tsx`; polling pauses when the browser tab is hidden (`visibilitychange`).

## Notes & Constraints

- Environments shown combine the backend `environments` list with any environment already present in repository CI trust records (because the registry lists cloud environment types only).
- Critical unmet platform settings are surfaced as warning alerts before deploying.
- Backend orchestration details live in [`../deployment-orchestrator/overview.md`](../deployment-orchestrator/overview.md).
