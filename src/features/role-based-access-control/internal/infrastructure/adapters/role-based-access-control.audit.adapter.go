/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RBAC AUDIT OUTBOX ADAPTERS

1. Architecture Role:
  - Implements ports.RBACAuditOutboxPort for durable RBAC decision audit logging.
  - PostgresRBACAuditOutboxAdapter persists PERMIT, DENY, and ELEVATED_PERMIT events into rbac_audit_outbox.
  - Enforces Tier-4 OpenTelemetry spans and zero inline comments inside function bodies.
*/
package adapters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"internal-developer-platform/src/infra/effect"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	rbacQueries "internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type PostgresRBACAuditOutboxAdapter struct {
	db *sql.DB
}

func NewPostgresRBACAuditOutboxAdapter(db *sql.DB) *PostgresRBACAuditOutboxAdapter {
	return &PostgresRBACAuditOutboxAdapter{db: db}
}

type auditInsertSpec struct {
	event      rbacContracts.RBACAuditEvent
	occurredAt time.Time
	publicID   string
}

func (a *PostgresRBACAuditOutboxAdapter) EnqueueAuditEvent(ctx context.Context, event rbacContracts.RBACAuditEvent) error {
	return instrument.ClientSpan(ctx, "postgres.rbac_audit_outbox.enqueue", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("database connection is nil for rbac audit outbox")
		}
		if event.ID == "" {
			return errors.NewValidationError("audit event id is required")
		}
		spec := buildAuditInsertSpec(event)
		if tx, ok := TxFromContext(ctx); ok {
			return execAuditInsert(ctx, tx, spec)
		}
		// The decision already happened; a caller who disconnects must not erase its audit record.
		return a.enqueueAuditInNewTx(context.WithoutCancel(ctx), spec)
	}, attribute.String("event.id", event.ID), attribute.String("decision", event.Decision), attribute.String("subject.id", event.SubjectID))
}

func buildAuditInsertSpec(event rbacContracts.RBACAuditEvent) auditInsertSpec {
	occurredAt := event.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	sum := sha256.Sum256([]byte(event.ID + ":" + event.TenantID))
	return auditInsertSpec{
		event:      event,
		occurredAt: occurredAt,
		publicID:   "raud_" + hex.EncodeToString(sum[:16]),
	}
}

func execAuditInsert(ctx context.Context, tx *sql.Tx, spec auditInsertSpec) error {
	ev := spec.event
	_, err := tx.ExecContext(
		ctx,
		rbacQueries.FlowInsertRBACAuditOutbox,
		ev.ID, ev.TenantID, ev.SubjectID, string(ev.Resource), string(ev.Action),
		ev.Decision, ev.Reason, ev.ViolationCode, spec.occurredAt, spec.publicID,
	)
	if err != nil {
		return instrument.FromExternal(fmt.Errorf("failed to enqueue rbac audit outbox event: %w", err))
	}
	return nil
}

func (a *PostgresRBACAuditOutboxAdapter) enqueueAuditInNewTx(ctx context.Context, spec auditInsertSpec) error {
	featureTx, beginErr := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{
		Schema:   "role_based_access_control",
		Role:     "svc_rbac",
		TenantID: spec.event.TenantID,
	})
	if beginErr != nil {
		return instrument.FromExternal(fmt.Errorf("failed to begin rbac audit outbox transaction: %w", beginErr))
	}
	defer featureTx.Rollback()
	if err := execAuditInsert(ctx, featureTx, spec); err != nil {
		return err
	}
	if err := effect.Commit(ctx, featureTx); err != nil {
		return instrument.FromExternal(fmt.Errorf("failed to enqueue rbac audit outbox event: %w", err))
	}
	return nil
}

func (a *PostgresRBACAuditOutboxAdapter) ListPendingAuditEvents(ctx context.Context, limit int) ([]rbacContracts.RBACAuditEvent, error) {
	return instrument.ClientSpanResult(ctx, "postgres.rbac_audit_outbox.list_pending", func(ctx context.Context) ([]rbacContracts.RBACAuditEvent, error) {
		if a.db == nil {
			return nil, errors.NewInternalError("database connection is nil for rbac audit outbox")
		}
		if limit <= 0 {
			limit = 50
		}
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: "role_based_access_control", Role: rbacDBRole, Platform: true})
		if err != nil {
			return nil, instrument.FromExternal(fmt.Errorf("failed to begin rbac audit outbox tx: %w", err))
		}
		defer func() { _ = tx.Rollback() }()
		rows, err := tx.QueryContext(ctx, rbacQueries.FLOW_LIST_PENDING_RBAC_AUDIT_OUTBOX, limit)
		if err != nil {
			return nil, instrument.FromExternal(fmt.Errorf("failed to list pending rbac audit outbox events: %w", err))
		}
		defer rows.Close()
		events, scanErr := scanRBACPendingAuditEvents(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		return events, instrument.FromExternal(effect.Commit(ctx, tx))
	})
}

