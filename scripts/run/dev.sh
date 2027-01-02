#!/usr/bin/env bash
# Single unified script to run the platform locally (backend, portal, or both).
# Usage: scripts/run/dev.sh   (asks what to run; an optional all|backend|portal|cluster argument skips the question for automation; optional env: DEV_NAMESPACE, ARGOCD_NAMESPACE, DEPS_MODE=local|cloud)
#        scripts/run/dev.sh debug <service> <command> [args...]   (run `dev.sh debug` for the list)
#        scripts/run/dev.sh urls                                  (Grafana and Argo CD addresses and passwords)
#        scripts/run/dev.sh replay-dead-letters
#        scripts/run/dev.sh mesh-install|mesh-status|mesh-uninstall   (Istio; settings in .env.example)
#        scripts/run/dev.sh keycloak-install|keycloak-uninstall       (local sign-in; settings in .env.keycloak.local)
#        scripts/run/dev.sh seed                                   (settings a fresh database needs; values in .env.seed.local, keys in .env.example)
#        scripts/run/dev.sh sign-in                                (dev cluster: apply manifests and set up sign-in; builds nothing)
set -Eeuo pipefail

log_info() { echo -e "\033[1;34m[INFO]\033[0m $1"; }
log_error() { echo -e "\033[1;31m[ERROR]\033[0m $1" >&2; }

debug_usage() {
  cat <<EOF
Usage: dev.sh debug <service> <command> [args...]

Services: postgres|db, redis|cache, app|platform-api, otel|collector, tempo|tracing, all
Commands:
  shell                 open a shell in the container
  query "<sql|cmd>"     psql for postgres, redis-cli for redis
  logs [-f] [--tail=N]  stream or tail logs
  status                pod details
  follow-flow           (all) stream API, database and collector logs together
EOF
  exit 1
}

debug_cmd() {
  [[ $# -ge 2 ]] || debug_usage
  local ns="${DEV_NAMESPACE:-dev}" service="$1" cmd="$2" app pod
  shift 2
  case "${service}" in
    postgres|db) app=postgres ;;
    redis|cache) app=redis ;;
    app|platform-api) app=platform-api ;;
    otel|collector) app=otel-collector ;;
    tempo|tracing) app=tempo ;;
    all)
      case "${cmd}" in
        follow-flow)
          trap 'kill 0' INT TERM EXIT
          for app in platform-api postgres otel-collector; do
            kubectl logs -n "${ns}" -l "app.kubernetes.io/name=${app}" -f --prefix=true &
          done
          wait
          ;;
        status)
          kubectl get pods -n "${ns}" -o wide
          kubectl get svc -n "${ns}"
          ;;
        *) debug_usage ;;
      esac
      return
      ;;
    *)
      log_error "Unknown service '${service}'"
      debug_usage
      ;;
  esac
  pod="$(kubectl get pods -n "${ns}" -l "app.kubernetes.io/name=${app}" -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)"
  if [[ -z "${pod}" ]]; then
    log_error "No running ${app} pod in namespace '${ns}'"
    exit 1
  fi
  case "${cmd}" in
    shell|sh|exec)
      if [[ "${app}" == "postgres" ]]; then
        kubectl exec -it -n "${ns}" "${pod}" -- bash || kubectl exec -it -n "${ns}" "${pod}" -- sh
      else
        kubectl exec -it -n "${ns}" "${pod}" -- sh
      fi
      ;;
    query)
      [[ $# -ge 1 ]] || debug_usage
      case "${app}" in
        postgres) kubectl exec -n "${ns}" "${pod}" -- psql -U postgres -d idp_db -c "$1" ;;
        redis) kubectl exec -n "${ns}" "${pod}" -- redis-cli "$@" ;;
        *) debug_usage ;;
      esac
      ;;
    logs) kubectl logs -n "${ns}" "${pod}" "$@" ;;
    status) kubectl describe pod -n "${ns}" "${pod}" ;;
    *) debug_usage ;;
  esac
}

show_cluster_urls() {
  local grafana_pass argocd_pass
  echo "=== Grafana ==="
  kubectl get svc,ingress -A -l app.kubernetes.io/name=grafana 2>/dev/null || kubectl get svc -A | grep -i grafana || true
  grafana_pass="$(kubectl get secret -A -l app.kubernetes.io/name=grafana -o jsonpath='{.items[0].data.admin-password}' 2>/dev/null | base64 -d 2>/dev/null || true)"
  echo "Grafana admin password: ${grafana_pass:-(not found in default secret)}"
  echo ""
  echo "=== ArgoCD ==="
  kubectl get svc,ingress -n argocd 2>/dev/null || kubectl get svc -A | grep -i argocd || true
  argocd_pass="$(kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' 2>/dev/null | base64 -d 2>/dev/null || true)"
  echo "ArgoCD admin password: ${argocd_pass:-(argocd-initial-admin-secret not found)}"
}

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

die() { log_error "$1"; exit 1; }

# Tool settings are the .env.example sections below "# --- tool settings: <tool>"; an exported value wins.
tool_setting_lines() {
  sed -n "/^# --- tool settings: $1\$/,/^# --- end tool settings: $1\$/ s/^\([A-Z][A-Z0-9_]*=.*\)/\1/p" "${REPO_ROOT}/.env.example"
}

tool_setting_names() { tool_setting_lines "$1" | cut -d= -f1; }

load_tool_defaults() {
  local name value
  while IFS='=' read -r name value; do
    [[ -z "${value}" || -n "${!name:-}" ]] || export "${name}=${value}"
  done < <(tool_setting_lines "$1")
}

mesh_istioctl() {
  local dir="${REPO_ROOT}/bin/mesh/istio-${ISTIO_VERSION}"
  local name="istio-${ISTIO_VERSION}-${ISTIO_PLATFORM}.tar.gz" work
  ISTIOCTL="${dir}/istio-${ISTIO_VERSION}/bin/istioctl"
  [[ -x "${ISTIOCTL}" ]] && return 0
  work="$(mktemp -d)"
  log_info "Downloading ${name}..."
  curl -fsSL -o "${work}/${name}" "${ISTIO_RELEASE_BASE_URL}/${ISTIO_VERSION}/${name}"
  echo "${ISTIO_ARCHIVE_SHA256}  ${work}/${name}" | sha256sum -c --quiet - || die "checksum mismatch for ${name}"
  mkdir -p "${dir}"
  tar -xzf "${work}/${name}" -C "${dir}" "istio-${ISTIO_VERSION}/bin/istioctl"
  rm -rf "${work}"
}

# The release manifest binds its ClusterRole to the argo-rollouts namespace.
argo_rollouts_install() (
  work="$(mktemp -d)"
  trap 'rm -rf "${work}"' EXIT
  curl -fsSL -o "${work}/install.yaml" "${ARGO_ROLLOUTS_RELEASE_BASE_URL}/${ARGO_ROLLOUTS_VERSION}/install.yaml"
  echo "${ARGO_ROLLOUTS_MANIFEST_SHA256}  ${work}/install.yaml" | sha256sum -c --quiet - || die "checksum mismatch for Argo Rollouts ${ARGO_ROLLOUTS_VERSION}"
  sed -i "s|image: ${ARGO_ROLLOUTS_IMAGE}:${ARGO_ROLLOUTS_VERSION}\$|image: ${ARGO_ROLLOUTS_IMAGE}@${ARGO_ROLLOUTS_IMAGE_DIGEST}|" "${work}/install.yaml"
  grep -q "@${ARGO_ROLLOUTS_IMAGE_DIGEST}" "${work}/install.yaml" || die "the Argo Rollouts image was not pinned to its digest"
  kubectl create namespace "${ARGO_ROLLOUTS_NAMESPACE}" --dry-run=client -o yaml | kubectl apply -f -
  kubectl apply --server-side -n "${ARGO_ROLLOUTS_NAMESPACE}" -f "${work}/install.yaml"
  kubectl -n "${ARGO_ROLLOUTS_NAMESPACE}" wait --for=condition=Available deployment --all --timeout="${ISTIO_READY_TIMEOUT}"
)

mesh_install() (
  local operator="${REPO_ROOT}/deploy/mesh/istio-operator.yaml"
  load_tool_defaults mesh
  [[ "$(grep -c ":${ISTIO_VERSION}@sha256:" "${operator}")" == 4 ]] || die "the image digests in ${operator} do not match ISTIO_VERSION ${ISTIO_VERSION}"
  mesh_istioctl
  log_info "Installing Istio ${ISTIO_VERSION} into context $(kubectl config current-context)..."
  "${ISTIOCTL}" install -f "${operator}" --readiness-timeout "${ISTIO_READY_TIMEOUT}" -y
  kubectl -n "${ISTIO_NAMESPACE}" wait --for=condition=Available deployment --all --timeout="${ISTIO_READY_TIMEOUT}"
  kubectl -n "${ISTIO_CNI_NAMESPACE}" rollout status daemonset/istio-cni-node --timeout="${ISTIO_READY_TIMEOUT}"
  argo_rollouts_install
)

mesh_status() (
  load_tool_defaults mesh
  kubectl -n "${ISTIO_NAMESPACE}" get deployments,pods,services
  kubectl -n "${ISTIO_CNI_NAMESPACE}" get daemonset/istio-cni-node
  kubectl get namespaces -l istio-injection=enabled
  kubectl -n "${ARGO_ROLLOUTS_NAMESPACE}" get deployments,pods
  kubectl -n "${ISTIO_NAMESPACE}" top pods 2>/dev/null || true
)

# Sidecars stay in running pods until those are restarted, so labelled namespaces are restarted here.
mesh_remove_injection() {
  local ns
  for ns in $(kubectl get namespaces -l istio-injection=enabled -o jsonpath='{.items[*].metadata.name}'); do
    kubectl label namespace "${ns}" istio-injection- >/dev/null
    log_info "Restarting workloads in ${ns} to drop their sidecars..."
    kubectl -n "${ns}" rollout restart deployment,statefulset,daemonset 2>/dev/null || true
  done
}

# Uninstall deletes the Istio CRDs, and with them every object of those kinds, so it refuses while any exist.
mesh_require_unused() {
  local crd used=""
  for crd in $(kubectl get crd -o name | grep '\.istio\.io$' || true); do
    crd="${crd#*/}"
    [[ -z "$(kubectl get "${crd}" -A -o name)" ]] || used+=" ${crd}"
  done
  [[ -z "${used}" ]] || die "objects still exist for${used}; delete them first, uninstalling would destroy them"
}

mesh_uninstall() (
  load_tool_defaults mesh
  mesh_require_unused
  mesh_istioctl
  mesh_remove_injection
  "${ISTIOCTL}" uninstall --purge -y
  kubectl delete namespace "${ISTIO_NAMESPACE}" --ignore-not-found
)

load_keycloak_settings() {
  local env_file="${KEYCLOAK_ENV_FILE:-${REPO_ROOT}/.env.keycloak.local}"
  ENV_FILE="${env_file}"
  if [[ -f "${env_file}" ]]; then
    set -a
    # shellcheck disable=SC1090
    . "${env_file}"
    set +a
  fi
  load_tool_defaults keycloak
}

# Signs in through the portal and Keycloak exactly as a browser would, and prints where it ends up.
portal_sign_in() {
  local jar headers page action cookies callback origin="${PORTAL_POST_LOGOUT_URI%/}"
  jar="$(mktemp)" headers="$(mktemp)"
  page="$(curl -sSL -D "${headers}" -c "${jar}" -b "${jar}" "${origin}/auth/start")"
  action="$(printf '%s' "${page}" | grep -o 'action="[^"]*login-actions/authenticate[^"]*"' | head -1 | sed 's/^action="//; s/"$//; s/&amp;/\&/g')"
  # Browsers keep Keycloak's secure cookies on *.localhost over http; curl drops them, so they are passed by hand.
  cookies="$(sed -n 's/^[Ss]et-[Cc]ookie: \([^;]*\).*/\1/p' "${headers}" | grep -v '^oidc_' | paste -sd';')"
  callback=""
  if [[ -n "${action}" ]]; then
    callback="$(printf '%s' "$2" | curl -sS -o /dev/null -w '%{redirect_url}' -H "Cookie: ${cookies}" \
      --data-urlencode "username=$1" --data-urlencode password@- "${action}")"
  fi
  if [[ "${callback}" == "${origin}/"* ]]; then
    curl -sSL -o /dev/null -w '%{url_effective}' -c "${jar}" -b "${jar}" "${callback}"
    echo
  else
    echo "sign-in refused"
  fi
  rm -f "${jar}" "${headers}"
}

# call METHOD URL TOKEN [JSON] [header...]
call() {
  local method="$1" url="$2" token="$3" body="${4:-}" header
  shift "$(( $# < 4 ? $# : 4 ))"
  local args=(-sS --fail-with-body -X "${method}" -H 'Content-Type: application/json')
  for header in "$@"; do args+=(-H "${header}"); done
  [[ -z "${body}" ]] || args+=(--data-binary @-)
  printf '%s' "${body}" | curl "${args[@]}" -H @<(printf 'Authorization: Bearer %s\n' "${token}") "${url}"
}

