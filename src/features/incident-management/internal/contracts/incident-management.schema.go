/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT SCHEMA (V.3 role 03, I-42)

 1. Role:
    - Anti-corruption layer for Alertmanager webhooks and operator commands.
 2. Invariants:
    - Unknown vendor fields are ignored (I-42); bounds on alerts, labels and label length are enforced before storage.
    - Errors never echo input. Zero inline comments below this header.
*/
package contracts

import (
	"encoding/json"
	"errors"
	"strings"

	"internal-developer-platform/src/infra/observability/instrument"
)

func DecodeWebhook(body []byte, cfg Config) (Webhook, error) {
	if int64(len(body)) > cfg.MaxWebhookBytes {
		return Webhook{}, ErrPayloadTooLarge
	}
	var hook Webhook
	if err := json.Unmarshal(body, &hook); err != nil {
		return Webhook{}, instrument.Originate("validation", errors.Join(ErrInvalid, err))
	}
	if hook.Version != WebhookVersion || len(hook.Alerts) == 0 || len(hook.Alerts) > cfg.MaxAlerts {
		return Webhook{}, ErrInvalid
	}
	for _, alert := range hook.Alerts {
		if !validAlert(alert, cfg) {
			return Webhook{}, ErrInvalid
		}
	}
	return hook, nil
}

func validAlert(a Alert, cfg Config) bool {
	if a.Status != AlertFiring && a.Status != AlertResolved {
		return false
	}
	if len(a.Labels) == 0 || len(a.Labels) > cfg.MaxLabels || len(a.Fingerprint) > MaxIDLength {
		return false
	}
	for key, value := range a.Labels {
		if len(key) > cfg.MaxLabelLength || len(value) > cfg.MaxLabelLength || strings.ContainsRune(key+value, 0) {
			return false
		}
	}
	return a.Labels[LabelService] != "" || a.Labels[LabelAlertName] != ""
}

func NormalizeCommand(cmd Command) (Command, error) {
	cmd.TenantID, cmd.Actor, cmd.IncidentID = strings.TrimSpace(cmd.TenantID), strings.TrimSpace(cmd.Actor), strings.TrimSpace(cmd.IncidentID)
	if cmd.TenantID == "" || cmd.Actor == "" || cmd.IncidentID == "" || len(cmd.IncidentID) > MaxIDLength || cmd.ExpectedVersion < 1 {
		return Command{}, ErrInvalid
	}
	return cmd, nil
}

func NormalizeList(q ListQuery, cfg Config) (ListQuery, error) {
	if strings.TrimSpace(q.TenantID) == "" || len(q.AfterID) > MaxIDLength {
		return ListQuery{}, ErrInvalid
	}
	if q.Limit <= 0 || q.Limit > cfg.MaxListLimit+1 {
		q.Limit = cfg.MaxListLimit
	}
	return q, nil
}
