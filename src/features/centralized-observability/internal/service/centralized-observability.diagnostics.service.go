/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY DIAGNOSTICS SERVICE (V.3 role 06, Invariant B)

 1. Role:
    - Starts an investigation and collects its evidence for a time window.
 2. Invariants:
    - Every finding cites evidence; evidence that could not be read is recorded as unavailable. Nothing is remediated. Zero inline comments below this header.
*/
package service

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *OperationsService) Investigate(ctx context.Context, tenantID, actorID string, spec contracts.InvestigationSpec) (contracts.Resource, error) {
	if !rules.SafeName(spec.ServiceName) || spec.From.IsZero() || !spec.To.After(spec.From) {
		return contracts.Resource{}, sharedErrors.NewValidationError("serviceName and a window with from before to are required").At("serviceName", "from", "to")
	}
	spec.From, spec.To, spec.Feedback = spec.From.UTC(), spec.To.UTC(), nil
	now := time.Now().UTC()
	return s.create(ctx, Actor{tenantID, actorID}, contracts.KindInvestigation, document{spec, contracts.InvestigationStatus{State: contracts.InvestigationQueued}, &now})
}

func (s *OperationsService) Investigation(ctx context.Context, tenantID, id string) (contracts.InvestigationSpec, contracts.InvestigationStatus, contracts.Resource, error) {
	var spec contracts.InvestigationSpec
	var status contracts.InvestigationStatus
	res, err := s.d.Store.Get(ctx, tenantID, contracts.KindInvestigation, id)
	if err != nil {
		return spec, status, res, err
	}
	if err = json.Unmarshal(res.Body, &spec); err == nil {
		err = json.Unmarshal(res.Status, &status)
	}
	return spec, status, res, err
}

func (s *OperationsService) Feedback(ctx context.Context, tenantID, actorID, id string, in contracts.FeedbackRequest) (contracts.Resource, error) {
	spec, _, res, err := s.Investigation(ctx, tenantID, id)
	if err != nil {
		return res, err
	}
	spec.Feedback = append(spec.Feedback, contracts.Feedback{Helpful: in.Helpful, Comment: in.Comment, ActorID: actorID, CreatedAt: time.Now().UTC()})
	return s.replace(ctx, actorID, res, spec, res.Version)
}

func (s *OperationsService) Recheck(ctx context.Context, tenantID, actorID, id string) (contracts.Resource, error) {
	spec, _, _, err := s.Investigation(ctx, tenantID, id)
	if err != nil {
		return contracts.Resource{}, err
	}
	window := spec.To.Sub(spec.From)
	spec.To = time.Now().UTC()
	spec.From = spec.To.Add(-window)
	return s.Investigate(ctx, tenantID, actorID, spec)
}

func (s *OperationsService) RootCauses(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.RootCause, error) {
	found, err := s.d.Store.List(ctx, tenantID, contracts.ResourceQuery{Kind: contracts.KindInvestigation, AfterID: afterID, Limit: limit, WithFindings: true})
	if err != nil {
		return nil, err
	}
	out := []contracts.RootCause{}
	for _, res := range found {
		var spec contracts.InvestigationSpec
		var status contracts.InvestigationStatus
		if json.Unmarshal(res.Body, &spec) == nil && json.Unmarshal(res.Status, &status) == nil {
			out = append(out, contracts.RootCause{InvestigationID: res.ID, ServiceName: spec.ServiceName, Findings: status.Findings})
		}
	}
	return out, nil
}

type collector struct{ evidence []contracts.Evidence }

func (c *collector) add(e contracts.Evidence) {
	e.ID = "ev" + strconv.Itoa(len(c.evidence)+1)
	c.evidence = append(c.evidence, e)
}

func total(samples []sample) float64 {
	sum := 0.0
	for _, s := range samples {
		sum += s.Value
	}
	return sum
}

func (s *OperationsService) errorLines(ctx context.Context, tenantID, service, window string, at time.Time) ([]sample, error) {
	query := `sum(count_over_time({service_name="` + service + `"} |~ "(?i)error" [` + window + `]))`
	return s.vector(ctx, tenantID, contracts.SourceLoki, "/loki/api/v1/query", map[string][]string{"query": {query}, "time": {strconv.FormatInt(at.UnixNano(), 10)}})
}

func (s *OperationsService) collectSources(ctx context.Context, tenantID string, spec contracts.InvestigationSpec, c *collector) {
	window := strconv.Itoa(int(spec.To.Sub(spec.From).Seconds())) + "s"
	at := strconv.FormatInt(spec.To.Unix(), 10)
	restarts, err := s.promQuery(ctx, tenantID, `changes(process_start_time_seconds{job="`+spec.ServiceName+`"}[`+window+`])`, at)
	c.add(contracts.Evidence{Kind: contracts.FindingRestarts, Available: err == nil && len(restarts) > 0, Detail: "process restarts", Value: total(restarts), OccurredAt: spec.To})
	current, err := s.errorLines(ctx, tenantID, spec.ServiceName, window, spec.To)
	before, baseErr := s.errorLines(ctx, tenantID, spec.ServiceName, window, spec.From)
	c.add(contracts.Evidence{Kind: contracts.FindingErrorIncrease, Available: err == nil && baseErr == nil, Detail: "error log lines against the previous window", Value: total(current), Baseline: total(before), OccurredAt: spec.To})
}