# A real Keycloak and SMTP catcher for local sign-in; the platform API must be running (dev.sh backend).
keycloak_install() (
for tool in docker curl jq openssl; do
  command -v "${tool}" >/dev/null || die "${tool} is required"
done
load_keycloak_settings
# In the cluster Keycloak and the mail catcher are pods (deploy/k8s/overlays/dev/keycloak.yaml).
if [[ -n "${KEYCLOAK_IN_CLUSTER:-}" ]]; then
  KEYCLOAK_URL="${KEYCLOAK_IN_CLUSTER}" MAILPIT_CONTAINER=mailpit PLATFORM_API_URL="${CLUSTER_API_URL}"
  # Browsers resolve *.localhost themselves; this curl needs to be told.
  curl() { command curl --resolve "${KEYCLOAK_IN_CLUSTER#*://}:127.0.0.1" "$@"; }
fi

missing=()
while read -r name; do
  [[ -n "${!name:-}" ]] || missing+=("${name}")
done < <(tool_setting_names keycloak)
if [[ -z "${RBAC_BOOTSTRAP_SECRET:-}" && -n "${DEV_NAMESPACE:-}" ]]; then
  RBAC_BOOTSTRAP_SECRET="$(kubectl -n "${DEV_NAMESPACE}" get secret platform-credentials -o 'jsonpath={.data.RBAC_BOOTSTRAP_SECRET}' | base64 -d)"
fi
[[ -n "${RBAC_BOOTSTRAP_SECRET:-}" ]] || missing+=("RBAC_BOOTSTRAP_SECRET (or DEV_NAMESPACE to read it from the cluster)")
(( ${#missing[@]} == 0 )) || die "set these in ${ENV_FILE}: ${missing[*]}"
[[ "${IDP_MAPPING_CREATOR}" != "${IDP_MAPPING_APPROVER}" ]] || die "IDP_MAPPING_CREATOR and IDP_MAPPING_APPROVER must differ"

KEYCLOAK_URL="${KEYCLOAK_URL%/}"
KEYCLOAK_PORT="${KEYCLOAK_URL##*:}"
[[ "${KEYCLOAK_PORT}" =~ ^[0-9]+$ ]] || die "KEYCLOAK_URL must end with a port, such as http://host:port"
ISSUER="${KEYCLOAK_URL}/realms/${KEYCLOAK_REALM}"
API="${PLATFORM_API_URL%/}"

if [[ -z "${KEYCLOAK_IN_CLUSTER:-}" ]]; then
running() { [[ "$(docker inspect -f '{{.State.Running}}' "$1" 2>/dev/null)" == "true" ]]; }

start_container() {
  local name="$1"
  shift
  if running "${name}"; then return 0; fi
  if docker inspect "${name}" >/dev/null 2>&1; then
    docker start "${name}" >/dev/null
  else
    docker run -d --name "${name}" --network "${KEYCLOAK_NETWORK}" "$@" >/dev/null
  fi
}

docker network inspect "${KEYCLOAK_NETWORK}" >/dev/null 2>&1 || docker network create "${KEYCLOAK_NETWORK}" >/dev/null

log_info "Starting the SMTP catcher and Keycloak..."
start_container "${MAILPIT_CONTAINER}" \
  -p "${LOCAL_BIND_ADDRESS}:${MAILPIT_UI_PORT}:${MAILPIT_UI_PORT}" \
  -e "MP_SMTP_BIND_ADDR=0.0.0.0:${MAILPIT_SMTP_PORT}" \
  -e "MP_UI_BIND_ADDR=0.0.0.0:${MAILPIT_UI_PORT}" \
  "${MAILPIT_IMAGE}"
# -e NAME without a value keeps the admin password out of the process list.
export KC_BOOTSTRAP_ADMIN_USERNAME="${KEYCLOAK_ADMIN_USERNAME}" KC_BOOTSTRAP_ADMIN_PASSWORD="${KEYCLOAK_ADMIN_PASSWORD}"
start_container "${KEYCLOAK_CONTAINER}" \
  -p "${LOCAL_BIND_ADDRESS}:${KEYCLOAK_PORT}:${KEYCLOAK_PORT}" \
  -e KC_BOOTSTRAP_ADMIN_USERNAME -e KC_BOOTSTRAP_ADMIN_PASSWORD \
  -e "KC_HTTP_PORT=${KEYCLOAK_PORT}" -e "KC_HOSTNAME=${KEYCLOAK_URL}" \
  "${KEYCLOAK_IMAGE}" start-dev

deadline=$(( SECONDS + KEYCLOAK_START_TIMEOUT_SECONDS ))
until curl -fsS -o /dev/null "${KEYCLOAK_URL}/realms/master/.well-known/openid-configuration" 2>/dev/null; do
  running "${KEYCLOAK_CONTAINER}" || die "Keycloak stopped; see: docker logs ${KEYCLOAK_CONTAINER}"
  (( SECONDS < deadline )) || die "Keycloak was not ready in ${KEYCLOAK_START_TIMEOUT_SECONDS}s; see: docker logs ${KEYCLOAK_CONTAINER}"
  sleep 2
done

fi

admin_sign_in() {
admin_token="$(printf '%s' "${KEYCLOAK_ADMIN_PASSWORD}" | curl -fsS "${KEYCLOAK_URL}/realms/master/protocol/openid-connect/token" \
  -d grant_type=password -d client_id=admin-cli --data-urlencode "username=${KEYCLOAK_ADMIN_USERNAME}" \
  --data-urlencode password@- | jq -er .access_token)" || die "Keycloak admin sign-in failed"
}
admin_sign_in


admin="${KEYCLOAK_URL}/admin/realms"
realm_json="$(jq -n --arg realm "${KEYCLOAK_REALM}" --arg alg "${KEYCLOAK_ID_TOKEN_ALG}" --arg group "${KEYCLOAK_GROUP}" \
  --arg host "${MAILPIT_CONTAINER}" --arg port "${MAILPIT_SMTP_PORT}" --arg from "${KEYCLOAK_SMTP_FROM}" \
  '{realm: $realm, enabled: true, registrationAllowed: true, resetPasswordAllowed: true, verifyEmail: true, loginWithEmailAllowed: true,
    registrationEmailAsUsername: true, defaultSignatureAlgorithm: $alg,
    groups: [{name: $group}], defaultGroups: ["/" + $group],
    smtpServer: {host: $host, port: $port, from: $from, auth: "false", ssl: "false", starttls: "false"}}')"
if call GET "${admin}/${KEYCLOAK_REALM}" "${admin_token}" >/dev/null 2>&1; then
  log_info "Realm ${KEYCLOAK_REALM} exists; left as it is."
else
  call POST "${admin}" "${admin_token}" "${realm_json}" >/dev/null
  log_info "Created realm ${KEYCLOAK_REALM}."
fi

# The first platform administrator is whoever you add to this group (local setup only).
has_group="$(call GET "${admin}/${KEYCLOAK_REALM}/groups?search=$(jq -rn --arg v "${KEYCLOAK_ADMIN_GROUP}" '$v|@uri')" "${admin_token}" |
  jq --arg name "${KEYCLOAK_ADMIN_GROUP}" 'any(.[]; .name == $name)')"
if [[ "${has_group}" != "true" ]]; then
  call POST "${admin}/${KEYCLOAK_REALM}/groups" "${admin_token}" "$(jq -n --arg name "${KEYCLOAK_ADMIN_GROUP}" '{name: $name}')" >/dev/null
  log_info "Created group ${KEYCLOAK_ADMIN_GROUP}."
fi

# The default group puts every self-registered user into the mapped group.
client_json="$(jq -n --arg id "${KEYCLOAK_CLIENT_ID}" --arg redirect "${PORTAL_REDIRECT_URI}" --arg logout "${PORTAL_POST_LOGOUT_URI}" \
  '{clientId: $id, protocol: "openid-connect", publicClient: true, standardFlowEnabled: true,
    implicitFlowEnabled: false, directAccessGrantsEnabled: false, redirectUris: [$redirect],
    attributes: {"pkce.code.challenge.method": "S256", "post.logout.redirect.uris": $logout},
    protocolMappers: [{name: "groups", protocol: "openid-connect", protocolMapper: "oidc-group-membership-mapper",
      config: {"claim.name": "groups", "full.path": "false", "id.token.claim": "true", "access.token.claim": "true"}}]}')"
found="$(call GET "${admin}/${KEYCLOAK_REALM}/clients?clientId=$(jq -rn --arg v "${KEYCLOAK_CLIENT_ID}" '$v|@uri')" "${admin_token}" | jq length)"
if [[ "${found}" == "0" ]]; then
  call POST "${admin}/${KEYCLOAK_REALM}/clients" "${admin_token}" "${client_json}" >/dev/null
  log_info "Created client ${KEYCLOAK_CLIENT_ID}."
else
  log_info "Client ${KEYCLOAK_CLIENT_ID} exists; left as it is."
fi

platform_token() {
  jq -n --arg sub "$1" --arg tenant "${OIDC_TENANT_ID}" --arg role "${IDP_ADMIN_ROLE}" --argjson ttl "${IDP_TOKEN_TTL_SECONDS}" \
    '{subjectId: $sub, tenantId: $tenant, roles: [$role], ttlSeconds: $ttl}' |
    curl -sS --fail-with-body -H 'Content-Type: application/json' \
      -H @<(printf 'X-Bootstrap-Secret: %s\n' "${RBAC_BOOTSTRAP_SECRET}") --data-binary @- "${API}/api/v1/auth/token" |
    jq -er '.data.accessToken // .data.token // .accessToken // .token'
}

idem() { echo "Idempotency-Key: keycloak-setup-$(openssl rand -hex 16)"; }

creator="$(platform_token "${IDP_MAPPING_CREATOR}")" || die "no platform token from ${API}; is the API running?"
jwks_uri="$(curl -fsS "${ISSUER}/.well-known/openid-configuration" | jq -er .jwks_uri)"

# shortcut: reads the first page only; follow the cursor if a tenant ever has more issuers or mappings than one page.
registered="$(call GET "${API}/api/v1/identity/issuers" "${creator}" | jq -r --arg url "${ISSUER}" 'first(.data[] | select(.issuerUrl == $url) | .clientId) // ""')"
if [[ -z "${registered}" ]]; then
  issuer_json="$(jq -n --arg tenant "${OIDC_TENANT_ID}" --arg url "${ISSUER}" --arg client "${KEYCLOAK_CLIENT_ID}" \
    --arg jwks "${jwks_uri}" --arg alg "${KEYCLOAK_ID_TOKEN_ALG}" \
    '{tenantId: $tenant, issuerUrl: $url, clientId: $client, jwksUri: $jwks, allowedAlgs: [$alg]}')"
  call POST "${API}/api/v1/identity/issuers" "${creator}" "${issuer_json}" "$(idem)" >/dev/null
  log_info "Registered the issuer with the platform."
elif [[ "${registered}" != "${KEYCLOAK_CLIENT_ID}" ]]; then
  die "${ISSUER} is already registered with client ${registered}"
fi

find_mapping() {
  call GET "${API}/api/v1/identity/group-mappings" "${creator}" |
    jq -c --arg group "$1" --arg role "$2" --arg scope "${IDP_GROUP_SCOPE}" \
      'first(.data[] | select(.groupId == $group and .roleName == $role and .scope == $scope and (.status == "APPROVED" or .status == "PENDING_APPROVAL"))) // empty'
}

ensure_mapping() {
  local group="$1" role="$2" mapping mapping_json approver approve_json
  mapping="$(find_mapping "${group}" "${role}")"
  if [[ -z "${mapping}" ]]; then
    mapping_json="$(jq -n --arg tenant "${OIDC_TENANT_ID}" --arg group "${group}" --arg role "${role}" --arg scope "${IDP_GROUP_SCOPE}" \
      '{tenantId: $tenant, groupId: $group, roleName: $role, scope: $scope}')"
    mapping="$(call POST "${API}/api/v1/identity/group-mappings" "${creator}" "${mapping_json}" "$(idem)" | jq -c .data)"
  fi
  if [[ "$(jq -r .status <<<"${mapping}")" == "PENDING_APPROVAL" ]]; then
    approver="$(platform_token "${IDP_MAPPING_APPROVER}")"
    approve_json="$(jq -c --arg tenant "${OIDC_TENANT_ID}" '{tenantId: $tenant, id: .id, expectedVersion: .version}' <<<"${mapping}")"
    call POST "${API}/api/v1/identity/group-mappings:approve" "${approver}" "${approve_json}" "$(idem)" >/dev/null
    log_info "Approved the mapping ${group} -> ${role}."
  fi
}

ensure_mapping "${KEYCLOAK_GROUP}" "${IDP_GROUP_ROLE}"
ensure_mapping "${KEYCLOAK_ADMIN_GROUP}" "${IDP_ADMIN_ROLE}"

# seed_user EMAIL PASSWORD FIRSTNAME [extra group]
seed_user() {
  local id group_id
  id="$(call GET "${admin}/${KEYCLOAK_REALM}/users?exact=true&email=$(jq -rn --arg v "$1" '$v|@uri')" "${admin_token}" | jq -r '.[0].id // empty')"
  if [[ -z "${id}" ]]; then
    call POST "${admin}/${KEYCLOAK_REALM}/users" "${admin_token}" "$(SEED_PASSWORD="$2" jq -n --arg email "$1" --arg first "$3" \
      '{username: $email, email: $email, firstName: $first, lastName: "User", enabled: true, emailVerified: true,
        credentials: [{type: "password", value: env.SEED_PASSWORD, temporary: false}]}')" >/dev/null
    id="$(call GET "${admin}/${KEYCLOAK_REALM}/users?exact=true&email=$(jq -rn --arg v "$1" '$v|@uri')" "${admin_token}" | jq -er '.[0].id')"
    log_info "Created user $1."
  fi
  if [[ -n "${4:-}" ]]; then
    group_id="$(call GET "${admin}/${KEYCLOAK_REALM}/groups?search=$4" "${admin_token}" | jq -er --arg n "$4" 'first(.[] | select(.name == $n)) | .id')"
    call PUT "${admin}/${KEYCLOAK_REALM}/users/${id}/groups/${group_id}" "${admin_token}" >/dev/null
  fi
}

