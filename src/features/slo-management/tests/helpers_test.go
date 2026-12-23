package tests

import (
	"bytes"
	"encoding/json"
	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"net/http"
	"net/http/httptest"
)

func compliantSLODefinition() contracts.SLODefinition {
	return contracts.SLODefinition{
		TenantID:              "tenant-alpha",
		ServiceName:           "checkout-api",
		Namespace:             "checkout-prod",
		OwnerGroup:            "payments-team",
		Name:                  "http-availability",
		SLIKind:               contracts.SLIKindAvailability,
		TargetPpm:             999000,
		WindowDays:            30,
		GoodEventsQuery:       `http_requests_total{service="checkout-api",status!~"5.."}`,
		TotalEventsQuery:      `http_requests_total{service="checkout-api"}`,
		LatencyThresholdMs:    0,
		MinTrafficFloor:       100,
		MinAbsoluteErrorCount: 5,
		FreezeMode:            contracts.FreezeModeEnforce,
		CRDFamily:             contracts.CRDFamilySloth,
	}
}

func doSLOReq(mux *http.ServeMux, method string, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func buildCreateSLODTO() contracts.CreateSLORequestDTO {
	s := compliantSLODefinition()
	return contracts.CreateSLORequestDTO{
		TenantID: s.TenantID, ServiceName: s.ServiceName, Namespace: s.Namespace,
		OwnerGroup: s.OwnerGroup, Name: s.Name, SLIKind: string(s.SLIKind),
		TargetPpm: s.TargetPpm, WindowDays: s.WindowDays, GoodEventsQuery: s.GoodEventsQuery,
		TotalEventsQuery: s.TotalEventsQuery, MinTrafficFloor: s.MinTrafficFloor,
		MinAbsoluteErrorCount: s.MinAbsoluteErrorCount, FreezeMode: string(s.FreezeMode), CRDFamily: string(s.CRDFamily),
	}
}

func int64Ptr(v int64) *int64 {
	return &v
}

func testPolicyConfig() contracts.SLOPolicyConfig {
	return contracts.SLOPolicyConfig{
		EvalIntervalSeconds:       60,
		MinTrafficFloor:           100,
		MinAbsoluteErrorCount:     5,
		FreezeThresholdPpm:        int64Ptr(0),
		AutoRecoveryHysteresisPpm: int64Ptr(50000),
		OverrideMaxTTLSeconds:     86400,
		Critical:                  contracts.BurnWindowRule{BurnRateMilli: 14400, LongWindowSeconds: 3600, ShortWindowSeconds: 300},
		Severe:                    contracts.BurnWindowRule{BurnRateMilli: 6000, LongWindowSeconds: 21600, ShortWindowSeconds: 1800},
		Slow:                      contracts.BurnWindowRule{BurnRateMilli: 1000, LongWindowSeconds: 259200, ShortWindowSeconds: 21600},
		DefaultPageLimit:          50,
		MaxPageLimit:              100,
		DefaultFreezeMode:         contracts.FreezeModeEnforce,
		AllowedApproverRoles:      []string{"VP_ENGINEERING", "DIRECTOR"},
	}
}
