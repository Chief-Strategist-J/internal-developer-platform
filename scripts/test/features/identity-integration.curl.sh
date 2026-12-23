#!/usr/bin/env bash
echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 73] POST /api/v1/identity/issuers & GET /api/v1/identity/providers"
echo "--------------------------------------------------------------------------------"
ID_ADMIN_TOKEN_RESP=$(curl --noproxy "*" -s -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/auth/token" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d '{"subjectId":"id-admin-curl","tenantId":"system-admin","roles":["PlatformAdmin"],"ttlSeconds":3600}')
ID_ADMIN_TOKEN=$(echo "${ID_ADMIN_TOKEN_RESP}" | grep -o '"accessToken":"[^"]*' | cut -d'"' -f4)
ID_ISSUER_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/identity/issuers" \
  -H "Authorization: Bearer ${ID_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: system-admin" \
  -H "Idempotency-Key: idem-curl-iss-$(date +%s%N)" \
  -H "Content-Type: application/json" \
  -d '{"tenantId":"system-admin","issuerUrl":"https://curl-idp.example.com","clientId":"curl-client"}')
if echo "${ID_ISSUER_RESP}" | grep -q "201 Created"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/identity/issuers returned 201 Created"
else
    echo "${ID_ISSUER_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created from POST /api/v1/identity/issuers"
    exit 1
fi
ID_PROVIDERS_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/identity/providers" \
  -H "Authorization: Bearer ${ID_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: system-admin")
if echo "${ID_PROVIDERS_RESP}" | grep -q "200 OK"; then
    echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/identity/providers returned 200 OK"
else
    echo "${ID_PROVIDERS_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK from GET /api/v1/identity/providers"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 74] SCIM Users, Groups, Role Mappings & Reconciliation"
echo "--------------------------------------------------------------------------------"
ID_SCIM_USER_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/identity/scim/v2/Users" \
  -H "Authorization: Bearer ${ID_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: system-admin" \
  -H "Idempotency-Key: idem-curl-scim-usr-$(date +%s%N)" \
  -H "Content-Type: application/json" \
  -d '{"tenantId":"system-admin","issuer":"https://curl-idp.example.com","subject":"alice-curl-sub","email":"alice-curl@example.com","displayName":"Alice Curl","groups":["grp-curl-sre"]}')
if echo "${ID_SCIM_USER_RESP}" | grep -q "201 Created"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/identity/scim/v2/Users returned 201 Created"
else
    echo "${ID_SCIM_USER_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created from POST /api/v1/identity/scim/v2/Users"
    exit 1
fi

ID_SCIM_GRP_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/identity/scim/v2/Groups" \
  -H "Authorization: Bearer ${ID_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: system-admin" \
  -H "Idempotency-Key: idem-curl-scim-grp-$(date +%s%N)" \
  -H "Content-Type: application/json" \
  -d '{"tenantId":"system-admin","groupId":"grp-curl-sre","displayName":"Curl SRE Team"}')
if echo "${ID_SCIM_GRP_RESP}" | grep -q "503 Service Unavailable"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/identity/scim/v2/Groups refused: groups are not stored yet (503)"
else
    echo "${ID_SCIM_GRP_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Expected 503 from POST /api/v1/identity/scim/v2/Groups"
    exit 1
fi

ID_MAP_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/identity/group-mappings" \
  -H "Authorization: Bearer ${ID_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: system-admin" \
  -H "Idempotency-Key: idem-curl-map-$(date +%s%N)" \
  -H "Content-Type: application/json" \
  -d '{"tenantId":"system-admin","groupId":"grp-curl-sre","roleName":"platform-viewer","scope":"staging"}')
if echo "${ID_MAP_RESP}" | grep -q "201 Created"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/identity/group-mappings returned 201 Created"
else
    echo "${ID_MAP_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created from POST /api/v1/identity/group-mappings"
    exit 1
fi

ID_MAP_ID=$(echo "${ID_MAP_RESP}" | grep -o '"id":"[^"]*' | head -n 1 | cut -d'"' -f4)
ID_APPROVER_TOKEN="$(mint_tenant_admin_token "http://127.0.0.1:${CLI_PORT}" "${RBAC_BOOTSTRAP_SECRET}" "system-admin" "sec-lead")"
ID_MAP_APP_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/identity/group-mappings:approve" \
  -H "Authorization: Bearer ${ID_APPROVER_TOKEN}" \
  -H "X-Tenant-Id: system-admin" \
  -H "Idempotency-Key: idem-curl-mapapp-$(date +%s%N)" \
  -H "Content-Type: application/json" \
  -d "{\"tenantId\":\"system-admin\",\"id\":\"${ID_MAP_ID}\",\"approver\":\"sec-lead\"}")
if echo "${ID_MAP_APP_RESP}" | grep -q "200 OK"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/identity/group-mappings:approve returned 200 OK"
else
    echo "${ID_MAP_APP_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK from POST /api/v1/identity/group-mappings:approve"
    exit 1
fi

ID_RECON_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/identity/reconcile:trigger" \
  -H "Authorization: Bearer ${ID_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: system-admin" \
  -H "Idempotency-Key: idem-curl-recon-$(date +%s%N)" \
  -H "Content-Type: application/json" \
  -d '{"tenantId":"system-admin","roster":{"activeUsers":[{"issuer":"https://curl-idp.example.com","subject":"alice-curl-sub"}],"lastCount":1}}')
if echo "${ID_RECON_RESP}" | grep -q "200 OK"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/identity/reconcile:trigger returned 200 OK"
else
    echo "${ID_RECON_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK from POST /api/v1/identity/reconcile:trigger"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 75] Identity Break-Glass Dual Custody, WIF & Audit Logs"
echo "--------------------------------------------------------------------------------"
ID_BG_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/identity/break-glass:activate" \
  -H "Authorization: Bearer ${ID_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: system-admin" \
  -H "Idempotency-Key: idem-curl-bg-$(date +%s%N)" \
  -H "Content-Type: application/json" \
  -d '{"tenantId":"system-admin","holderOne":"op-1","holderTwo":"op-2","reason":"curl verification"}')
if echo "${ID_BG_RESP}" | grep -q "503 Service Unavailable"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/identity/break-glass:activate refused with 503 (no access grant is implemented)"
else
    echo "${ID_BG_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Expected 503 from POST /api/v1/identity/break-glass:activate"
    exit 1
fi

ID_WIF_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/identity/workload-identities" \
  -H "Authorization: Bearer ${ID_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: system-admin" \
  -H "Idempotency-Key: idem-curl-wif-$(date +%s%N)" \
  -H "Content-Type: application/json" \
  -d '{"tenantId":"system-admin","appName":"payments-curl","envUid":"prod-us-c1","k8sSa":"payments-sa","gcpSa":"payments@idp.iam.gserviceaccount.com","spiffeId":"spiffe://idp.svc.id.goog/ns/prod-us-c1/sa/payments-sa"}')
if echo "${ID_WIF_RESP}" | grep -q "201 Created"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/identity/workload-identities returned 201 Created"
else
    echo "${ID_WIF_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created from POST /api/v1/identity/workload-identities"
    exit 1
fi

ID_AUDIT_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/identity/audit-logs?tenantId=system-admin" \
  -H "Authorization: Bearer ${ID_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: system-admin")
if echo "${ID_AUDIT_RESP}" | grep -q "200 OK"; then
    echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/identity/audit-logs returned 200 OK"
else
    echo "${ID_AUDIT_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK from GET /api/v1/identity/audit-logs"
    exit 1
fi


probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" GET "/api/v1/identity/oidc/authorize?issuer=https://curl-idp.example.com&redirect_uri=https://idp.internal/cb" "200|302|400|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" GET "/api/v1/identity/oidc/callback?code=bad&state=bad" "200|400|401|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" GET "/api/v1/identity/sessions?tenantId=system-admin" "200|400"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" POST "/api/v1/identity/sessions:refresh" "200|400|401|404" '{"sessionId":"missing","refreshToken":"missing"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" POST "/api/v1/identity/sessions:logout" "200|400|404" '{"sessionId":"missing"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" POST "/api/v1/identity/oidc/backchannel-logout" "200|400|401|422" '{"logout_token":"invalid"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" POST "/api/v1/identity/ssf/events" "200|202|400|401|422" '{"event":"caep"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" POST "/api/v1/identity/ci-trust" "200|201|400|422" '{"tenantId":"system-admin","issuer":"https://token.actions.githubusercontent.com","repository":"Chief-Strategist-J/idp"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" GET "/api/v1/identity/ci-trust?tenantId=system-admin" "200"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" POST "/api/v1/identity/tokens:exchange" "200|400|401|403|422" '{"subjectToken":"bad","audience":"idp"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" POST "/api/v1/identity/users:approve" "200|400|404|422" '{"tenantId":"system-admin","userId":"missing"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" POST "/api/v1/identity/mfa:step-up" "200|400|401|422" '{"tenantId":"system-admin","userId":"alice","factor":"webauthn"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" POST "/api/v1/identity/oidc/callback" "200|400|401|404|422" '{"code":"bad","state":"bad"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" GET "/api/v1/identity/scim/v2/Users?tenantId=system-admin" "200|400"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" GET "/api/v1/identity/scim/v2/Users/scim-user-curl-1?tenantId=system-admin" "200|400|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" PATCH "/api/v1/identity/scim/v2/Users/scim-user-curl-1" "200|400|404|422" '{"active":true}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" DELETE "/api/v1/identity/scim/v2/Users/scim-user-curl-1?tenantId=system-admin" "200|204|400|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" GET "/api/v1/identity/scim/v2/Groups?tenantId=system-admin" "200|400"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" GET "/api/v1/identity/group-mappings?tenantId=system-admin" "200|400"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" DELETE "/api/v1/identity/group-mappings/map-curl-1?tenantId=system-admin" "200|204|400|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" POST "/api/v1/identity/providers" "200|201|400|409|422" '{"tenantId":"system-admin","issuer":"https://curl-idp.example.com","clientId":"idp-cli"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" GET "/api/v1/identity/issuers?tenantId=system-admin" "200|400"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" GET "/api/v1/identity/users/user-curl-1?tenantId=system-admin" "200|400|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" PATCH "/api/v1/identity/users/user-curl-1" "200|400|404|422" '{"status":"active"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" DELETE "/api/v1/identity/users/user-curl-1?tenantId=system-admin" "200|204|400|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" DELETE "/api/v1/identity/sessions/sess-curl-1?tenantId=system-admin" "200|204|400|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" DELETE "/api/v1/identity/ci-trust/trust-curl-1?tenantId=system-admin" "200|204|400|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/identity/workload-identities?tenantId=fintech-team&appName=ledger-worker&envUid=fintech-dev" "200"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ID_ADMIN_TOKEN}" "system-admin" GET "/api/v1/identity/workload-identities?tenantId=system-admin" "200|400|404"