if [[ -n "${IDP_SEED_ADMIN_EMAIL:-}" && -n "${IDP_SEED_DEVELOPER_EMAIL:-}" ]]; then
  admin_sign_in
  seed_user "${IDP_SEED_ADMIN_EMAIL}" "${IDP_SEED_ADMIN_PASSWORD}" Admin "${KEYCLOAK_ADMIN_GROUP}"
  seed_user "${IDP_SEED_DEVELOPER_EMAIL}" "${IDP_SEED_DEVELOPER_PASSWORD}" Developer
  # The platform learns about an account at its first sign-in.
  portal_sign_in "${IDP_SEED_ADMIN_EMAIL}" "${IDP_SEED_ADMIN_PASSWORD}" >/dev/null
  portal_sign_in "${IDP_SEED_DEVELOPER_EMAIL}" "${IDP_SEED_DEVELOPER_PASSWORD}" >/dev/null
fi

# Nobody can approve the first administrator in the portal, so this does it for pending members of the admin group.
# shortcut: first page of users only; follow the cursor if a local tenant ever has more.
call GET "${API}/api/v1/identity/scim/v2/Users" "${creator}" |
  jq -c --arg group "${KEYCLOAK_ADMIN_GROUP}" --arg seed "${IDP_SEED_DEVELOPER_EMAIL:-}" \
    '.data[] | select(.status == "PENDING_APPROVAL" and ((.groups // [] | index($group)) or .email == $seed))' |
  while read -r user; do
    call POST "${API}/api/v1/identity/users:approve" "${creator}" \
      "$(jq -c --arg tenant "${OIDC_TENANT_ID}" '{tenantId: $tenant, id: .id, expectedVersion: .version}' <<<"${user}")" "$(idem)" >/dev/null
    log_info "Approved administrator $(jq -r .email <<<"${user}")."
  done

if [[ -n "${IDP_SEED_ADMIN_EMAIL:-}" && -n "${IDP_SEED_DEVELOPER_EMAIL:-}" ]]; then
  for role in ADMIN DEVELOPER; do
    email="IDP_SEED_${role}_EMAIL" password="IDP_SEED_${role}_PASSWORD"
    result="$(portal_sign_in "${!email}" "${!password}")"
    log_info "Sign-in check, ${!email}: ${result}"
    [[ "${result}" == *"auth=ok"* ]] || die "${!email} cannot sign in"
  done
fi
[[ -z "${KEYCLOAK_IN_CLUSTER:-}" ]] || exit 0

cat <<EOF

Ready. Put these in typescript-modules/.env.local (or export them), then run: scripts/run/dev.sh portal
  OIDC_ISSUER_URL=${ISSUER}
  OIDC_TENANT_ID=${OIDC_TENANT_ID}
  BACKEND_URL=${API}
Password reset mail: the SMTP catcher web page on port ${MAILPIT_UI_PORT}.
A new account stays PENDING_APPROVAL until it is approved in the portal; it gets its role at the sign-in after that.
First administrator: register in the portal, add that account to group ${KEYCLOAK_ADMIN_GROUP} in Keycloak (${KEYCLOAK_URL}/admin),
sign in once, run this again, then sign in again.
To apply changed realm or client settings, remove the ${KEYCLOAK_CONTAINER} container and run this again.
EOF
)

keycloak_uninstall() (
  load_keycloak_settings
  [[ -n "${KEYCLOAK_CONTAINER:-}" && -n "${MAILPIT_CONTAINER:-}" && -n "${KEYCLOAK_NETWORK:-}" ]] ||
    die "set KEYCLOAK_CONTAINER, MAILPIT_CONTAINER and KEYCLOAK_NETWORK in ${ENV_FILE}"
  docker rm -f "${KEYCLOAK_CONTAINER}" "${MAILPIT_CONTAINER}"
  docker network rm "${KEYCLOAK_NETWORK}"
)

# Secrets already in the cluster are left as they are: new values would not match the data in it.
without_existing_secrets() {
  awk -v have=" $* " '
    function flush() { if (!(secret && index(have, " " name " "))) printf "%s---\n", doc; doc=""; name=""; secret=0 }
    /^---$/ { flush(); next }
    /^kind: Secret$/ { secret=1 }
    /^  name: / && name=="" { name=$2 }
    { doc = doc $0 "\n" }
    END { flush() }'
}

# Gives every secret field of a template a random value. A *_TOKENS field keeps its tenant names.
fill_secret_values() {
  local line key value pair filled
  while IFS= read -r line; do
    if [[ "${line}" =~ ^\ \ ([A-Z0-9_a-z]*(PASSWORD|password|SECRET|KEY|TOKEN)[A-Z0-9_]*):\ (.*)$ ]]; then
      key="${BASH_REMATCH[1]}"
      value="${BASH_REMATCH[3]//[\"\']/}"
      if [[ "${key}" == *_TOKENS ]]; then
        filled=""
        for pair in ${value//,/ }; do filled+="${filled:+,}${pair%%:*}:$(openssl rand -hex 32)"; done
      else
        filled="$(openssl rand -hex 32)"
      fi
      line="  ${key}: \"${filled}\""
    fi
    printf '%s\n' "${line}"
  done
}

create_missing_secrets() {
  local dir="$1" namespace="$2" existing rendered
  kubectl get namespace "${namespace}" >/dev/null 2>&1 || kubectl create namespace "${namespace}" >/dev/null
  existing="$(kubectl -n "${namespace}" get secret -o jsonpath='{.items[*].metadata.name}')"
  rendered="$(kubectl kustomize "${dir}" | without_existing_secrets "${existing}")"
  grep -q '^kind: Secret$' <<<"${rendered}" || return 0
  fill_secret_values <<<"${rendered}" | kubectl create -f - >/dev/null
}

case "${1:-}" in
  secrets) create_missing_secrets "${2:?template directory}" "${3:?namespace}"; exit 0 ;;
  mesh-install) mesh_install; exit 0 ;;
  mesh-status) mesh_status; exit 0 ;;
  mesh-uninstall) mesh_uninstall; exit 0 ;;
  keycloak-install) keycloak_install; exit 0 ;;
  keycloak-uninstall) keycloak_uninstall; exit 0 ;;
  debug) shift; debug_cmd "$@"; exit 0 ;;
  urls) show_cluster_urls; exit 0 ;;
  e2e)
    # Uses the window on CDP_URL, or opens one. It signs in with E2E_USERNAME and E2E_PASSWORD when set.
    # An SSL client closing drops the kubectl port-forward to Postgres; only that local address goes without SSL.
    [[ "${DATABASE_URL:-}" =~ (//|@)(127\.0\.0\.1|localhost)([:/?]|$) ]] && export PGSSLMODE="${PGSSLMODE:-disable}"
    load_tool_defaults e2e
    # The test signs in with the seeded local admin from the git-ignored file; E2E_USERNAME/E2E_PASSWORD override it.
    load_keycloak_settings
    export E2E_USERNAME="${E2E_USERNAME:-${IDP_SEED_ADMIN_EMAIL:-}}" E2E_PASSWORD="${E2E_PASSWORD:-${IDP_SEED_ADMIN_PASSWORD:-}}"
    e2e_cdp="${CDP_URL:-http://127.0.0.1:9333}"
    if ! curl -sf -o /dev/null "${e2e_cdp}/json"; then # a reachable browser is reused, never a second one
      e2e_browser="${E2E_BROWSER:-$(command -v brave-browser chromium google-chrome | head -1 || true)}"
      [[ -n "${e2e_browser}" ]] || { log_error "No Chromium browser found; set E2E_BROWSER."; exit 1; }
      "${e2e_browser}" --remote-debugging-port="${e2e_cdp##*:}" --user-data-dir="${HOME}/.idp-e2e-browser" "${PORTAL_URL:-http://localhost:7007}" >/dev/null 2>&1 &
      for _ in $(seq 20); do sleep 1; curl -sf -o /dev/null "${e2e_cdp}/json" && break; done
    fi
    ffmpeg_bin="${FFMPEG:-$(command -v ffmpeg || compgen -G "${HOME}/.cache/ms-playwright/ffmpeg-*/ffmpeg-linux" | tail -1 || true)}"
    [[ -n "${ffmpeg_bin}" ]] || { log_error "No ffmpeg found; set FFMPEG."; exit 1; }
    FFMPEG="${ffmpeg_bin}" KUBE_CONTEXT="${KUBE_CONTEXT:-$(kubectl config current-context)}" ROLLOUT_WAIT_MS="${ROLLOUT_WAIT_MS:-600000}" \
    PORTAL_URL="${PORTAL_URL:-http://localhost:7007}" CDP_URL="${CDP_URL:-http://127.0.0.1:9333}" SCREEN_SETTLE_MS="${SCREEN_SETTLE_MS:-2500}" VIDEO_DIR="${VIDEO_DIR:-$HOME/Videos}" \
      exec node --experimental-websocket "$(dirname "${BASH_SOURCE[0]}")/../test/test.e2e-screens.mjs"
    ;;
  replay-dead-letters)
    cd "$(dirname "${BASH_SOURCE[0]}")/../.."
    exec go run ./src/cmd/replay-dead-letters
    ;;
esac

choose_mode() {
  local answer=""
  if [[ -n "${1:-}" || ! -t 0 ]]; then
    echo "${1:-all}"
    return 0
  fi
  read -r -p "What do you want to run? [1] backend  [2] portal  [3] both (default)  [4] only cluster and port forwards  [5] update the cluster with my code  [6] set up a private server and deploy to it: " answer
  case "${answer,,}" in
    1|backend) echo "backend" ;;
    2|portal) echo "portal" ;;
    ""|3|all|both) echo "all" ;;
    4|deps) echo "deps" ;;
    5|cluster) echo "cluster" ;;
    6) echo "private-server" ;;
    *) echo "invalid" ;;
  esac
}

MODE="$(choose_mode "${1:-}")"
# `idp start local` passes its own target names through.
case "${MODE}" in
  api) MODE=backend ;;
  frontend) MODE=portal ;;
esac
case "${MODE}" in
  all|backend|portal|deps|cluster|sign-in|seed|private-server) ;;
  *)
    echo "Choose 1 (backend), 2 (portal), 3 (both), 4 (cluster and forwards), 5 (update the cluster) or 6 (private server)." >&2
    exit 2
    ;;
esac

NAMESPACE="${DEV_NAMESPACE:-dev}"
ARGOCD_NAMESPACE="${ARGOCD_NAMESPACE:-argocd}"
BINARY="${REPO_ROOT}/bin/idp-dev"
CHILD_PIDS=()
PROBE_POSTGRES='\x00\x00\x00\x08\x04\xd2\x16\x2f'
PROBE_REDIS='PING\r\n'
PROBE_NATS='PING\r\n'
PROBE_HTTP='GET / HTTP/1.0\r\n\r\n'

cleanup_children() {
  local pid
  for pid in "${CHILD_PIDS[@]}"; do
    kill "${pid}" 2>/dev/null || true
  done
}
trap cleanup_children EXIT INT TERM

port_listening() {
  (exec 3<>"/dev/tcp/127.0.0.1/$1") >/dev/null 2>&1
}

port_responds() {
  local port="$1" probe="$2"
  timeout 4 bash -c 'exec 3<>"/dev/tcp/127.0.0.1/$1"; printf "$2" >&3; read -r -t 3 -n 1 -u 3 _' _ "${port}" "${probe}" >/dev/null 2>&1
}

stop_stale_forward() {
  local port="$1" pid cmd i=0
  pid="$(ss -ltnpH "sport = :${port}" 2>/dev/null | sed -n 's/.*pid=\([0-9]\+\).*/\1/p' | head -n 1)"
  [[ -n "${pid}" ]] || return 1
  cmd="$(tr '\0' ' ' < "/proc/${pid}/cmdline" 2>/dev/null || true)"
  [[ "${cmd}" == *kubectl*port-forward* ]] || return 1
  kill -CONT "${pid}" 2>/dev/null || true
  kill -KILL "${pid}" 2>/dev/null || true
  while port_listening "${port}" && (( i < 10 )); do
    sleep 0.3
    i=$((i + 1))
  done
  ! port_listening "${port}"
}

