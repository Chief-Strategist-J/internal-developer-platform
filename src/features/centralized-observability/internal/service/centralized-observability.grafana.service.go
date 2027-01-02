/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY GRAFANA WRITE SERVICE (V.3 role 06, Invariant B)

 1. Role:
    - Creates, changes, copies and deletes dashboards and alert rules on the tenant's saved Grafana, and tails logs from its Loki.
 2. Invariants:
    - A change needs the version or ETag it was read with; a delete needs a plan; every write is audited first. Zero inline comments below this header.
*/
package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	methodPost          = "POST"
	methodPut           = "PUT"
	methodDelete        = "DELETE"
	pathDashboardSave   = "/api/dashboards/db"
	pathDashboardByUID  = "/api/dashboards/uid/"
	pathAlertRules      = "/api/v1/provisioning/alert-rules"
	headerNoProvenance  = "X-Disable-Provenance"
	targetDashboard     = "grafana_dashboard"
	targetAlertRule     = "grafana_alert_rule"
	verbDashboardSave   = "dashboard_save_requested"
	verbDashboardDelete = "dashboard_delete_requested"
	verbRuleSave        = "alert_rule_save_requested"
	verbRuleDelete      = "alert_rule_delete_requested"
)

var alertRuleFields = []string{"title", "ruleGroup", "folderUID", "condition", "data", "noDataState", "execErrState", "for", "orgID"}

type dashboardDocument struct {
	Dashboard map[string]any `json:"dashboard"`
	Meta      struct {
		Version   int64  `json:"version"`
		FolderUID string `json:"folderUid"`
	} `json:"meta"`
}

