/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY PROBE SERVICE (V.3 role 06, Invariant B)

 1. Role:
    - Claims due health checks and investigations and runs them.
 2. Invariants:
    - A check runs through the tenant's Blackbox exporter; when the exporter gives no answer nothing is recorded. Zero inline comments below this header.
*/
package service

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	headerScrapeTimeout = "X-Prometheus-Scrape-Timeout-Seconds"
)

func mirrorID(tenantID, externalID string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(tenantID+"/"+externalID)).String()
}

func applicationSpec(c contracts.ApplicationCheck) contracts.HealthCheckSpec {
	spec := c.Spec
	spec.ExternalID = c.ID
	if spec.Name == "" {
		spec.Name = c.ID
	}
	if spec.Module == "" {
		spec.Module = map[string]string{contracts.CheckHTTP: contracts.BlackboxModuleHTTP, contracts.CheckTCP: contracts.BlackboxModuleTCP}[spec.Type]
	}
	return spec
}

func (s *OperationsService) AdoptApplicationChecks(ctx context.Context) error {
	if s.d.AppChecks == nil {
		return nil
	}
	after := ""
	for {
		page, err := s.d.AppChecks.Checks(ctx, after, s.d.Settings.WorkerBatch)
		if err != nil {
			return err
		}
		if err := s.adopt(ctx, page); err != nil {
			return err
		}
		if len(page) < s.d.Settings.WorkerBatch {
			return nil
		}
		last := page[len(page)-1]
		after = last.TenantID + "/" + last.ID
	}
}

func (s *OperationsService) adopt(ctx context.Context, page []contracts.ApplicationCheck) error {
	if len(page) == 0 {
		return nil
	}
	tenants, ids := make([]string, len(page)), make([]string, len(page))
	for i, c := range page {
		tenants[i], ids[i] = c.TenantID, mirrorID(c.TenantID, c.ID)
	}
	known, err := s.d.Store.Known(ctx, tenants, ids)
	if err != nil {
		return err
	}
	for i, c := range page {
		if known[ids[i]] {
			continue
		}
		if err := s.insertCheck(ctx, ids[i], c); err != nil {
			instrument.Log(ctx, observability.LogLevelWarn, "application health check was not adopted", observability.Field{Key: "id", Value: c.ID})
		}
	}
	return nil
}

func (s *OperationsService) insertCheck(ctx context.Context, id string, c contracts.ApplicationCheck) error {
	return s.storeCheck(ctx, id, c.TenantID, applicationSpec(c))
}

func (s *OperationsService) storeCheck(ctx context.Context, id, tenantID string, spec contracts.HealthCheckSpec) error {
	if err := rules.CheckHealthCheck(spec); err != nil {
		return err
	}
	res := contracts.Resource{ID: id, TenantID: tenantID, Kind: contracts.KindHealthCheck}
	var err error
	if res.Body, err = json.Marshal(spec); err != nil {
		return err
	}
	if res.Status, err = json.Marshal(contracts.CheckStatus{State: contracts.StateUnknown}); err != nil {
		return err
	}
	now := time.Now().UTC()
	return s.d.Store.Insert(ctx, res, &now)
}

func (s *OperationsService) currentSpec(ctx context.Context, res contracts.Resource, spec contracts.HealthCheckSpec) (contracts.HealthCheckSpec, bool, error) {
	if spec.ExternalID == "" || s.d.AppChecks == nil {
		return spec, true, nil
	}
	check, found, err := s.d.AppChecks.Check(ctx, res.TenantID, spec.ExternalID)
	if err != nil || !found {
		if err == nil {
			err = s.d.Store.Delete(ctx, res.TenantID, res.Kind, res.ID, res.Version)
		}
		return spec, false, err
	}
	next := applicationSpec(check)
	if next == spec {
		return spec, true, nil
	}
	if res.Body, err = json.Marshal(next); err != nil {
		return spec, false, err
	}
	return next, true, s.d.Store.Update(ctx, res, res.Version)
}

func (s *OperationsService) RunDue(ctx context.Context) error {
	due, err := s.d.Store.ClaimDue(ctx, time.Now().UTC(), s.d.Settings.WorkerLease, s.d.Settings.WorkerBatch)
	if err != nil {
		return err
	}
	for _, res := range due {
		run := s.runCheck
		if res.Kind == contracts.KindInvestigation {
			run = s.runInvestigation
		}
		if err := run(ctx, res); err != nil {
			instrument.Log(ctx, observability.LogLevelWarn, "monitoring work was not completed", observability.Field{Key: "kind", Value: res.Kind}, observability.Field{Key: "id", Value: res.ID})
		}
	}
	return nil
}

func (s *OperationsService) probe(ctx context.Context, tenantID string, spec contracts.HealthCheckSpec) (bool, float64, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(spec.PeriodSeconds)*time.Second)
	defer cancel()
	response, err := s.d.Monitor.call(ctx, tenantID, contracts.SourceBlackbox, contracts.SourceRequest{
		Method: methodRead, Path: "/probe", Query: url.Values{"target": {spec.Target}, "module": {spec.Module}},
		Headers: map[string]string{headerScrapeTimeout: strconv.Itoa(spec.TimeoutSeconds)},
	})
	if err != nil {
		return false, 0, err
	}
	var text string
	if err = json.Unmarshal(response.Body, &text); err != nil {
		return false, 0, err
	}
	success, duration := false, 0.0
	for _, line := range strings.Split(text, "\n") {
		name, value, _ := strings.Cut(line, " ")
		switch name {
		case "probe_success":
			success = strings.TrimSpace(value) == "1"
		case "probe_duration_seconds":
			duration, _ = strconv.ParseFloat(strings.TrimSpace(value), 64)
		}
	}
	return success, duration, nil
}

func (s *OperationsService) runCheck(ctx context.Context, res contracts.Resource) error {
	spec, status, err := decodeCheck(res)
	if err != nil {
		return err
	}
	spec, live, err := s.currentSpec(ctx, res, spec)
	if err != nil || !live {
		return err
	}
	s.probeRegions(ctx, res.TenantID, res.ID, spec)
	success, duration, err := s.probe(ctx, res.TenantID, spec)
	if err != nil {
		status = contracts.CheckStatus{State: contracts.StateUnknown, LastCheckedAt: status.LastCheckedAt}
		return s.saveStatus(ctx, res, status, false, err)
	}
	now := time.Now().UTC()
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	result := contracts.CheckResult{ID: id.String(), CheckedAt: now, Success: success, DurationSeconds: duration}
	if err = s.d.Store.AddResult(ctx, res.TenantID, res.ID, result, now.Add(-s.d.Settings.ResultRetention)); err != nil {
		return err
	}
	status = rules.NextCheckStatus(status, spec, success)
	status.LastCheckedAt = &now
	return s.saveStatus(ctx, res, status, false, nil)
}

func (s *OperationsService) saveStatus(ctx context.Context, res contracts.Resource, status any, done bool, cause error) error {
	raw, err := json.Marshal(status)
	if err != nil {
		return err
	}
	if err = s.d.Store.SetStatus(ctx, res.TenantID, res.ID, raw, done); err != nil {
		return err
	}
	return cause
}

func decodeCheck(res contracts.Resource) (spec contracts.HealthCheckSpec, status contracts.CheckStatus, err error) {
	if err = json.Unmarshal(res.Body, &spec); err != nil {
		return
	}
	err = json.Unmarshal(res.Status, &status)
	return
}