# kubectl gives up on the whole forward when one connection is reset, so it is started again.
keep_port_forward() {
  local child=""
  trap 'kill "${child}" 2>/dev/null; exit 0' INT TERM
  while true; do
    kubectl -n "$1" port-forward "svc/$2" "$3" &
    child=$!
    wait "${child}" || true
    sleep 1
  done
}

# A forward that was just reset needs a moment to come back; connecting to test it could reset it again.
wait_for_forward() {
  local i=0
  sleep 2
  until port_listening "$1"; do
    (( ++i < 20 )) || return 0
    sleep 0.5
  done
}

start_port_forward() {
  local ns="$1" svc="$2" local_port="$3" remote_port="$4" i=0 pf_pid
  echo "[INFO] Port-forwarding ${ns}/svc/${svc} to 127.0.0.1:${local_port}..."
  keep_port_forward "${ns}" "${svc}" "${local_port}:${remote_port}" >/dev/null 2>&1 &
  pf_pid=$!
  CHILD_PIDS+=("${pf_pid}")
  while (( i < 20 )); do
    if port_listening "${local_port}"; then
      return 0
    fi
    if ! kill -0 "${pf_pid}" 2>/dev/null; then
      break
    fi
    sleep 0.5
    i=$((i + 1))
  done
  echo "[ERROR] Timed out waiting for port-forward ${ns}/svc/${svc} on 127.0.0.1:${local_port}." >&2
  return 1
}

credential() {
  local secret_name="${2:-platform-credentials}"
  kubectl -n "${NAMESPACE}" get secret "${secret_name}" -o "jsonpath={.data.$1}" | base64 -d
}

grafana_env() {
  kubectl -n "${NAMESPACE}" get "deployment/${GRAFANA_DEPLOYMENT:-grafana}" -o "jsonpath={.spec.template.spec.containers[0].env[?(@.name==\"$1\")].value}" 2>/dev/null || true
}

choose_deps() {
  local answer=""
  case "${DEPS_MODE:-}" in
    local|cloud) echo "${DEPS_MODE}"; return 0 ;;
  esac
  if [[ ! -t 0 ]]; then
    echo "local"
    return 0
  fi
  read -r -p "Use local or cloud dependencies? [1] local (default)  [2] cloud: " answer
  case "${answer,,}" in
    ""|1|local) echo "local" ;;
    2|cloud) echo "cloud" ;;
    *) echo "invalid" ;;
  esac
}

require_external() {
  local name="$1" var="$2" hint="$3" required="$4" secret="${5:-0}" value="" flags="-r"
  if [[ -n "${!var:-}" ]]; then
    return 0
  fi
  [[ "${secret}" == "1" ]] && flags="-r -s"
  # shellcheck disable=SC2086
  read ${flags} -p "Enter ${name} (${hint}): " value
  [[ "${secret}" == "1" ]] && echo ""
  if [[ -z "${value}" && "${required}" == "1" ]]; then
    echo "[ERROR] ${name} is required for cloud dependencies." >&2
    return 1
  fi
  if [[ -n "${value}" ]]; then
    export "${var}=${value}"
  fi
}

local_dependency() {
  local name="$1" ns="$2" svc="$3" local_port="$4" remote_port="$5" required="$6" probe="$7"
  if port_listening "${local_port}"; then
    if port_responds "${local_port}" "${probe}"; then
      return 0
    fi
    echo "[WARN] 127.0.0.1:${local_port} accepts connections but ${name} does not answer (stale or suspended port-forward). Restarting it..." >&2
    if ! stop_stale_forward "${local_port}"; then
      echo "[ERROR] Something other than a kubectl port-forward holds 127.0.0.1:${local_port} and ${name} does not answer. Stop it and retry." >&2
      return 1
    fi
  fi
  if kubectl -n "${ns}" get svc "${svc}" >/dev/null 2>&1; then
    start_port_forward "${ns}" "${svc}" "${local_port}" "${remote_port}"
    return $?
  fi
  if [[ "${required}" == "1" ]]; then
    echo "[ERROR] ${name} is not available locally (no ${ns}/svc/${svc} and nothing on 127.0.0.1:${local_port}). Start it with 'idp start' or choose cloud." >&2
    return 1
  fi
  return 0
}

# The browser reaches the gateway through the port Docker maps to its node port, not through the node port itself.
gateway_host_port() {
  local node_port
  node_port="$(kubectl -n istio-system get svc istio-ingressgateway -o jsonpath='{.spec.ports[?(@.name=="http2")].nodePort}' 2>/dev/null || true)"
  [[ -n "$1" && -n "${node_port}" ]] || return 0
  docker port "$1" "${node_port}/tcp" 2>/dev/null | head -n 1 | sed 's/.*://' || true
}

local_build_settings() {
  local node
  node="$(docker ps --format '{{.Names}}' 2>/dev/null | grep -m1 -- '-control-plane$' || true)"
  export DEPLOY_EXPOSE_HOST_PATTERN="${DEPLOY_EXPOSE_HOST_PATTERN:-{service\}.localhost}"
  export DEPLOY_EXPOSE_PUBLIC_PORT="${DEPLOY_EXPOSE_PUBLIC_PORT:-$(gateway_host_port "${node}")}"
  [[ -n "${DEPLOY_EXPOSE_PUBLIC_PORT}" ]] || echo "[WARN] The Istio gateway's node port is not mapped to this machine, so deployed addresses will not open. Recreate the cluster with 'idp install', or set DEPLOY_EXPOSE_PUBLIC_PORT." >&2
  export BUILD_SERVER_ENABLED="${BUILD_SERVER_ENABLED:-true}"
  export BUILD_SERVER_EXECUTOR="${BUILD_SERVER_EXECUTOR:-host}"
  export BUILD_HOST_ALLOWED_ENVIRONMENTS="${BUILD_HOST_ALLOWED_ENVIRONMENTS:-development}"
  export BUILD_IMAGE_REPOSITORY_PREFIX="${BUILD_IMAGE_REPOSITORY_PREFIX:-idp-local}"
  export BUILD_CLUSTER_NODE_CONTAINER="${BUILD_CLUSTER_NODE_CONTAINER:-${node}}"
  # snap Docker cannot read /tmp or dot-folders, so unpack builds in a plain folder inside the repo
  export BUILD_WORKSPACE_ROOT="${BUILD_WORKSPACE_ROOT:-${REPO_ROOT}/build-workspace}"
  mkdir -p "${BUILD_WORKSPACE_ROOT}"
  echo "[INFO] Local build on this machine is on: images are built with Docker here and loaded into '${BUILD_CLUSTER_NODE_CONTAINER:-no cluster node found}' (prefix ${BUILD_IMAGE_REPOSITORY_PREFIX}). Set BUILD_SERVER_ENABLED=false to turn it off."
}

TOOLS_CHOSEN=""

choose_tools() {
  [[ -z "${TOOLS_CHOSEN}" ]] || return 0
  local answer="" n
  if [[ -n "${DEV_TOOLS:-}" || ! -t 0 ]]; then
    TOOLS_CHOSEN=" ${DEV_TOOLS:-all} "
    TOOLS_CHOSEN="${TOOLS_CHOSEN//,/ }"
    return 0
  fi
  echo "Which tools do you want to see while it runs?"
  echo "  [1] Grafana      logs, traces and dashboards"
  echo "  [2] Prometheus   metrics"
  echo "  [3] Argo CD      GitOps sync status"
  read -r -p "Numbers separated by spaces, Enter for all, 0 for none: " answer
  TOOLS_CHOSEN=" none "
  [[ -z "${answer}" ]] && TOOLS_CHOSEN=" all "
  for n in ${answer//,/ }; do
    case "${n}" in
      1) TOOLS_CHOSEN+="grafana " ;;
      2) TOOLS_CHOSEN+="prometheus " ;;
      3) TOOLS_CHOSEN+="argocd " ;;
    esac
  done
}

tool_wanted() {
  choose_tools
  [[ "${TOOLS_CHOSEN}" == *" all "* || "${TOOLS_CHOSEN}" == *" $1 "* ]]
}

forward_observability() {
  local grafana_port="${LOCAL_GRAFANA_PORT:-3000}" prometheus_port="${LOCAL_PROMETHEUS_PORT:-9090}"
  if tool_wanted grafana; then
    local_dependency "Grafana" "${NAMESPACE}" "grafana" "${grafana_port}" 3000 0 "${PROBE_HTTP}" || true
    if port_listening "${grafana_port}"; then
      export DEV_TOOL_GRAFANA_URL="${DEV_TOOL_GRAFANA_URL:-http://localhost:${grafana_port}}"
      echo "[INFO] Grafana:    http://localhost:${grafana_port}  (logs, traces and dashboards)"
    else
      echo "[WARN] Grafana is not running in namespace '${NAMESPACE}'. Deploy the observability stack with 'idp start'." >&2
    fi
  fi
  if tool_wanted prometheus; then
    local_dependency "Prometheus" "${NAMESPACE}" "prometheus" "${prometheus_port}" 9090 0 "${PROBE_HTTP}" || true
    if port_listening "${prometheus_port}"; then
      echo "[INFO] Prometheus: http://localhost:${prometheus_port}"
    else
      echo "[WARN] Prometheus is not running in namespace '${NAMESPACE}'." >&2
    fi
  fi
}

start_cluster_if_stopped() {
  kubectl cluster-info >/dev/null 2>&1 && return 0
  local node i=0
  node="$(kubectl config current-context 2>/dev/null | sed -n 's/^kind-\(.*\)/\1-control-plane/p' || true)"
  [[ -n "${node}" ]] || node="$(docker ps -a --format '{{.Names}}' 2>/dev/null | grep -m1 -- '-control-plane$' || true)"
  if [[ -z "${node}" ]]; then
    log_error "No local cluster found. Run 'idp install' first, or choose cloud dependencies."
    return 1
  fi
  log_info "Starting ${node}..."
  docker start "${node}" >/dev/null
  until kubectl cluster-info >/dev/null 2>&1; do
    if (( ++i > 60 )); then
      log_error "The cluster did not become ready."
      return 1
    fi
    sleep 1
  done
}

# .env.example lists what a user can set. Each unset one is asked once and remembered in .env.
load_runtime_config() {
  local env_file="${REPO_ROOT}/.env" name line value flags
  local -a names
  mapfile -t names < <(sed -n '/^# --- tool settings: /q; s/^\([A-Z][A-Z0-9_]*\)=.*/\1/p' "${REPO_ROOT}/.env.example")
  for name in "${names[@]}"; do
    [[ -z "${!name:-}" ]] || continue
    if line="$(grep -m1 "^${name}=" "${env_file}" 2>/dev/null)"; then
      value="${line#*=}"
      value="${value#\"}"
      value="${value%\"}"
    elif [[ -t 0 ]]; then
      flags="-r"
      [[ "${name}" =~ SECRET|TOKEN|KEY|TARGETS|DATABASE_URL ]] && flags="-rs"
      read ${flags} -p "${name} (Enter to leave unset): " value
      [[ "${flags}" == "-rs" ]] && echo ""
      (umask 077 && printf '%s=%s\n' "${name}" "${value}" >> "${env_file}")
    else
      continue
    fi
    [[ -z "${value}" ]] || export "${name}=${value}"
  done
}

# Asks for a fresh start; otherwise reuses the last backend build only if the code is unchanged (DEV_BUILD=new|reuse skips this).
want_new_build() {
  local answer=""
  [[ -x "${BINARY}" ]] || return 0
  case "${DEV_BUILD:-}" in
    new) return 0 ;;
    reuse) return 1 ;;
  esac
  local built changed
  built="$(date -r "${BINARY}" '+%F %R')"
  if [[ -t 0 ]]; then
    read -r -p "Do you want a fresh start? This deletes the build of ${built} and makes a new one. [y/N]: " answer
    [[ "${answer,,}" == "y" || "${answer,,}" == "yes" ]] && return 0
  fi
  # Directories are included so that deleted files count as changes too.
  changed="$(cd "${REPO_ROOT}" && find src database deploy assets.go go.mod go.sum "$@" -newer "${BINARY}" -print -quit)"
  if [[ -n "${changed}" ]]; then
    echo "Code changed since the build of ${built} (for example ${changed}); building again." >&2
    return 0
  fi
  echo "No code changes since the build of ${built}; using it." >&2
  return 1
}

