#!/usr/bin/env bash
# Shared helpers for the contract-first curl suites in scripts/test/features/*.curl.sh that run against a deployed API.
# Env (same names as environment-management.curl.sh):
#   API_URL or API_BASE          base URL of the API (default http://127.0.0.1:8080)
#   RBAC_BOOTSTRAP_SECRET        required: used only to mint the admin and developer tokens
#   TENANT_ID                    tenant to act for (default: a fresh acme-<feature>-<run> tenant per run)
#   INCIDENT_WEBHOOK_TOKEN       optional: tenant webhook token for the Alertmanager webhook checks
# Needs: curl, jq. Writes nothing outside a mktemp directory. Every run uses a unique suffix (${RUN}) so reruns never collide.

CC_URL="${API_URL:-${API_BASE:-http://127.0.0.1:8080}}"
RUN="$(date +%s)"
CALLS=0
FAILS=0
WORK=""
FEATURE=""

fail() { echo "FAIL: $*"; FAILS=$((FAILS + 1)); }
note() { echo "NOTE: $*"; }
ok() { echo "ok   $*"; }

# cc_init <feature-slug>: mints the tokens and prepares the per-run work directory.
cc_init() {
  FEATURE="$1"
  command -v jq >/dev/null 2>&1 || { echo "jq is required" >&2; exit 2; }
  : "${RBAC_BOOTSTRAP_SECRET:?set RBAC_BOOTSTRAP_SECRET to mint test tokens}"
  TENANT_ID="${TENANT_ID:-acme-${FEATURE}-${RUN}}"
  WORK="$(mktemp -d)"
  trap 'rm -rf "${WORK}"' EXIT
  printf 'header = "X-Bootstrap-Secret: %s"\n' "${RBAC_BOOTSTRAP_SECRET}" > "${WORK}/bootstrap"
  mint admin "admin-${FEATURE}" '"PlatformAdmin","Admin"'
  cp "${WORK}/admin" "${WORK}/auth"
  mint developer "dev-${FEATURE}" '"Developer"'
  echo "== ${FEATURE}: API=${CC_URL} tenant=${TENANT_ID} run=${RUN}"
}

mint() {
  local file="$1" subject="$2" roles="$3" tok
  tok="$(curl -fsS --noproxy "*" -K "${WORK}/bootstrap" -X POST "${CC_URL}/api/v1/auth/token" -H "Content-Type: application/json" \
    -d "{\"subjectId\":\"${subject}\",\"tenantId\":\"${TENANT_ID}\",\"roles\":[${roles}],\"ttlSeconds\":1800}" |
    jq -r '.data.token // .token // .data.accessToken // .accessToken // empty')" || tok=""
  [[ -n "${tok}" ]] || { echo "could not mint a ${file} token for ${TENANT_ID}" >&2; exit 2; }
  printf 'header = "Authorization: Bearer %s"\n' "${tok}" > "${WORK}/${file}"
}

# call <expected statuses> <method> <path> [json body] [If-Match] [auth: auth|developer|none] [Idempotency-Key|none] [extra headers, one per line]
# Leaves the status in CODE, the response in ${WORK}/body and the headers in ${WORK}/hdr.
call() {
  local expected="$1" method="$2" path="$3" body="${4:-}" match="${5:-}" auth="${6:-auth}" key="${7:-}" extra="${8:-}"
  CALLS=$((CALLS + 1))
  local trace
  trace="$(printf '%016x%016x' "${RUN}" "${CALLS}")"
  local args=(-sS --noproxy "*" --max-time 30 -o "${WORK}/body" -D "${WORK}/hdr" -w '%{http_code}' -X "${method}"
    -H "Accept: application/json" -H "X-Request-Id: cc-${FEATURE}-${RUN}-${CALLS}" -H "Traceparent: 00-${trace}-0011223344556677-01")
  [[ "${auth}" == "none" ]] || args+=(-K "${WORK}/${auth}")
  [[ "${auth}" == "none" || "${extra}" == X-Tenant-Id:* ]] || args+=(-H "X-Tenant-Id: ${TENANT_ID}")
  if [[ -n "${body}" ]]; then
    printf '%s' "${body}" > "${WORK}/request"
    args+=(-H "Content-Type: application/json" --data-binary "@${WORK}/request")
  fi
  if [[ "${method}" != "GET" && "${method}" != "HEAD" && "${key}" != "none" ]]; then
    args+=(-H "Idempotency-Key: ${key:-cc-${FEATURE}-${RUN}-${CALLS}}")
  fi
  if [[ -n "${match}" ]]; then
    [[ "${match}" == \"* || "${match}" == W/* ]] || match="\"${match}\""
    args+=(-H "If-Match: ${match}")
  fi
  if [[ -n "${extra}" ]]; then
    local h
    while IFS= read -r h; do [[ -z "${h}" ]] || args+=(-H "${h}"); done <<< "${extra}"
  fi
  CODE="$(curl "${args[@]}" "${CC_URL}${path}")" || CODE="curl-error"
  if [[ " ${expected} " == *" ${CODE} "* ]]; then
    ok "${CODE} ${method} ${path}"
    case "${CODE}" in
      401 | 429 | 5* | curl-error) ;;
      *)
        if [[ "$(hdr X-Idempotency-Replayed)" == "true" ]]; then
          [[ -n "$(hdr X-Trace-Id)" ]] || fail "missing X-Trace-Id on idempotent replay for ${method} ${path}"
        else
          traced "${trace}" "${method} ${path}"
        fi
        ;;
    esac
  else
    fail "${CODE} (want ${expected}) ${method} ${path}: $(head -c 400 "${WORK}/body" | tr -d '\n')"
  fi
}

