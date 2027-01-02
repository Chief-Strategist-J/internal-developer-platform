/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MONITORING ALERTS SERVICE (V.3 role 06, G-11)

 1. Role:
    - Alerts and silences from the tenant's Alertmanager (API v2), acknowledgements from Postgres, and the overview.
 2. Invariants:
    - A silence matches every label of the alert exactly; its creator is the verified caller.
    - An acknowledgement belongs to one firing (fingerprint and start time). Zero inline comments below this header.
*/
package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type alertmanagerAlert struct {
	Fingerprint string            `json:"fingerprint"`
	StartsAt    time.Time         `json:"startsAt"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	Status      struct {
		State string `json:"state"`
	} `json:"status"`
}

type silenceMatcher struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	IsRegex bool   `json:"isRegex"`
	IsEqual bool   `json:"isEqual"`
}

func ackKey(alertID string, startsAt time.Time) string {
	return alertID + "@" + startsAt.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)
}

func (s *MonitoringService) Alerts(ctx context.Context, tenantID string) ([]contracts.MonitoringAlert, error) {
	var raw []alertmanagerAlert
	if err := s.read(ctx, tenantID, contracts.SourceAlertmanager, contracts.SourceRequest{Path: "/api/v2/alerts"}, &raw); err != nil {
		return nil, err
	}
	acks, err := s.acks.ListAcknowledgements(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	byKey := make(map[string]*contracts.AlertAcknowledgement, len(acks))
	for i := range acks {
		acks[i].StartsAt, acks[i].AcknowledgedAt = acks[i].StartsAt.UTC(), acks[i].AcknowledgedAt.UTC()
		byKey[ackKey(acks[i].AlertID, acks[i].StartsAt)] = &acks[i]
	}
	out := make([]contracts.MonitoringAlert, 0, len(raw))
	for _, a := range raw {
		out = append(out, contracts.MonitoringAlert{
			ID: a.Fingerprint, Name: a.Labels["alertname"], Severity: a.Labels["severity"], State: a.Status.State,
			StartsAt: a.StartsAt.UTC(), Labels: a.Labels, Annotations: a.Annotations, Acknowledgement: byKey[ackKey(a.Fingerprint, a.StartsAt)],
		})
	}
	slices.SortFunc(out, func(a, b contracts.MonitoringAlert) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

func (s *MonitoringService) record(ctx context.Context, tenantID, actorID, verb, alertID string) error {
	if err := s.audit.Record(ctx, tenantID, actorID, verb, contracts.AlertAuditTarget, alertID); err != nil {
		return sharedErrors.NewDownstreamUnavailableError(contracts.MsgConnectionAudit)
	}
	return nil
}

func (s *MonitoringService) Alert(ctx context.Context, tenantID, id string) (contracts.MonitoringAlert, error) {
	alerts, err := s.Alerts(ctx, tenantID)
	if err != nil {
		return contracts.MonitoringAlert{}, err
	}
	for _, alert := range alerts {
		if alert.ID == id {
			return alert, nil
		}
	}
	return contracts.MonitoringAlert{}, sharedErrors.NewNotFoundError(contracts.MsgAlertNotFound)
}

func (s *MonitoringService) Acknowledge(ctx context.Context, tenantID, actorID, alertID string, in contracts.AcknowledgeRequest) (contracts.MonitoringAlert, error) {
	alert, err := s.Alert(ctx, tenantID, alertID)
	if err != nil || alert.Acknowledgement != nil {
		return alert, err
	}
	ack := contracts.AlertAcknowledgement{AlertID: alert.ID, StartsAt: alert.StartsAt, AcknowledgedBy: actorID, Comment: in.Comment}
	if err := s.record(ctx, tenantID, actorID, "alert.acknowledge", alert.ID); err != nil {
		return contracts.MonitoringAlert{}, err
	}
	if err := s.acks.SaveAcknowledgement(ctx, tenantID, ack); err != nil {
		return contracts.MonitoringAlert{}, err
	}
	return s.Alert(ctx, tenantID, alertID)
}

func (s *MonitoringService) Silence(ctx context.Context, tenantID, actorID, alertID string, in contracts.SilenceRequest) (contracts.SilenceResult, error) {
	now := time.Now().UTC()
	if strings.TrimSpace(in.Comment) == "" || !in.EndsAt.After(now) {
		return contracts.SilenceResult{}, sharedErrors.NewValidationError("comment is required and endsAt must be in the future").At("comment")
	}
	alert, err := s.Alert(ctx, tenantID, alertID)
	if err != nil {
		return contracts.SilenceResult{}, err
	}
	matchers := make([]silenceMatcher, 0, len(alert.Labels))
	for name, value := range alert.Labels {
		matchers = append(matchers, silenceMatcher{Name: name, Value: value, IsEqual: true})
	}
	body, err := json.Marshal(map[string]any{"matchers": matchers, "startsAt": now, "endsAt": in.EndsAt.UTC(), "createdBy": actorID, "comment": in.Comment})
	if err != nil {
		return contracts.SilenceResult{}, sharedErrors.NewInternalError("silence could not be encoded")
	}
	if err := s.record(ctx, tenantID, actorID, "alert.silence", alert.ID); err != nil {
		return contracts.SilenceResult{}, err
	}
	return s.postSilence(ctx, tenantID, body)
}

func (s *MonitoringService) postSilence(ctx context.Context, tenantID string, body []byte) (contracts.SilenceResult, error) {
	response, err := s.call(ctx, tenantID, contracts.SourceAlertmanager, contracts.SourceRequest{Method: methodWrite, Path: "/api/v2/silences", Body: body})
	if err != nil {
		return contracts.SilenceResult{}, ownRequest(err)
	}
	var out struct {
		SilenceID string `json:"silenceID"`
	}
	if err := decodeSource(response, &out); err != nil {
		return contracts.SilenceResult{}, kernel.NewPortError(kernel.PortErrorUnknown, contracts.MsgSourceUnreadable, err)
	}
	return contracts.SilenceResult{SilenceID: out.SilenceID}, nil
}

func (s *MonitoringService) Overview(ctx context.Context, tenantID string) (contracts.MonitoringOverview, error) {
	integrations, err := s.Integrations(ctx, tenantID)
	if err != nil {
		return contracts.MonitoringOverview{}, err
	}
	out := contracts.MonitoringOverview{Integrations: integrations}
	alerts, err := s.Alerts(ctx, tenantID)
	if err != nil && !notConfigured(err) {
		return contracts.MonitoringOverview{}, err
	}
	if err == nil {
		active := 0
		for _, alert := range alerts {
			if alert.State == "active" {
				active++
			}
		}
		out.ActiveAlerts = &active
	}
	return s.withTargets(ctx, tenantID, out)
}

func (s *MonitoringService) withTargets(ctx context.Context, tenantID string, out contracts.MonitoringOverview) (contracts.MonitoringOverview, error) {
	targets, err := s.Targets(ctx, tenantID)
	if notConfigured(err) {
		return out, nil
	}
	if err != nil {
		return contracts.MonitoringOverview{}, err
	}
	up := 0
	for _, t := range targets {
		if t.Health == "up" {
			up++
		}
	}
	down := len(targets) - up
	out.TargetsUp, out.TargetsDown = &up, &down
	return out, nil
}