prepare_local_dependencies() {
  local argocd_port="${LOCAL_ARGOCD_PORT:-8082}"
  start_cluster_if_stopped
  local_build_settings
  forward_observability
  if [[ -z "${KUBECONFIG:-}" && -f "${HOME}/.kube/config" ]]; then
    export KUBECONFIG="${HOME}/.kube/config"
  fi
  if [[ -z "${KUBERNETES_API_URL:-}" ]] && command -v kubectl >/dev/null 2>&1; then
    local k8s_server
    k8s_server="$(kubectl config view --minify -o jsonpath='{.clusters[0].cluster.server}' 2>/dev/null || true)"
    if [[ -n "${k8s_server}" ]]; then
      export KUBERNETES_API_URL="${k8s_server}"
    fi
  fi
  if [[ -z "${DATABASE_URL:-}" ]]; then
    local_dependency "PostgreSQL" "${NAMESPACE}" "postgres" 5432 5432 1 "${PROBE_POSTGRES}"
  fi
  if [[ -z "${REDIS_ADDR:-}" ]]; then
    local_dependency "Redis" "${NAMESPACE}" "redis" 6379 6379 1 "${PROBE_REDIS}"
    export REDIS_ADDR="127.0.0.1:6379"
  fi
  if [[ -z "${MESSAGING_URL:-}" ]]; then
    local_dependency "NATS" "${NAMESPACE}" "nats" 4222 4222 0 "${PROBE_NATS}"
    if port_listening 4222; then export MESSAGING_URL="nats://127.0.0.1:4222"; fi
  fi
  # The server does not start without these while observability is switched on.
  local loki_port="${LOCAL_LOKI_PORT:-3100}" tempo_port="${LOCAL_TEMPO_PORT:-3200}"
  if [[ -z "${LOKI_URL:-}" ]]; then
    local_dependency "Loki" "${NAMESPACE}" "loki" "${loki_port}" 3100 0 "${PROBE_HTTP}"
    export LOKI_URL="http://127.0.0.1:${loki_port}"
  fi
  if [[ -z "${TEMPO_URL:-}" ]]; then
    local_dependency "Tempo" "${NAMESPACE}" "tempo" "${tempo_port}" 3200 0 "${PROBE_HTTP}"
    export TEMPO_URL="http://127.0.0.1:${tempo_port}"
  fi
  # Without it SLO evaluation answers 503; it stays optional.
  # shortcut: Temporal is not wired because it listens on its pod address only, which a port-forward cannot reach.
  local prometheus_port="${LOCAL_PROMETHEUS_PORT:-9090}"
  if [[ -z "${PROMETHEUS_URL:-}" ]] && local_dependency "Prometheus" "${NAMESPACE}" "prometheus" "${prometheus_port}" 9090 0 "${PROBE_HTTP}" && port_listening "${prometheus_port}"; then
    export PROMETHEUS_URL="http://127.0.0.1:${prometheus_port}"
  fi
  prepare_image_scanner
  prepare_argocd "${argocd_port}"
  if [[ -z "${OTEL_EXPORTER_OTLP_ENDPOINT:-}" ]] && local_dependency "OTel Collector" "${NAMESPACE}" "otel-collector" 4318 4318 0 "${PROBE_HTTP}" && port_listening 4318; then
    export OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:4318"
  fi
}

argocd_ca() {
  kubectl -n "${ARGOCD_NAMESPACE}" get secret argocd-secret -o jsonpath='{.data.tls\.crt}' 2>/dev/null | base64 -d
}

# Signs in with the initial admin password; the token expires, so every run gets a new one.
argocd_login() {
  local url="$1" ca="$2" password
  password="$(kubectl -n "${ARGOCD_NAMESPACE}" get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' 2>/dev/null | base64 -d)" || return 1
  printf '{"username":"admin","password":"%s"}' "${password}" |
    curl -fsS -m 15 --cacert "${ca}" -H 'Content-Type: application/json' -d @- "${url}/api/v1/session" |
    sed -n 's/.*"token":"\([^"]*\)".*/\1/p'
}

# ArgoCD uses a self-signed certificate for "localhost"; it is trusted explicitly, never skipped.
prepare_argocd() {
  local port="$1" ca="${REPO_ROOT}/bin/argocd-ca.crt" token
  [[ -z "${ARGOCD_SERVER_URL:-}" ]] || return 0
  kubectl -n "${ARGOCD_NAMESPACE}" get svc argocd-server >/dev/null 2>&1 || return 0
  local_dependency "ArgoCD" "${ARGOCD_NAMESPACE}" "argocd-server" "${port}" 443 0 "${PROBE_HTTP}" || return 0
  mkdir -p "${REPO_ROOT}/bin"
  argocd_ca >"${ca}" || return 0
  if ! token="$(argocd_login "https://localhost:${port}" "${ca}")" || [[ -z "${token}" ]]; then
    echo "[WARN] Could not sign in to ArgoCD; GitOps sync stays off." >&2
    return 0
  fi
  export ARGOCD_SERVER_URL="https://localhost:${port}" ARGOCD_TOKEN="${token}" SSL_CERT_FILE="${ca}"
}

# Gives the API running in the cluster the same ArgoCD access.
apply_cluster_argocd() {
  local port="${LOCAL_ARGOCD_PORT:-8082}"
  ARGOCD_SERVER_URL="" prepare_argocd "${port}"
  if [[ -z "${ARGOCD_TOKEN:-}" ]]; then
    return 0
  fi
  kubectl -n "${NAMESPACE}" create configmap argocd-ca --from-file=ca.crt="${REPO_ROOT}/bin/argocd-ca.crt" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  printf '%s' "${ARGOCD_TOKEN}" | kubectl -n "${NAMESPACE}" create secret generic argocd-api-token --from-file=ARGOCD_TOKEN=/dev/stdin --dry-run=client -o yaml | kubectl apply -f - >/dev/null
}

# Pods log in with the secret's password; a database that drifted from it crash-loops every new pod.
sync_role_password() {
  local role="$1" password
  # A new cluster has no database yet.
  kubectl -n "${NAMESPACE}" get statefulset/postgres >/dev/null 2>&1 || return 0
  kubectl -n "${NAMESPACE}" rollout status statefulset/postgres --timeout="${ROLLOUT_TIMEOUT:-180s}" >/dev/null
  password="$(credential "$2" "$3")"
  kubectl -n "${NAMESPACE}" exec -i statefulset/postgres -- psql -U postgres -q -v ON_ERROR_STOP=1 -v role="${role}" -v pw="${password}" >/dev/null <<'SQL'
SELECT format('ALTER ROLE %I PASSWORD %L', :'role', :'pw') FROM pg_roles WHERE rolname = :'role' \gexec
SQL
}

# Keeps a port open on this machine across pod restarts, after the script has ended.
keep_forward() {
  port_listening "$2" && return 0
  setsid nohup bash -c "while true; do kubectl port-forward -n ${NAMESPACE} svc/$1 $2:$2; sleep 3; done" >/dev/null 2>&1 &
}

# What must exist before the Keycloak pod and the apps start.
prepare_cluster_sign_in() (
  load_keycloak_settings
  [[ -n "${KEYCLOAK_ADMIN_USERNAME:-}" && -n "${KEYCLOAK_ADMIN_PASSWORD:-}" ]] || die "set the Keycloak admin sign-in in ${ENV_FILE}"
  kubectl -n "${NAMESPACE}" exec statefulset/postgres -- psql -U postgres -Atc "SELECT 1 FROM pg_database WHERE datname='keycloak'" | grep -q 1 ||
    kubectl -n "${NAMESPACE}" exec statefulset/postgres -- createdb -U postgres keycloak
  kubectl -n "${NAMESPACE}" create secret generic keycloak-admin --dry-run=client -o yaml \
    --from-env-file=<(printf 'username=%s\npassword=%s\n' "${KEYCLOAK_ADMIN_USERNAME}" "${KEYCLOAK_ADMIN_PASSWORD}") | kubectl apply -f - >/dev/null
  local corefile rule="rewrite name keycloak.localhost keycloak.${NAMESPACE}.svc.cluster.local"
  corefile="$(kubectl -n kube-system get configmap coredns -o jsonpath='{.data.Corefile}')"
  if [[ "${corefile}" != *"${rule}"* ]]; then
    kubectl -n kube-system patch configmap coredns --type merge \
      -p "$(jq -n --arg c "${corefile/$'\n    ready'/$'\n    '"${rule}"$'\n    ready'}" '{data: {Corefile: $c}}')" >/dev/null
  fi
)

# Realm, roles, users, and a real sign-in through the portal.
setup_cluster_sign_in() {
  local api_port="${LOCAL_CLUSTER_API_PORT:-18080}" issuer d
  for d in keycloak mailpit platform-api developer-portal; do
    kubectl -n "${NAMESPACE}" rollout status "deployment/${d}" --timeout="${ROLLOUT_TIMEOUT:-300s}"
  done
  issuer="$(kubectl -n "${NAMESPACE}" get configmap internal-developer-platform-config -o jsonpath='{.data.OIDC_ISSUER_URL}')"
  keep_forward keycloak 8081
  keep_forward mailpit 8025
  keep_forward developer-portal 7007
  kubectl -n "${NAMESPACE}" port-forward svc/platform-api "${api_port}:8080" >/dev/null 2>&1 &
  local forward=$!
  curl -sf -o /dev/null --retry 30 --retry-delay 2 --retry-all-errors "http://127.0.0.1:${api_port}/healthz"
  KEYCLOAK_IN_CLUSTER="${issuer%/realms/*}" CLUSTER_API_URL="http://127.0.0.1:${api_port}" DEV_NAMESPACE="${NAMESPACE}" keycloak_install
  kill "${forward}" 2>/dev/null || true
  # Written last, so an interrupted setup runs again next time.
  kubectl -n "${NAMESPACE}" create configmap sign-in-ready --dry-run=client -o yaml | kubectl apply -f - >/dev/null
}

# Argo CD would put back what is in Git and undo this checkout's settings.
stop_argocd_sync() {
  local app="internal-developer-platform-dev"
  kubectl -n "${ARGOCD_NAMESPACE}" get application "${app}" >/dev/null 2>&1 || return 0
  kubectl -n "${ARGOCD_NAMESPACE}" patch application "${app}" --type merge -p '{"spec":{"syncPolicy":{"automated":null}}}' >/dev/null
}

