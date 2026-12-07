# Architecture Decision Records — `environment-management`

---

## ADR-001: Go-Native GCP Control-Plane SA & IAM API Bootstrap (`dual` vs `nine_role`)

- **Status:** Accepted (`2026-12-07`)
- **Context:** Manual `gcloud` shell scripts leave incomplete IAM role sets (e.g., granting `projectCreator` without KMS, GKE, Shared VPC, Service Usage, Billing, Access Context Manager, Cloud DNS, or IAP roles) and require operators to manage imperative bash commands across 9 `service_accounts` keys (`system.constants.go`).

### Decision
1. Implement **idempotent Go REST bootstrapping** via `POST /v1/environments/bootstrap:gcp` (`environment-management.bootstrap.http.adapter.go`) and interactive terminal invocation via `idp install --bootstrap-gcp` (`src/cmd/idp/gcp_bootstrap.go`).
2. Never invoke `gcloud` subprocesses for mutations. Use `golang.org/x/oauth2/google.DefaultTokenSource` (or explicit `admin_access_token`) over `config/endpoints.yaml` URL templates against GCP IAM v1 (`serviceAccounts`, `:getIamPolicy`/`:setIamPolicy`) and Cloud Resource Manager v3 (`folders/*` or `organizations/*` `:getIamPolicy`/`:setIamPolicy`) with ETag retry-on-409.
3. Require interactive terminal `[y/N]` user approval (unless `--yes` or `--dry-run`) before sending any IAM mutation request.
4. Support two validated topologies (both populating all 9 keys in `environment_management.service_accounts`):
   - **`dual` (2 SAs):**
     - `sa-env-reader`: `roles/viewer`, `roles/iam.securityReviewer`, `roles/cloudasset.viewer`, `roles/logging.viewer`, `roles/storage.objectViewer` → mapped to `verifier`, `logging`.
     - `sa-env-provisioner`: `roles/resourcemanager.projectCreator`, `roles/serviceusage.serviceUsageAdmin`, `roles/billing.user`, `roles/resourcemanager.projectIamAdmin`, `roles/compute.xpnAdmin`, `roles/accesscontextmanager.policyAdmin`, `roles/cloudkms.admin`, `roles/container.admin`, `roles/dns.admin`, `roles/iap.admin`, `roles/logging.configWriter`, `roles/privilegedaccessmanager.admin`, `roles/storage.admin` → mapped to `project_factory`, `iam_binder`, `api_enabler`, `network_attacher`, `billing_linker`, `perimeter_manager`, `pam_manager`.
   - **`nine_role` (9 Least-Privilege SAs):** Individual dedicated SAs (`sa-project-factory`, `sa-iam-binder`, `sa-api-enabler`, `sa-network-attacher`, `sa-logging`, `sa-verifier`, `sa-billing-linker`, `sa-perimeter-manager`, `sa-pam-manager`), each strictly scoped to its single-domain roles.
5. On every created SA, bind `roles/iam.serviceAccountTokenCreator` to `serviceAccount:<runtime_sa>` so Workload Identity / STS + `generateAccessToken` mints short-lived impersonated tokens with zero static JSON keys.

### Usage (Terminal Execution With Permission Prompt)

```bash
# 1. Authenticate ADC in your terminal (one-time)
gcloud auth application-default login

# 2. Preview planned SAs and IAM bindings without mutating GCP
idp install --bootstrap-gcp \
  --gcp-project="my-controlplane-proj" \
  --gcp-folder="folders/123456789" \
  --gcp-runtime-sa="sa-env-mgmt-runtime@my-controlplane-proj.iam.gserviceaccount.com" \
  --gcp-topology="dual" \
  --dry-run

# 3. Execute via GCP HTTP APIs after terminal confirmation [y/N]
idp install --bootstrap-gcp \
  --gcp-project="my-controlplane-proj" \
  --gcp-folder="folders/123456789" \
  --gcp-runtime-sa="sa-env-mgmt-runtime@my-controlplane-proj.iam.gserviceaccount.com" \
  --gcp-topology="dual"
```

Alternatively via REST API (`POST /v1/environments/bootstrap:gcp` with `Idempotency-Key` and `PlatformAdmin` Bearer token):

```json
{
  "project_id": "my-controlplane-proj",
  "target_folder_or_org": "folders/123456789",
  "runtime_sa": "sa-env-mgmt-runtime@my-controlplane-proj.iam.gserviceaccount.com",
  "topology": "nine_role",
  "dry_run": false
}
```

---

## ADR-002: Headless GitHub App (No Webhook URL) & GitHost Auth Fallbacks

- **Status:** Accepted (`2026-12-07`)
- **Context:** `environment-management` opens GitOps PRs containing Terraform HCL-JSON (`main.tf.json`, `import.tf.json`). Creating a traditional GitHub App often feels blocked because operators assume a public inbound webhook endpoint is required, while long-lived PATs have manual rotation overhead.

### Decision & How It Works
`GitHubGitHostAdapter` (`environment-management.githost.http.adapter.go`) selects its authentication credential dynamically in priority order:

1. **Headless GitHub App (`github_app_id` + `github_app_installation_id` + `github_app_private_key_pem` set):**
   - No inbound webhook server or public callback URL is required because `GitHubGitHostAdapter` performs **outbound-only** REST API calls.
   - In Go, `mintGitHubAppJWT` signs an RS256 JWT (`iss = github_app_id`, `iat = now - 60s`, `exp = now + 9m`) using `github.com/golang-jwt/jwt/v5`.
   - `exchangeInstallationToken` calls `POST /app/installations/{installation_id}/access_tokens` (`config/endpoints.yaml`: `github_app_installation_token_path`) and caches the short-lived **1-hour** installation access token until 60 seconds prior to `expires_at`.
   - GitHub REST v3 PR operations (`GET /git/ref`, `POST /git/refs`, `PUT /contents`, `POST /pulls`) execute under the non-human `<app-slug>[bot]` identity with automatic rotation.
2. **Fallback A — Repo-Scoped Fine-Grained GitHub PAT (`git_host_token: "github_pat_..."`):** Used automatically when GitHub App credentials are unset and `git_provider: "github"`.
3. **Fallback B — Self-Hosted / Open-Source GitLab Project Access Token (`git_provider: "gitlab"` + `git_host_token: "glpat-..."`):** Supported natively via `GitLabGitHostAdapter` (`POST /api/v4/projects/{id}/repository/commits` and `/merge_requests`).

```mermaid
sequenceDiagram
    participant Service as Registry Service
    participant Adapter as GitHubGitHostAdapter
    participant Cache as Token Cache (sync.Mutex)
    participant GitHub as GitHub REST API v3

    Service->>Adapter: CommitAndOpenPR(stack, branch, main.tf.json)
    Adapter->>Cache: Check cachedGitToken (valid > 60s?)
    alt Cache Miss or Near Expiry
        Adapter->>Adapter: mintGitHubAppJWT (RS256, 9m TTL)
        Adapter->>GitHub: POST /app/installations/{id}/access_tokens (Bearer JWT)
        GitHub-->>Adapter: 201 {token: ghs_..., expires_at: +1h}
        Adapter->>Cache: Store token & expires_at
    end
    Adapter->>GitHub: GET /repos/{owner}/{repo}/git/ref/heads/{base}
    Adapter->>GitHub: POST /repos/{owner}/{repo}/git/refs
    Adapter->>GitHub: PUT /repos/{owner}/{repo}/contents/environments/{stack}/main.tf.json
    Adapter->>GitHub: POST /repos/{owner}/{repo}/pulls
    GitHub-->>Service: Pull Request HTML URL
```

### Step-by-Step Headless GitHub App Setup Guide (No Webhook Server Needed)

1. In GitHub: open **Settings → Developer settings → GitHub Apps → New GitHub App** (on either your personal account or GitHub Organization).
2. Set **GitHub App name** (e.g., `idp-env-gitops-<org>`) and **Homepage URL** (any internal/placeholder URL, e.g., `https://github.com/<owner>/<gitops-repo>`).
3. Under **Webhook**: **UNCHECK `Active`** (`Webhook URL` stays blank — headless mode requires zero inbound HTTP callbacks).
4. Under **Repository permissions**:
   - **Contents:** `Read and write`
   - **Pull requests:** `Read and write`
   - **Metadata:** `Read-only` (mandatory default)
5. Under **Where can this GitHub App be installed?**: select **Only on this account** → click **Create GitHub App**.
6. Copy the numeric **App ID** at the top of the App settings page.
7. Scroll to **Private keys** → click **Generate a private key** (downloads a `.pem` file).
8. Go to **Install App** (left sidebar) → install onto **Only select repositories** and choose your single GitOps infra repository.
9. Copy the numeric `<installation_id>` from the browser URL after installing: `https://github.com/settings/installations/<installation_id>`.

#### Runtime Configuration (`config/default.yaml` / Env Vars)

Set the secret values via environment variables (do not commit the PEM key to Git):

```yaml
environment_management:
  git_provider: "github"
  git_host_base_url: "https://api.github.com"
  github_owner: "<your-org-or-user>"
  github_repo: "<your-gitops-infra-repo>"
  github_base_branch: "main"
```

```bash
export ENV_MGMT_GITHUB_APP_ID="<app_id>"
export ENV_MGMT_GITHUB_APP_INSTALLATION_ID="<installation_id>"
export ENV_MGMT_GITHUB_APP_PRIVATE_KEY_PEM="$(cat ~/Downloads/idp-env-gitops.private-key.pem)"
```

#### Fallback Setup (When GitHub App Is Disallowed by Org Policy)
- **GitHub Fine-Grained PAT:** Create under **Settings → Developer settings → Personal access tokens → Fine-grained tokens** scoped solely to `<your-gitops-infra-repo>` with `Contents: Read & write` and `Pull requests: Read & write`, and export `ENV_MGMT_GIT_HOST_TOKEN="github_pat_..."` (leaving `ENV_MGMT_GITHUB_APP_*` empty).
- **Self-Hosted GitLab CE/EE:** Create a repo **Project Access Token** (`Developer` role, `api` scope), set `ENV_MGMT_GIT_PROVIDER="gitlab"`, `ENV_MGMT_GIT_BASE_URL="https://gitlab.internal"`, `ENV_MGMT_GITLAB_PROJECT_ID="<numeric_or_encoded_path>"`, and `ENV_MGMT_GIT_HOST_TOKEN="glpat-..."`.
