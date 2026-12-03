---
name: llm-obs-policies
description: Dynamically locate $POLICY_ROOT/rules and enforce the Core Quality Baseline and use-case-specific architectural, coding, security, and testing rules.
---

# LLM-Obs Policies & Engineering Rules

Whenever you are designing, writing, modifying, or reviewing code in any repository:

1. **Discover `$POLICY_ROOT` dynamically** (never hardcode the folder name):
   ```bash
   POLICY_ROOT=$(find . .. ../.. ~/.local/share -maxdepth 3 -type f -path "*/policy-orchestrator/src/api/cli/main.py" 2>/dev/null | head -n 1 | sed 's|/policy-orchestrator/src/api/cli/main.py||')
   ```
   - If found, read rules from `$POLICY_ROOT/rules/`.
   - If **not** found (e.g., in a standalone repo without `llm-obs-policies`), fall back to the bundled rules in this skill's `references/` directory: `/home/btpl-lap-22/.gemini/antigravity/skills/llm-obs-policies/references/`.

2. **Load Core Quality Baseline** from `$POLICY_ROOT/rules/`:
   - `code-quality/coding-standards/05-enforced-constraints.md`
   - `code-quality/coding-standards/06-writing-conditions.md`
   - `code-quality/coding-standards/07-writing-loops.md`
   - `code-quality/coding-standards/08-writing-types-data-model.md`
   - `code-quality/coding-standards/coupling-taxonomy.md`
   - `code-quality/coding-standards/performance-engineering.md`
   - `code-quality/coding-standards/runtime-adaptor-pattern.md`
   - `folder-structure/4-functions-and-classes-writing-rule.md`
   - `folder-structure/3.shared.code.writing.rule.md`

3. **Load Use-Case Rules** from `$POLICY_ROOT/rules/` based on the active task:
   - **Ingress & APIs**: `folder-structure/2-apis.writing.rule.md`, `folder-structure/api-structure.md`, `folder-structure/api-request-response-structure.md`, `folder-structure/function-structures/api-file.md`, `folder-structure/function-structures/api-gateway.md`, `folder-structure/function-structures/downstream-clients.md`
   - **Persistence & Storage**: `folder-structure/05-db-writing-rules.md`, `folder-structure/function-structures/persistence-repositories.md`, `folder-structure/function-structures/change-data-capture.md`, `folder-structure/function-structures/file-storage.md`
   - **Messaging & Workers**: `folder-structure/function-structures/event-consumers.md`, `folder-structure/function-structures/background-jobs.md`, `folder-structure/function-structures/data-pipeline.md`, `folder-structure/function-structures/search-indexing.md`
   - **Sagas & Workflows**: `folder-structure/function-structures/sagas-workflows.md`, `folder-structure/function-structures/integration.md`, `folder-structure/function-structures/notifications.md`
   - **Telemetry & Resilience**: `folder-structure/10-tracing-writing.md`, `folder-structure/function-structures/tracking-and-telemetry.md`, `folder-structure/function-structures/caching.md`, `folder-structure/function-structures/rate-limiting.md`, `folder-structure/function-structures/health-checks.md`, `folder-structure/function-structures/slos-alerting.md`
   - **Security & Governance**: `folder-structure/function-structures/security.md`, `folder-structure/function-structures/audit-logging.md`, `folder-structure/function-structures/tenancy-architecture.md`, `folder-structure/function-structures/feature-flags.md`, `folder-structure/function-structures/fleet-governance.md`, `folder-structure/function-structures/operational-commands.md`, `folder-structure/security-scanning-and-vulnerability-discovery-contract-v1.0.md`
   - **Lifecycle & Packaging**: `folder-structure/function-structures/main-file.md`, `folder-structure/function-structures/configuration.md`, `folder-structure/08-docker-file-writing-rule.md`, `folder-structure/function-structures/delivery-rollout.md`, `folder-structure/function-structures/disaster-recovery.md`
   - **Verification & Testing**: `folder-structure/09-test-writing.md`, `folder-structure/function-structures/testing-strategy.md`

4. **Core Contracts** (always enforce when relevant):
   - `folder-structure/package-feature-structure-contract-v3.0.md`
   - `folder-structure/observability-and-debuggability-contract-v4.0.md`
   - `folder-structure/integration-measurement-contract-v1.0.md`
   - `folder-structure/security-scanning-and-vulnerability-discovery-contract-v1.0.md`
   - `database/design/data-contract-v2.0.md`
   - `database/design/contract-adoption-and-gap-register-v1.0.md`