# Versions in the skip file are unfinished. The runner gets a copy of the bundles without them, so the files stay put.
# The runner still refuses a skipped version once a newer one is applied: finish it or renumber it first.
run_migrate() (
  local versions root
  versions="$(sed -n '/^[0-9]\{14\}$/p' "${REPO_ROOT}/database/config/migrations.skip" 2>/dev/null | paste -sd'|')"
  if [[ -z "${versions}" ]]; then
    "${REPO_ROOT}/scripts/migrate/migrate.sh"
    return
  fi
  log_info "Skipping unfinished migrations: ${versions//|/, }"
  root="$(mktemp -d)"
  trap 'rm -rf "${root}"' EXIT
  cd "${REPO_ROOT}"
  cp -r --parents database src/features/*/database/migrations "${root}"
  find "${root}" -type f | grep -E "/(${versions})_[^/]*$" | xargs -r rm -f
  jq --arg skip "/(${versions})_" '.checksums |= with_entries(select(.key | test($skip) | not))' \
    database/schema.lock >"${root}/database/schema.lock"
  MIGRATE_ROOT="${root}" "${REPO_ROOT}/scripts/migrate/migrate.sh"
)

migrate_cluster_db() {
  local port="${LOCAL_CLUSTER_DB_PORT:-15432}" forward status=0
  kubectl -n "${NAMESPACE}" get statefulset/postgres >/dev/null 2>&1 || return 0
  kubectl -n "${NAMESPACE}" port-forward statefulset/postgres "${port}:5432" >/dev/null 2>&1 &
  forward=$!
  sleep 3
  DB_PORT="${port}" DB_PASSWORD="$(credential POSTGRES_PASSWORD postgres-credentials)" \
    IDP_DEV_GATEWAY_PASSWORD="$(credential GATEWAY_PASSWORD postgres-credentials)" \
    run_migrate || status=$?
  kill "${forward}" 2>/dev/null || true
  return "${status}"
}

# PgBouncer reads the app login's password and a certificate from secrets.
prepare_pgbouncer() {
  local password dir
  password="$(credential GATEWAY_PASSWORD postgres-credentials)"
  printf '"idp_gateway" "%s"\n' "${password}" |
    kubectl -n "${NAMESPACE}" create secret generic pgbouncer-users --from-file=userlist.txt=/dev/stdin --dry-run=client -o yaml |
    kubectl apply -f - >/dev/null
  kubectl -n "${NAMESPACE}" get secret pgbouncer-tls >/dev/null 2>&1 && return 0
  dir="$(mktemp -d)"
  openssl req -x509 -newkey rsa:2048 -nodes -days 365 -subj "/CN=pgbouncer" -keyout "${dir}/tls.key" -out "${dir}/tls.crt" 2>/dev/null
  kubectl -n "${NAMESPACE}" create secret tls pgbouncer-tls --cert="${dir}/tls.crt" --key="${dir}/tls.key" >/dev/null
  rm -rf "${dir}"
}

# Applies this checkout's manifests and sets up sign-in. Builds nothing.
apply_dev_cluster() {
  local deployments=(platform-api local-git-worker orchestration-worker developer-portal) d
  cd "${REPO_ROOT}"
  stop_argocd_sync
  create_missing_secrets deploy/k8s/overlays/dev/secrets "${NAMESPACE}"
  migrate_cluster_db
  sync_role_password idp_gateway GATEWAY_PASSWORD postgres-credentials
  prepare_cluster_sign_in
  prepare_pgbouncer
  # Old pods go first, so two copies never run side by side.
  kubectl -n "${NAMESPACE}" delete "${deployments[@]/#/deployment/}" --ignore-not-found --cascade=foreground >/dev/null
  kubectl kustomize deploy/k8s/overlays/dev | kubectl apply -f - --server-side --force-conflicts >/dev/null
  kubectl apply -f deploy/k8s/overlays/dev/kms-rbac.yaml >/dev/null
  sync_role_password idp_monitor MONITOR_PASSWORD postgres-monitor-credentials
  # It reads its settings and password only at start.
  kubectl -n "${NAMESPACE}" rollout restart deployment/pgbouncer >/dev/null
  kubectl -n "${NAMESPACE}" rollout status deployment/pgbouncer --timeout="${ROLLOUT_TIMEOUT:-300s}"
  apply_cluster_argocd
  for d in "${deployments[@]}"; do
    kubectl -n "${NAMESPACE}" rollout status "deployment/${d}" --timeout="${ROLLOUT_TIMEOUT:-300s}"
  done
  setup_cluster_sign_in
}

# Builds both images from this checkout, loads them into the local cluster, applies the manifests and restarts.
# Builds one cluster image only when its own inputs changed or it is missing.
# BUILD_ONLY=api|portal limits the run to that image; DEV_BUILD=new rebuilds the selected ones, reuse builds only missing ones.
build_if_stale() {
  local name="$1" image="$2" dockerfile="$3"
  shift 3
  local stamp="${REPO_ROOT}/bin/cluster-${name}.stamp"
  if docker image inspect "${image}" >/dev/null 2>&1; then
    [[ -z "${BUILD_ONLY:-}" || "${BUILD_ONLY}" == "${name}" ]] || return 0
    [[ "${DEV_BUILD:-}" != "reuse" ]] || return 0
    if [[ "${DEV_BUILD:-}" != "new" && -f "${stamp}" && -z "$(find "$@" "${dockerfile}" -newer "${stamp}" -print -quit)" ]]; then
      log_info "${name}: no changes, not built."
      return 0
    fi
  fi
  rm -f "${stamp}"
  docker rmi "${image}" >/dev/null 2>&1 || true
  docker build --build-arg APP_BUILD_REVISION="$(git rev-parse HEAD)" -f "${dockerfile}" -t "${image}" .
  mkdir -p "${REPO_ROOT}/bin" && touch "${stamp}"
}

update_cluster() {
  local node image
  [[ "${BUILD_ONLY:-api}" == "api" || "${BUILD_ONLY}" == "portal" ]] || die "BUILD_ONLY must be api or portal"
  local api="ghcr.io/scaibu/platform-api:latest" portal="ghcr.io/scaibu/developer-portal:latest"
  cd "${REPO_ROOT}"
  start_cluster_if_stopped
  node="$(docker ps --format '{{.Names}}' | grep -m1 -- '-control-plane$' || true)"
  if [[ -z "${node}" ]]; then
    log_error "No local cluster node found. Run 'idp install' first."
    return 1
  fi
  mesh_install
  build_if_stale api "${api}" deploy/docker/service/Dockerfile src go.mod go.sum
  build_if_stale portal "${portal}" deploy/docker/service/Dockerfile.typescript typescript-modules/src typescript-modules/package.json typescript-modules/package-lock.json typescript-modules/next.config.ts
  for image in "${api}" "${portal}"; do
    log_info "Loading ${image} into ${node}..."
    docker save "${image}" | docker exec -i "${node}" ctr -n k8s.io images import - >/dev/null
  done
  apply_dev_cluster
  log_info "The cluster now runs this checkout."
}

# Image checks use the Trivy server in the cluster; the client is copied from that server's own image.
prepare_image_scanner() {
  local port="${LOCAL_TRIVY_PORT:-4954}" bin="${IMAGE_SECURITY_TRIVY_BINARY:-}" image cid
  if [[ -z "${bin}" ]]; then
    bin="$(command -v trivy || echo "${HOME}/.local/bin/trivy")"
  fi
  if [[ ! -x "${bin}" ]]; then
    image="$(kubectl -n "${NAMESPACE}" get deploy trivy-scanner -o jsonpath='{.spec.template.spec.containers[0].image}' 2>/dev/null || true)"
    if [[ -z "${image}" ]]; then
      echo "[WARN] No Trivy server in the cluster: images are not scanned." >&2
      return 0
    fi
    log_info "Installing the Trivy client from ${image} to ${bin}..."
    mkdir -p "$(dirname "${bin}")"
    cid="$(docker create "${image}")"
    docker cp "${cid}:/usr/local/bin/trivy" - | tar -xO >"${bin}.tmp"
    docker rm "${cid}" >/dev/null
    chmod +x "${bin}.tmp" && mv "${bin}.tmp" "${bin}"
  fi
  export IMAGE_SECURITY_TRIVY_BINARY="${bin}"
  if [[ -z "${IMAGE_SECURITY_SCANNER_URL:-}" ]]; then
    local_dependency "Trivy" "${NAMESPACE}" "trivy-scanner" "${port}" 4954 0 "${PROBE_HTTP}"
    export IMAGE_SECURITY_SCANNER_URL="http://127.0.0.1:${port}"
  fi
}

prepare_cloud_dependencies() {
  require_external "DATABASE_URL" DATABASE_URL "postgres://..." 1
  require_external "REDIS_ADDR" REDIS_ADDR "host:port" 1
  require_external "LOKI_URL" LOKI_URL "http(s)://..." 1
  require_external "TEMPO_URL" TEMPO_URL "http(s)://..." 1
  require_external "JWT_SECRET" JWT_SECRET "secret" 1 1
  require_external "RBAC_BOOTSTRAP_SECRET" RBAC_BOOTSTRAP_SECRET "secret" 1 1
  require_external "API_PAGE_CURSOR_SECRET" API_PAGE_CURSOR_SECRET "secret" 1 1
  require_external "ARGOCD_SERVER_URL" ARGOCD_SERVER_URL "https://..., blank to skip ArgoCD" 0
  if [[ -n "${ARGOCD_SERVER_URL:-}" ]]; then
    require_external "ARGOCD_TOKEN" ARGOCD_TOKEN "blank to run ArgoCD unconfigured" 0 1
  fi
  require_external "OTEL_EXPORTER_OTLP_ENDPOINT" OTEL_EXPORTER_OTLP_ENDPOINT "blank to skip" 0
}

choose_reload() {
  local answer="${DEV_RELOAD:-}"
  if [[ -z "${answer}" ]]; then
    [[ -t 0 ]] || { echo "no"; return 0; }
    read -r -p "Reload the backend automatically when you save? [Y/n]: " answer
  fi
  case "${answer,,}" in
    ""|y|yes) echo "yes" ;;
    *) echo "no" ;;
  esac
}

backend_sources() {
  find src config go.mod go.sum -type f \( -name '*.go' -o -name '*.yaml' -o -name '*.yml' -o -name '*.json' -o -name env.schema -o -name 'go.*' \) -printf '%p %T@\n' | sort
}

# Runs the backend; with reload on, a save rebuilds and restarts it, and a failed build leaves the old one running.
# Migrations are not watched: a half-written one must not reach the database, so they apply on the next start.
serve_backend() {
  [[ "${DEPS:-}" != "local" ]] || wait_for_forward 5432
  [[ "${DEV_RELOAD}" == "yes" ]] || exec "${BINARY}" > >(ship_logs)
  local pid seen now next="${BINARY}.next"
  seen="$(backend_sources)"
  "${BINARY}" > >(ship_logs) &
  pid=$!
  trap 'kill "${pid}" 2>/dev/null || true' EXIT
  trap 'exit 0' INT TERM
  log_info "Backend reload is on: save a file under src/ or config/."
  while sleep "${DEV_RELOAD_SECONDS}"; do
    now="$(backend_sources)"
    [[ "${now}" != "${seen}" ]] || continue
    seen="${now}"
    log_info "Change detected, rebuilding the backend..."
    if ! go build -o "${next}" ./src; then
      log_error "Build failed; the previous backend is still running."
      continue
    fi
    kill "${pid}" 2>/dev/null || true
    wait "${pid}" || true
    mv "${next}" "${BINARY}"
    "${BINARY}" > >(ship_logs) &
    pid=$!
    log_info "Backend restarted."
  done
}

prepare_backend() {
  DEPS="$(choose_deps)"
  load_tool_defaults reload
  DEV_RELOAD="$(choose_reload)"
  case "${DEPS}" in
    local) prepare_local_dependencies ;;
    cloud) prepare_cloud_dependencies ;;
    *)
      echo "Choose 1 (local) or 2 (cloud)." >&2
      exit 2
      ;;
  esac

  if [[ -z "${DATABASE_URL:-}" ]]; then
    local db_pw
    db_pw="$(credential POSTGRES_PASSWORD)"
    if [[ -z "${db_pw}" ]]; then
      db_pw="$(credential POSTGRES_PASSWORD postgres-credentials)"
    fi
    export DATABASE_PASSWORD="${db_pw}"
    export DB_PASSWORD="${db_pw}"
    export DATABASE_URL="postgres://postgres:${db_pw}@127.0.0.1:5432/idp_db?sslmode=disable"
  fi
  if [[ -z "${JWT_SECRET:-}" ]]; then
    JWT_SECRET="$(credential JWT_SECRET)"
    RBAC_BOOTSTRAP_SECRET="$(credential RBAC_BOOTSTRAP_SECRET)"
    API_PAGE_CURSOR_SECRET="$(credential API_PAGE_CURSOR_SECRET)"
    export JWT_SECRET RBAC_BOOTSTRAP_SECRET API_PAGE_CURSOR_SECRET
  fi
  local name
  for name in API_IDEMPOTENCY_FINGERPRINT_KEY SECRETS_DEV_KMS_KEY; do
    if [[ "${DEPS}" == "local" && -z "${!name:-}" ]]; then
      export "${name}=$(credential "${name}")"
    fi
  done

  # A local commit-signing secret, kept in an ignored file so it is the same on the next run.
  if [[ "${DEPS}" == "local" && -z "${SERVICE_TEMPLATES_SCM_SIGNING_SECRET:-}" ]]; then
    local signing="${REPO_ROOT}/bin/service-templates-signing.key"
    [[ -s "${signing}" ]] || (umask 077 && mkdir -p "${REPO_ROOT}/bin" && openssl rand -hex 32 >"${signing}")
    export SERVICE_TEMPLATES_SCM_SIGNING_SECRET="$(cat "${signing}")"
  fi
  # The GitOps token must be set before the server starts.
  [[ "${DEPS}" != "local" ]] || load_seed_settings
  load_runtime_config
  export IDENTITY_HTTP_ALLOWED_PRIVATE_CIDRS="${IDENTITY_HTTP_ALLOWED_PRIVATE_CIDRS:-127.0.0.1/32}"
  run_migrate
  # The backend on this machine replaces the cluster's; both together exhaust the database's connections.
  if [[ "${DEPS}" == "local" ]]; then
    kubectl -n "${NAMESPACE}" scale deployment/platform-api --replicas=0 >/dev/null 2>&1 || true
    # Its workers share the task queues, so the cluster's code would run some of this backend's workflow steps.
    if [[ -n "${TEMPORAL_HOST_PORT:-}" ]]; then
      kubectl -n "${NAMESPACE}" scale deployment/orchestration-worker --replicas=0 >/dev/null 2>&1 || true
    fi
  fi
  export APP_ENV=development
  export PORT="${LOCAL_API_PORT:-8090}"
  export ADMIN_PORT="${LOCAL_ADMIN_PORT:-8091}"
  export METRICS_PORT="${LOCAL_METRICS_PORT:-9091}"

  cd "${REPO_ROOT}"
  if want_new_build; then
    rm -f "${BINARY}"
    go build -o "${BINARY}" ./src
  fi
}

# A backend on this machine writes no container file for the node agent to read, so its lines go to Loki from here.
# The tenant label is the one the server put on the line from the verified principal.
# shortcut: one request per line, batch them if a chatty local backend slows down.
ship_logs() {
  local line payload
  while IFS= read -r line; do
    printf '%s\n' "${line}"
    [[ "${DEPS}" == "local" && "${line}" == "{"* ]] || continue
    payload="$(jq -cR 'fromjson? | select(.timestamp and .service and .level)
      | (.timestamp | capture("^(?<s>[^.Z]+)([.](?<f>[0-9]+))?Z$")) as $t
      | {streams: [{
          stream: ({service_name: .service, level: .level} + (if .tenant_id then {tenant_id: .tenant_id} else {} end)),
          values: [[((($t.s + "Z") | fromdateiso8601 | tostring) + ((($t.f // "") + "000000000")[0:9])),
            ({body: ., traceid: (.trace_id // ""), spanid: (.span_id // "")} | tojson)]]
        }]}' <<<"${line}")"
    [[ -z "${payload}" ]] || curl -sS -m 2 -o /dev/null -H 'Content-Type: application/json' -d "${payload}" "${LOKI_URL}/loki/api/v1/push" || true
  done
}

dev_tenant() {
  local tenant="${OIDC_TENANT_ID:-$(cluster_setting OIDC_TENANT_ID 2>/dev/null || true)}"
  echo "${tenant:-${DEV_TENANT_ID:-tenant-fintech}}"
}

# Waits for the local backend and prints a short-lived administrator token.
dev_token() {
  local api="http://127.0.0.1:${PORT}" i
  for ((i = 0; i < 60; i++)); do
    curl -sf -m 2 -o /dev/null "${api}/healthz" && break
    sleep 1
  done
  curl -sS -m 15 -H 'Content-Type: application/json' -H @<(printf 'X-Bootstrap-Secret: %s\n' "${RBAC_BOOTSTRAP_SECRET}") \
    -d "{\"subjectId\":\"dev-script\",\"tenantId\":\"$1\",\"roles\":[\"PlatformAdmin\"],\"ttlSeconds\":60}" \
    "${api}/api/v1/auth/token" | sed -n 's/.*"\(accessToken\|token\)":"\([^"]*\)".*/\2/p'
}