func scanRBACPendingAuditEvents(rows *sql.Rows) ([]rbacContracts.RBACAuditEvent, error) {
	var events []rbacContracts.RBACAuditEvent
	for rows.Next() {
		var ev rbacContracts.RBACAuditEvent
		var res, act string
		if err := rows.Scan(&ev.ID, &ev.TenantID, &ev.SubjectID, &res, &act, &ev.Decision, &ev.Reason, &ev.ViolationCode, &ev.OccurredAt); err != nil {
			return nil, instrument.FromExternal(fmt.Errorf("failed to scan rbac audit outbox event: %w", err))
		}
		ev.Resource, ev.Action = rbacContracts.Resource(res), rbacContracts.Action(act)
		events = append(events, ev)
	}
	return events, instrument.FromExternal(rows.Err())
}

func (a *PostgresRBACAuditOutboxAdapter) MarkAuditEventPublished(ctx context.Context, id string) error {
	return instrument.ClientSpan(ctx, "postgres.rbac_audit_outbox.mark_published", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("database connection is nil for rbac audit outbox")
		}
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: "role_based_access_control", Role: rbacDBRole, Platform: true})
		if err != nil {
			return instrument.FromExternal(fmt.Errorf("failed to begin rbac audit publish tx: %w", err))
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, rbacQueries.FLOW_MARK_RBAC_AUDIT_OUTBOX_PUBLISHED, id, time.Now().UTC()); err != nil {
			return instrument.FromExternal(fmt.Errorf("failed to mark rbac audit outbox event published: %w", err))
		}
		return instrument.FromExternal(effect.Commit(ctx, tx))
	}, attribute.String("event.id", id))
}

type HTTPBreakGlassTicketAdapter struct {
	pagerDutyEndpoint string
	pagerDutyToken    string
	jiraEndpoint      string
	jiraToken         string
	httpClient        *http.Client
}

func NewHTTPBreakGlassTicketAdapter(pdEndpoint string, pdToken string, jiraEndpoint string, jiraToken string) *HTTPBreakGlassTicketAdapter {
	return &HTTPBreakGlassTicketAdapter{
		pagerDutyEndpoint: strings.TrimRight(pdEndpoint, "/"),
		pagerDutyToken:    pdToken,
		jiraEndpoint:      strings.TrimRight(jiraEndpoint, "/"),
		jiraToken:         jiraToken,
		httpClient:        resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: 5 * time.Second, BlockRedirects: true}),
	}
}

type pagerDutyIncidentResponse struct {
	Incident struct {
		Status string `json:"status"`
	} `json:"incident"`
}

type jiraIssueResponse struct {
	Fields struct {
		Status struct {
			Name string `json:"name"`
		} `json:"status"`
	} `json:"fields"`
}

type ticketTarget struct {
	url         string
	authHeader  string
	isPagerDuty bool
}

func (a *HTTPBreakGlassTicketAdapter) VerifyTicketApproval(ctx context.Context, ticketID string) (bool, error) {
	return instrument.ClientSpanResult(ctx, "http.rbac.verify_breakglass_ticket", func(ctx context.Context) (bool, error) {
		target, err := a.resolveTicketTarget(ticketID)
		if err != nil {
			return false, err
		}
		resp, err := a.doTicketRequest(ctx, target)
		if err != nil {
			return false, err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return false, nil
		}
		return decodeTicketApproval(resp, target.isPagerDuty)
	}, attribute.String("ticket.id", ticketID))
}

func (a *HTTPBreakGlassTicketAdapter) resolveTicketTarget(ticketID string) (ticketTarget, error) {
	if ticketID == "" {
		return ticketTarget{}, errors.NewValidationError("break-glass ticketId is required").At("ticketId")
	}
	if strings.HasPrefix(strings.ToUpper(ticketID), "PD-") && a.pagerDutyEndpoint != "" && a.pagerDutyToken != "" {
		normalizedID := ticketID[3:]
		if normalizedID == "" {
			return ticketTarget{}, errors.NewValidationError("break-glass pagerduty incident id is required")
		}
		return ticketTarget{
			url:         fmt.Sprintf("%s/incidents/%s", a.pagerDutyEndpoint, url.PathEscape(normalizedID)),
			authHeader:  "Token token=" + a.pagerDutyToken,
			isPagerDuty: true,
		}, nil
	}
	if a.jiraEndpoint != "" && a.jiraToken != "" {
		return ticketTarget{
			url:        fmt.Sprintf("%s/rest/api/3/issue/%s", a.jiraEndpoint, url.PathEscape(ticketID)),
			authHeader: "Bearer " + a.jiraToken,
		}, nil
	}
	return ticketTarget{}, errors.NewDownstreamUnavailableError("break-glass ticket verification provider is not configured")
}

func (a *HTTPBreakGlassTicketAdapter) doTicketRequest(ctx context.Context, target ticketTarget) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.url, nil)
	if err != nil {
		return nil, instrument.FromExternal(fmt.Errorf("failed to build ticket verification request: %w", err))
	}
	req.Header.Set("Authorization", target.authHeader)
	instrument.InjectHTTPHeaders(ctx, req.Header)
	req.Header.Set("Accept", "application/json")
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, instrument.FromExternal(fmt.Errorf("ticket verification request failed: %w", err))
	}
	return resp, nil
}