func (s *OperationsService) collectSaturation(ctx context.Context, tenantID string, spec contracts.InvestigationSpec, c *collector) {
	if spec.ServerID == "" {
		return
	}
	info, err := s.server(ctx, tenantID, spec.ServerID)
	if err != nil || !rules.SafeName(info.Host) {
		c.add(contracts.Evidence{Kind: contracts.FindingCPU, Detail: contracts.MsgServerData, OccurredAt: spec.To})
		return
	}
	on, window := instanceMatcher(info.Host), strconv.Itoa(int(spec.To.Sub(spec.From).Seconds()))+"s"
	at := strconv.FormatInt(spec.To.Unix(), 10)
	queries := [][3]string{
		{contracts.FindingCPU, "CPU used percent", `100 * (1 - avg(rate(node_cpu_seconds_total{mode="idle",` + on + `}[` + window + `])))`},
		{contracts.FindingMemory, "memory used percent", `100 * (1 - node_memory_MemAvailable_bytes{` + on + `} / node_memory_MemTotal_bytes{` + on + `})`},
		{contracts.FindingDisk, "fullest filesystem used percent", `max(100 * (1 - node_filesystem_avail_bytes{fstype!~"tmpfs|overlay",` + on + `} / node_filesystem_size_bytes{fstype!~"tmpfs|overlay",` + on + `}))`},
	}
	for _, q := range queries {
		out, err := s.promQuery(ctx, tenantID, q[2], at)
		e := contracts.Evidence{Kind: q[0], Available: err == nil && len(out) > 0, Detail: q[1], OccurredAt: spec.To}
		if e.Available {
			e.Value = out[0].Value
		}
		c.add(e)
	}
}

func (s *OperationsService) collectChecks(ctx context.Context, tenantID string, spec contracts.InvestigationSpec, c *collector) {
	checks, err := s.all(ctx, tenantID, contracts.KindHealthCheck)
	if err != nil {
		c.add(contracts.Evidence{Kind: contracts.FindingFailedChecks, Detail: contracts.MsgOperationsStore, OccurredAt: spec.To})
		return
	}
	for _, res := range checks {
		var check contracts.HealthCheckSpec
		if json.Unmarshal(res.Body, &check) != nil || check.ServiceName != spec.ServiceName {
			continue
		}
		results, err := s.d.Store.Results(ctx, tenantID, res.ID, "", s.d.Settings.WorkerBatch)
		failed, last := 0, spec.To
		for _, r := range results {
			if !r.Success && !r.CheckedAt.Before(spec.From) && !r.CheckedAt.After(spec.To) {
				failed, last = failed+1, r.CheckedAt
			}
		}
		c.add(contracts.Evidence{Kind: contracts.FindingFailedChecks, Available: err == nil && len(results) > 0, Detail: check.Name, Value: float64(failed), OccurredAt: last})
	}
}

func (s *OperationsService) collectContext(ctx context.Context, tenantID string, spec contracts.InvestigationSpec, c *collector) {
	deps, err := s.neighbours(ctx, tenantID, spec.ServiceName, "client", "server")
	if err != nil {
		c.add(contracts.Evidence{Kind: contracts.FindingDependency, Detail: "dependencies could not be read", OccurredAt: spec.To})
	}
	for _, d := range deps {
		value := 0.0
		if d.State == contracts.StateUnhealthy {
			value = 1
		}
		c.add(contracts.Evidence{Kind: contracts.FindingDependency, Available: d.State != contracts.StateUnknown, Detail: d.ID + " is " + d.State, Value: value, OccurredAt: spec.To})
	}
	if s.d.Changes == nil {
		c.add(contracts.Evidence{Kind: contracts.FindingRecentChange, Detail: "deployment history is not available", OccurredAt: spec.To})
		return
	}
	changes, err := s.d.Changes.Changes(ctx, tenantID, spec.ServiceName, spec.From, spec.To)
	if err != nil {
		c.add(contracts.Evidence{Kind: contracts.FindingRecentChange, Detail: "deployment history could not be read", OccurredAt: spec.To})
	}
	for _, change := range changes {
		c.add(contracts.Evidence{Kind: contracts.FindingRecentChange, Available: true, Detail: change.Kind + ": " + change.Summary, Value: 1, OccurredAt: change.OccurredAt.UTC()})
	}
}

func (s *OperationsService) runInvestigation(ctx context.Context, res contracts.Resource) error {
	var spec contracts.InvestigationSpec
	if err := json.Unmarshal(res.Body, &spec); err != nil {
		return err
	}
	c := &collector{}
	s.collectSources(ctx, res.TenantID, spec, c)
	s.collectSaturation(ctx, res.TenantID, spec, c)
	s.collectChecks(ctx, res.TenantID, spec, c)
	s.collectContext(ctx, res.TenantID, spec, c)
	slices.SortStableFunc(c.evidence, func(a, b contracts.Evidence) int { return a.OccurredAt.Compare(b.OccurredAt) })
	findings, advice := rules.Findings(c.evidence, s.d.Settings.SaturationPercent, s.d.Settings.ErrorRateFactor)
	status := contracts.InvestigationStatus{State: contracts.InvestigationCompleted, Findings: findings, Evidence: c.evidence, Recommendations: advice}
	return s.saveStatus(ctx, res, status, true, nil)
}