# Secrets (such as the GitHub token) cannot be saved until the tenant has an encryption key.
ensure_tenant_key() {
  local api="http://127.0.0.1:${PORT}" tenant token status
  tenant="$(dev_tenant)"
  token="$(dev_token "${tenant}")"
  status="$(curl -sS -m 15 -o /dev/null -w '%{http_code}' -H "Authorization: Bearer ${token}" -H 'Content-Type: application/json' \
    -H "Idempotency-Key: dev-tenant-key-$(date +%s%N)" -d "{\"keyUri\":\"${SECRETS_KEY_URI:-dev://${tenant}}\"}" "${api}/api/v1/secrets/tenant-key")"
  case "${status}" in
    200|201|409) ;;
    *) echo "[WARN] Could not register the encryption key for ${tenant} (HTTP ${status}); saving secrets will fail." >&2 ;;
  esac
}

load_seed_settings() {
  local env_file="${SEED_ENV_FILE:-${REPO_ROOT}/.env.seed.local}"
  [[ -f "${env_file}" ]] || return 0
  set -a
  # shellcheck disable=SC1090
  . "${env_file}"
  set +a
}

# Saves what a fresh database lacks before anything can be published, through the same APIs the portal uses.
# What already exists is left as it is, so it is safe on every start.
seed_platform() (
  local name missing=() api="http://127.0.0.1:${PORT}" token cluster host settings version
  [[ "${DEPS:-local}" == "local" ]] || return 0
  load_seed_settings
  load_tool_defaults seed
  while read -r name; do
    [[ -n "${!name:-}" ]] || missing+=("${name}")
  done < <(tool_setting_names seed)
  if (( ${#missing[@]} )); then
    log_error "Seed skipped, deployments cannot publish. Set in .env.seed.local: ${missing[*]}"
    return 1
  fi
  cluster="$(sed -n '/^  expose:/,/cluster_id:/ s/.*cluster_id: "\([^"]*\)".*/\1/p' "${REPO_ROOT}/config/default.yaml")"
  token="$(dev_token "$(dev_tenant)")"
  [[ -n "${token}" && -n "${cluster}" ]] || die "Seed: no administrator token or platform cluster id"

  # versioned PATH JSON JQ-TEST: writes only when the test says the setting is still unset.
  versioned() {
    settings="$(call GET "${api}$1" "${token}")" || return 1
    if jq -e "$3" <<<"${settings}" >/dev/null; then
      version="$(jq -r '.data.version' <<<"${settings}")"
      call PUT "${api}$1" "${token}" "$2" "If-Match: \"${version}\"" >/dev/null || return 1
      log_info "Seed: saved $1."
    fi
  }
  versioned /api/v1/routing/platform-settings \
    "$(jq -n --argjson lease "${SEED_APPLY_LEASE_SECONDS}" '{applyLeaseSeconds: $lease, egressGatewaySelector: null}')" \
    '.data.applyLeaseSeconds == null' || return 1

  host="$(sed -E 's#^[a-z+]+://##; s#^[^/@]*@##; s#[/:].*##' <<<"${SEED_GITOPS_REPOSITORY_URL}")"
  settings="$(call GET "${api}/api/v1/routing/git-hosts" "${token}")" || return 1
  if ! jq -e --arg host "${host}" 'any(.data[]; .host == $host)' <<<"${settings}" >/dev/null; then
    call POST "${api}/api/v1/routing/git-hosts" "${token}" "$(jq -n --arg host "${host}" '{host: $host}')" "Idempotency-Key: dev-seed-$(date +%s%N)" >/dev/null || return 1
    log_info "Seed: allowed the Git host ${host}."
  fi

  versioned "/api/v1/clusters/${cluster}/mesh/delivery-settings" "$(jq -n \
    --arg url "${SEED_GITOPS_REPOSITORY_URL}" --arg ref "${SEED_GITOPS_REF}" --arg path "${SEED_GITOPS_MANIFEST_PATH}" --arg app "${SEED_ARGOCD_APPLICATION}" \
    --argjson expiry "${SEED_MESH_CHANGE_EXPIRY_SECONDS}" --argjson sync "${SEED_MESH_SYNC_TIMEOUT_SECONDS}" --argjson verify "${SEED_MESH_VERIFY_TIMEOUT_SECONDS}" \
    --argjson ratio "${SEED_MESH_MAX_ERROR_RATIO}" --argjson p99 "${SEED_MESH_MAX_P99_LATENCY_MS}" \
    '{gitRepositoryUrl: $url, gitRef: $ref, manifestPath: $path, argoApplicationName: $app, changeExpirySeconds: $expiry,
      syncTimeoutSeconds: $sync, verifyTimeoutSeconds: $verify, maxErrorRatio: $ratio, maxP99LatencyMs: $p99}')" \
    '.data.version == 0' || return 1
)

# Sets up whatever sign-in still lacks, so starting the portal is the only step. Builds nothing.
require_settings() {
  local name missing=()
  for name in "$@"; do
    [[ -n "${!name:-}" ]] || missing+=("${name}")
  done
  (( ${#missing[@]} == 0 )) || die "Not given (answer the question or set it in .env.server.local): ${missing[*]}"
}

# Asks for one value; Enter keeps the one in brackets. Without a terminal the env file values are used as they are.
ask() {
  local answer=""
  [[ -t 0 ]] || return 0
  read -r -p "$2${!1:+ [${!1}]}: " answer
  [[ -z "${answer}" ]] || export "$1=${answer}"
}

# Polls one setup run or release until it leaves the busy status, then prints its JSON. The platform ends stuck runs.
server_wait() {
  local url="$1" token="$2" busy="$3" out
  while true; do
    out="$(call GET "${url}" "${token}")" || return 1
    [[ "$(jq -r .data.status <<<"${out}")" == "${busy}" ]] || break
    sleep "${SERVER_POLL_SECONDS}"
  done
  printf '%s' "${out}"
}

# Registers a private server, sets it up and deploys to it through the same API the portal uses; SSH stays in the platform.
# Nothing is built unless SERVER_DEPLOY_SOURCE=commit; "image" sends an image that was already built.
server_deploy() (
  local env_file="${SERVER_ENV_FILE:-${REPO_ROOT}/.env.server.local}"
  local api="http://127.0.0.1:${PORT}/api/v1/server-deployment" tool token body server id fingerprint run app release
  for tool in curl jq; do
    command -v "${tool}" >/dev/null || die "${tool} is required"
  done
  if [[ -f "${env_file}" ]]; then
    set -a
    # shellcheck disable=SC1090
    . "${env_file}"
    set +a
  fi
  load_tool_defaults server
  port_listening "${PORT}" || die "the platform is not running on port ${PORT}: run this again in another terminal, choose 1 or 3, then choose 6 here"
  ask SERVER_NAME "Server name"
  ask SERVER_HOST "Server address"
  ask SERVER_PORT "SSH port (Enter for the default)"
  ask SERVER_USER "SSH user"
  ask SERVER_KEY_FILE "Path to the SSH private key"
  ask SERVER_WEB_SERVER "Web server: none, apache, nginx, traefik, caddy, haproxy, envoy or lighttpd"
  ask SERVER_INSTALL_KUBERNETES "Install Kubernetes (k3s)? yes/no"
  ask SERVER_DEPLOY_SOURCE "Deploy: none, image (already built) or commit (builds it)"
  ask SERVER_POLL_SECONDS "Seconds between status checks"
  case "${SERVER_DEPLOY_SOURCE:-}" in
    image|commit)
      ask SERVER_APP_NAME "App name"
      if [[ "${SERVER_DEPLOY_SOURCE}" == "image" ]]; then
        ask SERVER_APP_IMAGE "Image with tag or digest (Enter to give a run id instead)"
        [[ -n "${SERVER_APP_IMAGE:-}" ]] || ask SERVER_IMAGE_RUN_ID "Run id whose image to send"
      else
        ask SERVER_APP_COMMIT_SHA "Commit to build"
        ask SERVER_APP_REPOSITORY_ID "Repository id (needed for a new app)"
        ask SERVER_APP_DOCKERFILE "Dockerfile (Enter for Dockerfile)"
      fi
      ask SERVER_APP_CONTAINER_PORT "Port the app listens on (needed for a new app)"
      ask SERVER_APP_HOSTNAME "Domain (Enter to use the server address; applies to a new app)"
      ;;
  esac
  SERVER_KEY_FILE="${SERVER_KEY_FILE:-}"
  SERVER_KEY_FILE="${SERVER_KEY_FILE/#\~/${HOME}}"
  SERVER_INSTALL_KUBERNETES="${SERVER_INSTALL_KUBERNETES:-}"
  case "${SERVER_INSTALL_KUBERNETES,,}" in
    y|yes) SERVER_INSTALL_KUBERNETES=true ;;
    n|no) SERVER_INSTALL_KUBERNETES=false ;;
  esac
  require_settings SERVER_NAME SERVER_HOST SERVER_USER SERVER_KEY_FILE SERVER_WEB_SERVER SERVER_INSTALL_KUBERNETES SERVER_DEPLOY_SOURCE SERVER_POLL_SECONDS
  [[ -r "${SERVER_KEY_FILE}" ]] || die "cannot read SERVER_KEY_FILE ${SERVER_KEY_FILE}"
  [[ "${SERVER_INSTALL_KUBERNETES}" =~ ^(true|false)$ ]] || die "SERVER_INSTALL_KUBERNETES must be true or false"
  # Everything the chosen source needs is checked before anything is changed on the server.
  case "${SERVER_DEPLOY_SOURCE}" in
    none) ;;
    image)
      require_settings SERVER_APP_NAME
      [[ -n "${SERVER_APP_IMAGE:-}${SERVER_IMAGE_RUN_ID:-}" ]] || die "Give SERVER_APP_IMAGE or SERVER_IMAGE_RUN_ID"
      ;;
    commit) require_settings SERVER_APP_NAME SERVER_APP_COMMIT_SHA ;;
    *) die "SERVER_DEPLOY_SOURCE must be none, image or commit" ;;
  esac
  token="$(dev_token "$(dev_tenant)")" || die "cannot sign in to the local platform (start it with scripts/run/dev.sh backend)"

  server="$(call GET "${api}/servers" "${token}" | jq -c --arg name "${SERVER_NAME}" 'first(.data.items[] | select(.name == $name)) // empty')"
  if [[ -z "${server}" ]]; then
    body="$(jq -n --arg name "${SERVER_NAME}" --arg host "${SERVER_HOST}" --arg user "${SERVER_USER}" --arg port "${SERVER_PORT:-}" --rawfile key "${SERVER_KEY_FILE}" \
      '{name: $name, host: $host, user: $user, privateKey: $key} + (if $port == "" then {} else {port: ($port | tonumber)} end)')"
    server="$(call POST "${api}/servers" "${token}" "${body}" "Idempotency-Key: dev-server-$(date +%s%N)" | jq -c .data)"
    log_info "Registered ${SERVER_NAME}."
  else
    log_info "Using the registered server ${SERVER_NAME} ($(jq -r .host <<<"${server}")); an address, user or key entered now is not applied."
  fi
  id="$(jq -r .id <<<"${server}")"

  # The host key is never accepted on its own: the owner compares it on the server and puts it in the env file.
  if [[ "$(jq -r .trusted <<<"${server}")" != "true" ]]; then
    fingerprint="$(jq -r .fingerprint <<<"${server}")"
    if [[ -z "${SERVER_FINGERPRINT:-}" && -t 0 ]]; then
      local answer=""
      read -r -p "Server fingerprint ${fingerprint}. Does it match the one on the server? [y/N]: " answer
      [[ "${answer,,}" != "y" && "${answer,,}" != "yes" ]] || SERVER_FINGERPRINT="${fingerprint}"
    fi
    [[ -n "${SERVER_FINGERPRINT:-}" ]] || die "Check this fingerprint on the server, then set SERVER_FINGERPRINT=${fingerprint} in .env.server.local"
    [[ "${SERVER_FINGERPRINT}" == "${fingerprint}" ]] || die "SERVER_FINGERPRINT does not match the server's ${fingerprint}; nothing was trusted"
    call POST "${api}/servers/${id}/trust" "${token}" "$(jq -n --arg f "${fingerprint}" '{fingerprint: $f}')" "Idempotency-Key: dev-server-$(date +%s%N)" |
      jq -r '.data.checks[]? | "  \(.name): \(if .ok then "ok" else "failed" end) \(.detail)"'
  fi

  log_info "Setting up ${SERVER_NAME}: web server ${SERVER_WEB_SERVER}, install Kubernetes ${SERVER_INSTALL_KUBERNETES}."
  body="$(jq -n --arg web "${SERVER_WEB_SERVER}" --argjson k8s "${SERVER_INSTALL_KUBERNETES}" '{webServer: $web, installKubernetes: $k8s}')"
  run="$(call POST "${api}/servers/${id}/setup" "${token}" "${body}" "Idempotency-Key: dev-server-$(date +%s%N)" | jq -r .data.id)"
  run="$(server_wait "${api}/servers/${id}/setup-runs/${run}" "${token}" RUNNING)"
  [[ "$(jq -r .data.status <<<"${run}")" == "SUCCEEDED" ]] || die "setup failed: $(jq -r '.data.failure // .data.status' <<<"${run}")"
  [[ "${SERVER_DEPLOY_SOURCE}" != "none" ]] || { log_info "${SERVER_NAME} is set up. Nothing was deployed."; return 0; }

  app="$(call GET "${api}/apps" "${token}" | jq -r --arg name "${SERVER_APP_NAME}" --arg server "${id}" 'first(.data.items[] | select(.name == $name and .serverId == $server) | .id) // empty')"
  if [[ "${SERVER_DEPLOY_SOURCE}" == "image" ]]; then
    body="$(jq -n --arg image "${SERVER_APP_IMAGE:-}" --arg run "${SERVER_IMAGE_RUN_ID:-}" \
      '{source: "image"} + (if $image != "" then {image: $image} else {runId: $run} end)')"
    if [[ -n "${app}" ]]; then
      release="$(call POST "${api}/apps/${app}/deploy" "${token}" "${body}" "Idempotency-Key: dev-server-$(date +%s%N)")"
    else
      require_settings SERVER_APP_CONTAINER_PORT
      body="$(jq -c --arg server "${id}" --arg name "${SERVER_APP_NAME}" --arg port "${SERVER_APP_CONTAINER_PORT}" --arg host "${SERVER_APP_HOSTNAME:-}" \
        '. + {serverId: $server, name: $name, containerPort: ($port | tonumber)} + (if $host == "" then {} else {hostname: $host} end)' <<<"${body}")"
      release="$(call POST "${api}/apps" "${token}" "${body}" "Idempotency-Key: dev-server-$(date +%s%N)")"
    fi
  elif [[ -n "${app}" ]]; then
    body="$(jq -n --arg sha "${SERVER_APP_COMMIT_SHA}" '{source: "commit", commitSha: $sha}')"
    release="$(call POST "${api}/apps/${app}/deploy" "${token}" "${body}" "Idempotency-Key: dev-server-$(date +%s%N)")"
  else
    require_settings SERVER_APP_REPOSITORY_ID SERVER_APP_CONTAINER_PORT
    body="$(jq -n --arg server "${id}" --arg name "${SERVER_APP_NAME}" --arg repo "${SERVER_APP_REPOSITORY_ID}" --arg sha "${SERVER_APP_COMMIT_SHA}" \
      --arg port "${SERVER_APP_CONTAINER_PORT}" --arg host "${SERVER_APP_HOSTNAME:-}" --arg file "${SERVER_APP_DOCKERFILE:-}" \
      '{serverId: $server, name: $name, repositoryId: $repo, commitSha: $sha, containerPort: ($port | tonumber), hostname: $host, dockerfile: $file}')"
    release="$(call POST "${api}/apps" "${token}" "${body}" "Idempotency-Key: dev-server-$(date +%s%N)")"
  fi
  release="$(server_wait "${api}/releases/$(jq -r .data.id <<<"${release}")" "${token}" DEPLOYING)"
  [[ "$(jq -r .data.status <<<"${release}")" == "LIVE" ]] || die "deployment failed: $(jq -r '.data.failure // .data.status' <<<"${release}")"
  log_info "${SERVER_APP_NAME} is live on ${SERVER_NAME}."
)