func decodeTicketApproval(resp *http.Response, isPagerDuty bool) (bool, error) {
	if isPagerDuty {
		var pdResp pagerDutyIncidentResponse
		if err := json.NewDecoder(resp.Body).Decode(&pdResp); err != nil {
			return false, instrument.FromExternal(fmt.Errorf("failed to decode pagerduty incident response: %w", err))
		}
		status := strings.ToLower(strings.TrimSpace(pdResp.Incident.Status))
		return status == "triggered" || status == "acknowledged", nil
	}
	var jiraResp jiraIssueResponse
	if err := json.NewDecoder(resp.Body).Decode(&jiraResp); err != nil {
		return false, instrument.FromExternal(fmt.Errorf("failed to decode jira issue response: %w", err))
	}
	status := strings.ToLower(strings.TrimSpace(jiraResp.Fields.Status.Name))
	return status == "approved" || status == "in progress" || status == "active" || status == "open" || status == "escalated", nil
}

type HTTPSIEMAlertAdapter struct {
	webhookURL string
	apiToken   string
	httpClient *http.Client
}

func NewHTTPSIEMAlertAdapter(webhookURL string, apiToken string) *HTTPSIEMAlertAdapter {
	return &HTTPSIEMAlertAdapter{
		webhookURL: strings.TrimSpace(webhookURL),
		apiToken:   apiToken,
		httpClient: resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: 5 * time.Second, BlockRedirects: true}),
	}
}

func (a *HTTPSIEMAlertAdapter) EmitSecurityAlert(ctx context.Context, event rbacContracts.RBACAuditEvent) error {
	return instrument.ClientSpan(ctx, "http.rbac.emit_siem_alert", func(ctx context.Context) error {
		if a.webhookURL == "" {
			return instrument.NewError("rbac.siem_unconfigured", "siem webhook URL is not configured")
		}
		payload, err := json.Marshal(event)
		if err != nil {
			return instrument.FromExternal(fmt.Errorf("failed to marshal siem alert event: %w", err))
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.webhookURL, bytes.NewReader(payload))
		if err != nil {
			return instrument.FromExternal(fmt.Errorf("failed to build siem alert request: %w", err))
		}
		req.Header.Set("Content-Type", "application/json")
		instrument.InjectHTTPHeaders(ctx, req.Header)
		if a.apiToken != "" {
			req.Header.Set("Authorization", "Bearer "+a.apiToken)
		}
		resp, err := a.httpClient.Do(req)
		if err != nil {
			return instrument.FromExternal(fmt.Errorf("siem alert dispatch failed: %w", err))
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return instrument.NewError("rbac.siem_status", fmt.Sprintf("siem webhook returned status %d", resp.StatusCode))
		}
		return nil
	}, attribute.String("event.id", event.ID), attribute.String("decision", event.Decision))
}

type HTTPOIDCIntrospectorAdapter struct {
	endpoint     string
	clientID     string
	clientSecret string
	httpClient   *http.Client
}

func NewHTTPOIDCIntrospectorAdapter(endpoint string, clientID string, clientSecret string) *HTTPOIDCIntrospectorAdapter {
	return &HTTPOIDCIntrospectorAdapter{
		endpoint:     strings.TrimSpace(endpoint),
		clientID:     clientID,
		clientSecret: clientSecret,
		httpClient:   resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: 5 * time.Second, BlockRedirects: true}),
	}
}

func (a *HTTPOIDCIntrospectorAdapter) IntrospectToken(ctx context.Context, rawToken string) (bool, error) {
	return instrument.ClientSpanResult(ctx, "http.rbac.oidc_introspect", func(ctx context.Context) (bool, error) {
		if a.endpoint == "" {
			return false, errors.NewDownstreamUnavailableError("oidc introspection endpoint is not configured")
		}
		req, err := a.buildIntrospectRequest(ctx, rawToken)
		if err != nil {
			return false, err
		}
		resp, err := a.httpClient.Do(req)
		if err != nil {
			return false, instrument.FromExternal(fmt.Errorf("oidc introspect request failed: %w", err))
		}
		defer resp.Body.Close()
		return decodeIntrospectResponse(resp)
	})
}

func (a *HTTPOIDCIntrospectorAdapter) buildIntrospectRequest(ctx context.Context, rawToken string) (*http.Request, error) {
	form := url.Values{}
	form.Set("token", rawToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, instrument.FromExternal(fmt.Errorf("failed to build oidc introspect request: %w", err))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	instrument.InjectHTTPHeaders(ctx, req.Header)
	if a.clientID != "" {
		req.SetBasicAuth(a.clientID, a.clientSecret)
	}
	return req, nil
}

func decodeIntrospectResponse(resp *http.Response) (bool, error) {
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, instrument.NewError("rbac.oidc_status", fmt.Sprintf("oidc introspect returned status %d", resp.StatusCode))
	}
	var payload struct {
		Active bool `json:"active"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return false, instrument.FromExternal(fmt.Errorf("failed to decode oidc introspect response: %w", err))
	}
	return payload.Active, nil
}