traced() {
  local got
  got="$(tr -d '\r' < "${WORK}/hdr" | sed -n 's/^[Xx]-[Tt]race-[Ii]d: //p' | head -n 1)"
  [[ "${got}" == "$1" ]] || fail "X-Trace-Id '${got}' != sent trace '$1' for $2"
}

field() { jq -r "$1" "${WORK}/body"; }
hdr() { tr -d '\r' < "${WORK}/hdr" | sed -n "s/^$1: //Ip" | head -n 1; }

# expect <jq boolean expression> <label>: assertion on the last response body.
expect() { jq -e "$1" "${WORK}/body" >/dev/null 2>&1 && ok "shape: $2" || fail "shape: $2 ($1) in $(head -c 300 "${WORK}/body" | tr -d '\n')"; }

# Success envelope shared by the feature contracts: success, statusCode, data, meta{traceId,requestId,correlationId,timestamp,apiVersion}.
expect_envelope() {
  expect '.success == true and (.statusCode|type=="number") and has("data") and (.meta.traceId|type=="string") and (.meta.requestId|type=="string") and (.meta.timestamp|type=="string")' "${1:-success envelope}"
}

# expect_keys <jq path> <key>...: the object (or first array element) at the path has every listed key (contract "required" list).
expect_keys() {
  local base="$1" ks
  shift
  ks="$(printf '"%s",' "$@")"
  expect "(${base}) as \$d | (if (\$d|type)==\"array\" then \$d[0:1] else [\$d] end) | all(.[]; . as \$o | [${ks%,}] | all(.[]; . as \$w | \$o | has(\$w)))" "${base} has $*"
}

# RFC 9457 problem body; the nine fields every ProblemDetails schema requires, with the status matching the HTTP code.
expect_problem() {
  expect ".type and .title and .detail and .code and (.status == ${CODE}) and (.retryable|type==\"boolean\") and .traceId and .requestId and .correlationId" "problem+json for ${CODE}"
  local ct
  ct="$(hdr Content-Type)"
  [[ "${ct}" == application/problem+json* ]] && ok "Content-Type ${ct}" || fail "Content-Type '${ct}' is not application/problem+json"
}

# Contract rows that only require "detail" (service-templates, slo-management ProblemDetails).
expect_problem_detail() { expect '.detail' "problem carries detail"; }

# expect_page: list endpoints carry meta.page.hasMore.
expect_page() { expect '(((.data|type)=="array") or ((.data.items|type)=="array")) and (.meta.page.hasMore|type=="boolean")' "paged list (data[] or data.items[], meta.page.hasMore)"; }

# replay <expected status> <method> <path> <body> [If-Match]: same Idempotency-Key twice must return the same status and data.
replay() {
  local expected="$1" method="$2" path="$3" body="$4" match="${5:-}" key="cc-replay-${FEATURE}-${RUN}-${CALLS}" first
  call "${expected}" "${method}" "${path}" "${body}" "${match}" auth "${key}"
  first="$(jq -cS '.data' "${WORK}/body" 2>/dev/null)"
  call "${expected}" "${method}" "${path}" "${body}" "${match}" auth "${key}"
  [[ "$(jq -cS '.data' "${WORK}/body" 2>/dev/null)" == "${first}" ]] && ok "idempotent replay returned the same data" || fail "replay of ${method} ${path} changed the data"
}

# auth_matrix <method> <path> [body]: missing credential is 401; an under-privileged Developer on a write is 403 (only when asked).
unauth() { call 401 "$1" "$2" "${3:-}" "" none none; expect_problem; }
forbidden() { call 403 "$1" "$2" "${3:-}" "" developer; expect_problem; }

# external <system> <config hint> <method> <path> <contract statuses> [body]: operations that need GitHub, GitLab, a scanner, PagerDuty or Argo CD.
# Passes with the real result when the system is configured; otherwise asserts the documented fail-closed status and says so.
external() {
  local system="$1" hint="$2" method="$3" path="$4" statuses="$5" body="${6:-}"
  call "${statuses}" "${method}" "${path}" "${body}"
  case "${CODE}" in
    503 | 424 | 501) note "${system} is not configured (${hint}); ${method} ${path} failed closed with ${CODE} as the contract documents"; expect_problem ;;
    *) ok "${system} reachable: ${method} ${path} -> ${CODE}" ;;
  esac
}

# Realistic data generators.
_expand_dur() {
  local v="$1"
  if [[ "${v}" =~ ^([0-9]+)([smhd])$ ]]; then
    case "${BASH_REMATCH[2]}" in
      s) v="${BASH_REMATCH[1]} seconds" ;;
      m) v="${BASH_REMATCH[1]} minutes" ;;
      h) v="${BASH_REMATCH[1]} hours" ;;
      d) v="${BASH_REMATCH[1]} days" ;;
    esac
  fi
  printf '%s' "${v}"
}
iso_in() { date -u -d "+$(_expand_dur "$1")" +%Y-%m-%dT%H:%M:%SZ; }
iso_ago() { date -u -d "-$(_expand_dur "$1")" +%Y-%m-%dT%H:%M:%SZ; }
digest() { printf 'sha256:%s' "$(printf '%s' "$1-${RUN}" | sha256sum | cut -d' ' -f1)"; }
month_now() { date -u +%Y-%m; }

cc_finish() {
  echo "${FEATURE}: calls=${CALLS} failures=${FAILS}"
  [[ "${FAILS}" -eq 0 ]]
}