use_cluster_sign_in() {
  [[ -z "${OIDC_ISSUER_URL:-}" ]] || return 0
  kubectl -n "${NAMESPACE}" get deployment platform-api >/dev/null 2>&1 || return 0
  if ! getent hosts keycloak.localhost >/dev/null; then
    log_info "Adding keycloak.localhost to /etc/hosts (asks for your password once)."
    echo "127.0.0.1 keycloak.localhost" | sudo tee -a /etc/hosts >/dev/null || log_error "Could not add it; sign-in stays off."
  fi
  getent hosts keycloak.localhost >/dev/null || return 0
  if ! sign_in_ready; then
    log_info "Sign-in is not set up yet; setting it up."
    apply_dev_cluster
  fi
  OIDC_ISSUER_URL="$(cluster_setting OIDC_ISSUER_URL)"
  OIDC_TENANT_ID="$(cluster_setting OIDC_TENANT_ID)"
  export OIDC_ISSUER_URL OIDC_TENANT_ID
}

cluster_setting() {
  kubectl -n "${NAMESPACE}" get configmap internal-developer-platform-config -o "jsonpath={.data.$1}"
}

sign_in_ready() {
  local issuer
  issuer="$(cluster_setting OIDC_ISSUER_URL)"
  [[ -n "${issuer}" ]] && kubectl -n "${NAMESPACE}" get configmap sign-in-ready >/dev/null 2>&1 || return 1
  keep_forward keycloak 8081
  keep_forward mailpit 8025
  curl -sf -o /dev/null --retry 10 --retry-delay 2 --retry-connrefused "${issuer}/.well-known/openid-configuration"
}

# Says what will be installed and what it means for the app, and asks before doing it.
ensure_portal_packages() {
  local dir="${REPO_ROOT}/typescript-modules" answer=""
  [[ ! "${dir}/node_modules/.package-lock.json" -nt "${dir}/package-lock.json" ]] || return 0
  log_info "The portal packages are missing or out of date. This downloads them into ${dir}/node_modules (npm ci)."
  log_info "The portal starts afterwards. A portal that is already running must be stopped and started again."
  [[ ! -t 0 ]] || read -r -p "Install them now? [Y/n]: " answer
  [[ "${answer}" != [nN]* ]] || die "nothing was installed; the portal cannot start without its packages"
  (cd "${dir}" && npm ci)
  log_success "Packages installed. Starting the portal."
}

prepare_portal() {
  use_cluster_sign_in
  ensure_portal_packages
  kubectl -n "${NAMESPACE}" scale deployment/developer-portal --replicas=0 >/dev/null 2>&1 || true
  # A cluster deploy leaves a forward to the built portal on this port; the live one takes over.
  pkill -f "svc/developer-portal 7007:7007" 2>/dev/null || true
  # Signing in without a password is for automated tests only; ask for it with DEV_AUTO_LOGIN=1.
  if [[ "${DEV_AUTO_LOGIN:-}" == "1" ]]; then
    export DEV_BOOTSTRAP_SECRET="${DEV_BOOTSTRAP_SECRET:-$(credential RBAC_BOOTSTRAP_SECRET 2>/dev/null || true)}"
  fi
  if [[ "${DEPS:-local}" == "local" ]]; then
    forward_observability
    if [[ -z "${OTEL_EXPORTER_OTLP_ENDPOINT:-}" ]] && local_dependency "OTel Collector" "${NAMESPACE}" "otel-collector" 4318 4318 0 "${PROBE_HTTP}" && port_listening 4318; then
      export OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:4318"
    fi
  fi
  export APP_BUILD_REVISION="${APP_BUILD_REVISION:-$(git -C "${REPO_ROOT}" rev-parse HEAD)}"
  export DEV_TOOL_GRAFANA_URL="${DEV_TOOL_GRAFANA_URL:-http://localhost:${LOCAL_GRAFANA_PORT:-3000}}"
  export DEV_TOOL_GRAFANA_USER="${DEV_TOOL_GRAFANA_USER:-$(grafana_env GF_SECURITY_ADMIN_USER)}"
  export DEV_TOOL_GRAFANA_USER="${DEV_TOOL_GRAFANA_USER:-admin}"
  export DEV_TOOL_GRAFANA_PASSWORD="${DEV_TOOL_GRAFANA_PASSWORD:-$(grafana_env GF_SECURITY_ADMIN_PASSWORD)}"
  export DEV_TOOL_ARGOCD_URL="${DEV_TOOL_ARGOCD_URL:-${ARGOCD_SERVER_URL:-https://127.0.0.1:8085}}"
  export DEV_TOOL_ARGOCD_USER="${DEV_TOOL_ARGOCD_USER:-admin}"
  export DEV_TOOL_ARGOCD_PASSWORD="${DEV_TOOL_ARGOCD_PASSWORD:-$(kubectl -n "${ARGOCD_NAMESPACE}" get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' 2>/dev/null | base64 -d || true)}"
  if kubectl -n "${NAMESPACE}" get service temporal >/dev/null 2>&1; then
    export DEV_TOOL_TEMPORAL_URL="${DEV_TOOL_TEMPORAL_URL:-temporal.${NAMESPACE}.svc:7233}"
    export DEV_TOOL_TEMPORAL_NOTE="${DEV_TOOL_TEMPORAL_NOTE:-gRPC address; no login. No web UI is deployed.}"
  fi
  export NEXT_PUBLIC_BACKEND_URL=""
  if [[ -z "${BACKEND_URL:-}" ]]; then
    if port_listening "${LOCAL_API_PORT:-8090}"; then
      export BACKEND_URL="http://127.0.0.1:${LOCAL_API_PORT:-8090}"
    elif port_listening 8080; then
      export BACKEND_URL="http://127.0.0.1:8080"
    elif kubectl -n "${NAMESPACE}" get svc platform-api >/dev/null 2>&1; then
      start_port_forward "${NAMESPACE}" "platform-api" 8080 8080
      export BACKEND_URL="http://127.0.0.1:8080"
    fi
  fi
}

# Only a backend on this machine can build (it needs Docker), so the portal gets one unless builds are turned off.
if [[ "${MODE}" == "portal" && "${BUILD_SERVER_ENABLED:-true}" != "false" ]] && ! port_listening "${LOCAL_API_PORT:-8090}"; then
  MODE=all
fi

if [[ "${MODE}" == "cluster" ]]; then
  update_cluster
elif [[ "${MODE}" == "sign-in" ]]; then
  apply_dev_cluster
elif [[ "${MODE}" == "deps" ]]; then
  prepare_local_dependencies
  # A caller that starts its own server reads these from the file.
  if [[ -n "${DEV_ENV_FILE:-}" ]]; then
    (
      umask 077
      for name in IMAGE_SECURITY_TRIVY_BINARY IMAGE_SECURITY_SCANNER_URL ARGOCD_SERVER_URL ARGOCD_TOKEN SSL_CERT_FILE; do
        [[ -z "${!name:-}" ]] || printf 'export %s=%q\n' "${name}" "${!name}"
      done >"${DEV_ENV_FILE}"
    )
  fi
  trap - EXIT INT TERM # leave the port forwards running for the caller
elif [[ "${MODE}" == "private-server" ]]; then
  export PORT="${LOCAL_API_PORT:-8090}"
  RBAC_BOOTSTRAP_SECRET="${RBAC_BOOTSTRAP_SECRET:-$(credential RBAC_BOOTSTRAP_SECRET)}"
  server_deploy
elif [[ "${MODE}" == "seed" ]]; then
  export PORT="${LOCAL_API_PORT:-8090}"
  RBAC_BOOTSTRAP_SECRET="${RBAC_BOOTSTRAP_SECRET:-$(credential RBAC_BOOTSTRAP_SECRET)}"
  seed_platform
elif [[ "${MODE}" == "backend" ]]; then
  prepare_backend
  { ensure_tenant_key; seed_platform || true; } &
  serve_backend &
  CHILD_PIDS+=("$!")
  wait "$!"
elif [[ "${MODE}" == "portal" ]]; then
  prepare_portal
  cd "${REPO_ROOT}/typescript-modules"
  exec npm run dev
else
  export BACKEND_URL="http://127.0.0.1:${LOCAL_API_PORT:-8090}"
  prepare_backend
  serve_backend &
  CHILD_PIDS+=("$!")
  ensure_tenant_key
  seed_platform || true
  prepare_portal
  cd "${REPO_ROOT}/typescript-modules"
  npm run dev
fi