func (s *OperationsService) grafana(ctx context.Context, tenantID, method, path string, body any) (json.RawMessage, error) {
	request := contracts.SourceRequest{Method: method, Path: path, Headers: map[string]string{headerNoProvenance: "true"}}
	if body != nil {
		var err error
		if request.Body, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	response, err := s.d.Monitor.call(ctx, tenantID, contracts.SourceGrafana, request)
	return response.Body, err
}

func (s *OperationsService) Dashboard(ctx context.Context, tenantID, uid string) (dashboardDocument, error) {
	var doc dashboardDocument
	raw, err := s.grafana(ctx, tenantID, methodRead, pathDashboardByUID+url.PathEscape(uid), nil)
	if err == nil && json.Unmarshal(raw, &doc) != nil {
		err = sharedErrors.NewDownstreamUnavailableError(contracts.MsgSourceUnreadable)
	}
	return doc, err
}

func CheckDashboard(in contracts.GrafanaDashboardRequest) error {
	title, _ := in.Dashboard["title"].(string)
	if strings.TrimSpace(title) == "" {
		return sharedErrors.NewValidationError("dashboard.title is required").At("dashboard/title")
	}
	return nil
}

func (s *OperationsService) saveDashboard(ctx context.Context, tenantID, actorID, target string, in contracts.GrafanaDashboardRequest) (json.RawMessage, error) {
	if err := s.audit(ctx, Actor{tenantID, actorID}, verbDashboardSave, targetDashboard, target); err != nil {
		return nil, err
	}
	return s.grafana(ctx, tenantID, methodPost, pathDashboardSave, map[string]any{
		"dashboard": in.Dashboard, "folderUid": in.FolderUID, "message": in.Message, "overwrite": false,
	})
}

func (s *OperationsService) CreateDashboard(ctx context.Context, tenantID, actorID string, in contracts.GrafanaDashboardRequest) (json.RawMessage, error) {
	if err := CheckDashboard(in); err != nil {
		return nil, err
	}
	title, _ := in.Dashboard["title"].(string)
	delete(in.Dashboard, "uid")
	in.Dashboard["id"] = nil
	return s.saveDashboard(ctx, tenantID, actorID, title, in)
}

func (s *OperationsService) PatchDashboard(ctx context.Context, who Actor, uid, ifMatch string, in contracts.GrafanaDashboardRequest) (json.RawMessage, error) {
	doc, err := s.Dashboard(ctx, who.TenantID, uid)
	if err != nil {
		return nil, err
	}
	if ifMatch != strconv.Quote(strconv.FormatInt(doc.Meta.Version, 10)) {
		return nil, sharedErrors.NewPreconditionFailedError(contracts.MsgResourceStale)
	}
	merged := maps.Clone(doc.Dashboard)
	maps.Copy(merged, in.Dashboard)
	merged["uid"], merged["id"], merged["version"] = uid, doc.Dashboard["id"], doc.Meta.Version
	if in.FolderUID == "" {
		in.FolderUID = doc.Meta.FolderUID
	}
	in.Dashboard = merged
	return s.saveDashboard(ctx, who.TenantID, who.ActorID, uid, in)
}

func (s *OperationsService) DuplicateDashboard(ctx context.Context, tenantID, actorID, uid, title string) (json.RawMessage, error) {
	doc, err := s.Dashboard(ctx, tenantID, uid)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(title) == "" {
		return nil, sharedErrors.NewValidationError("title is required").At("title")
	}
	doc.Dashboard["title"] = title
	return s.CreateDashboard(ctx, tenantID, actorID, contracts.GrafanaDashboardRequest{Dashboard: doc.Dashboard, FolderUID: doc.Meta.FolderUID})
}

func (s *OperationsService) AlertRule(ctx context.Context, tenantID, uid string) (map[string]any, string, error) {
	raw, err := s.grafana(ctx, tenantID, methodRead, pathAlertRules+"/"+url.PathEscape(uid), nil)
	if err != nil {
		return nil, "", err
	}
	rule := map[string]any{}
	if json.Unmarshal(raw, &rule) != nil {
		return nil, "", sharedErrors.NewDownstreamUnavailableError(contracts.MsgSourceUnreadable)
	}
	canonical, err := json.Marshal(rule)
	sum := sha256.Sum256(canonical)
	return rule, strconv.Quote(hex.EncodeToString(sum[:])), err
}

func CheckAlertRule(in contracts.AlertRuleRequest) error {
	missing := slices.DeleteFunc(slices.Clone(alertRuleFields), func(name string) bool { _, ok := in.Rule[name]; return ok })
	if len(missing) > 0 {
		return sharedErrors.NewValidationError("rule is missing " + strings.Join(missing, ", "))
	}
	return nil
}

func (s *OperationsService) CreateAlertRule(ctx context.Context, tenantID, actorID string, in contracts.AlertRuleRequest) (json.RawMessage, error) {
	if err := CheckAlertRule(in); err != nil {
		return nil, err
	}
	title, _ := in.Rule["title"].(string)
	if err := s.audit(ctx, Actor{tenantID, actorID}, verbRuleSave, targetAlertRule, title); err != nil {
		return nil, err
	}
	return s.grafana(ctx, tenantID, methodPost, pathAlertRules, in.Rule)
}

func (s *OperationsService) PatchAlertRule(ctx context.Context, who Actor, uid, ifMatch string, in contracts.AlertRuleRequest) (json.RawMessage, error) {
	rule, etag, err := s.AlertRule(ctx, who.TenantID, uid)
	if err != nil {
		return nil, err
	}
	if ifMatch != etag {
		return nil, sharedErrors.NewPreconditionFailedError(contracts.MsgResourceStale)
	}
	maps.Copy(rule, in.Rule)
	rule["uid"] = uid
	if err = s.audit(ctx, who, verbRuleSave, targetAlertRule, uid); err != nil {
		return nil, err
	}
	return s.grafana(ctx, who.TenantID, methodPut, pathAlertRules+"/"+url.PathEscape(uid), rule)
}

func (s *OperationsService) currentETag(ctx context.Context, tenantID, target, uid string) (string, error) {
	if target == targetAlertRule {
		_, etag, err := s.AlertRule(ctx, tenantID, uid)
		return etag, err
	}
	doc, err := s.Dashboard(ctx, tenantID, uid)
	return strconv.Quote(strconv.FormatInt(doc.Meta.Version, 10)), err
}

func (s *OperationsService) planDelete(ctx context.Context, tenantID, actorID, target, uid string) (contracts.Resource, error) {
	etag, err := s.currentETag(ctx, tenantID, target, uid)
	if err != nil {
		return contracts.Resource{}, err
	}
	return s.create(ctx, Actor{tenantID, actorID}, contracts.KindDeletePlan, document{contracts.DeletePlan{Target: target + "/" + uid, ETag: etag}, map[string]any{}, nil})
}

type deletion struct{ target, uid, planID, verb, path string }

func (s *OperationsService) applyDelete(ctx context.Context, who Actor, d deletion) error {
	res, err := s.d.Store.Get(ctx, who.TenantID, contracts.KindDeletePlan, d.planID)
	var plan contracts.DeletePlan
	if err != nil || json.Unmarshal(res.Body, &plan) != nil || plan.Target != d.target+"/"+d.uid {
		return sharedErrors.NewRuleViolationError(contracts.RulePlanMismatch, contracts.MsgPlanMismatch)
	}
	etag, err := s.currentETag(ctx, who.TenantID, d.target, d.uid)
	if err != nil {
		return err
	}
	if etag != plan.ETag {
		return sharedErrors.NewPreconditionFailedError(contracts.MsgResourceStale)
	}
	if err = s.audit(ctx, who, d.verb, d.target, d.uid); err != nil {
		return err
	}
	if _, err = s.grafana(ctx, who.TenantID, methodDelete, d.path, nil); err != nil {
		return err
	}
	return s.d.Store.Delete(ctx, who.TenantID, contracts.KindDeletePlan, d.planID, res.Version)
}

func (s *OperationsService) PlanDashboardDelete(ctx context.Context, tenantID, actorID, uid string) (contracts.Resource, error) {
	return s.planDelete(ctx, tenantID, actorID, targetDashboard, uid)
}

func (s *OperationsService) DeleteDashboard(ctx context.Context, tenantID, actorID, uid, planID string) error {
	return s.applyDelete(ctx, Actor{tenantID, actorID}, deletion{targetDashboard, uid, planID, verbDashboardDelete, pathDashboardByUID + url.PathEscape(uid)})
}

func (s *OperationsService) PlanRuleDelete(ctx context.Context, tenantID, actorID, uid string) (contracts.Resource, error) {
	return s.planDelete(ctx, tenantID, actorID, targetAlertRule, uid)
}

func (s *OperationsService) DeleteAlertRule(ctx context.Context, tenantID, actorID, uid, planID string) error {
	return s.applyDelete(ctx, Actor{tenantID, actorID}, deletion{targetAlertRule, uid, planID, verbRuleDelete, pathAlertRules + "/" + url.PathEscape(uid)})
}

func (s *OperationsService) PlanRetention(ctx context.Context, tenantID, actorID string, in contracts.RetentionRequest) (contracts.Resource, error) {
	if s.d.Planner == nil {
		return contracts.Resource{}, sharedErrors.NewRuleViolationError(contracts.RuleStoreNotManaged, contracts.MsgStoreNotManaged)
	}
	if in.Store == "" || in.ComponentID == "" || in.RetentionTime == "" {
		return contracts.Resource{}, sharedErrors.NewValidationError("store, componentId and retentionTime are required").At("store", "componentId", "retentionTime")
	}
	planID, err := s.d.Planner.PlanRetention(ctx, tenantID, actorID, in.ComponentID, in.RetentionTime)
	if err != nil {
		return contracts.Resource{}, err
	}
	in.PlanID = planID
	return s.create(ctx, Actor{tenantID, actorID}, contracts.KindRetention, document{in, map[string]any{}, nil})
}

type LogLineEvent struct {
	Timestamp time.Time         `json:"timestamp"`
	Line      string            `json:"line"`
	Labels    map[string]string `json:"labels"`
}

// TailSince returns the lines at or after since, oldest first, and the next start.
func (s *OperationsService) TailSince(ctx context.Context, tenantID, query string, since time.Time, limit int) ([]LogLineEvent, time.Time, error) {
	var body struct {
		Data struct {
			Result []lokiStream `json:"result"`
		} `json:"data"`
	}
	err := s.d.Monitor.read(ctx, tenantID, contracts.SourceLoki, contracts.SourceRequest{Path: "/loki/api/v1/query_range", Query: url.Values{
		"query": {query}, "start": {strconv.FormatInt(since.UnixNano(), 10)}, "direction": {"forward"}, "limit": {strconv.Itoa(limit)},
	}}, &body)
	if err != nil {
		return nil, since, err
	}
	lines, next := logLines(body.Data.Result, since)
	return lines, next, nil
}

type lokiStream struct {
	Stream map[string]string `json:"stream"`
	Values [][]string        `json:"values"`
}

func logLines(streams []lokiStream, since time.Time) ([]LogLineEvent, time.Time) {
	out, next := []LogLineEvent{}, since
	for _, stream := range streams {
		for _, v := range stream.Values {
			if len(v) < 2 {
				continue
			}
			ns, err := strconv.ParseInt(v[0], 10, 64)
			if err != nil {
				continue
			}
			at := time.Unix(0, ns).UTC()
			out = append(out, LogLineEvent{Timestamp: at, Line: v[1], Labels: stream.Stream})
			if !at.Before(next) {
				next = at.Add(time.Nanosecond)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b LogLineEvent) int { return a.Timestamp.Compare(b.Timestamp) })
	return out, next
}
