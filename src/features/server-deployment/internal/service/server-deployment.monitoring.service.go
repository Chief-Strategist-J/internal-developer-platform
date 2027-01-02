/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER MONITORING PLANS (V.3 role 09)

 1. Role:
    - Integrations, plans and their approved execution and rollback over SSH.
*/
package service

import (
	"bytes"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/domain/rules"
	"internal-developer-platform/src/features/server-deployment/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *Service) Integrations(ctx context.Context, tenantID, after string, limit int) ([]contracts.Integration, error) {
	return s.store.Integrations(ctx, tenantID, after, limit)
}

func (s *Service) Integration(ctx context.Context, tenantID, name string) (contracts.Integration, error) {
	return s.store.Integration(ctx, tenantID, name)
}

// SaveIntegration writes over the given version, zero meaning the integration is new.
func (s *Service) SaveIntegration(ctx context.Context, a contracts.Actor, name string, version int64, req contracts.SaveIntegrationRequest) (contracts.Integration, error) {
	if err := rules.Integration(name, req); err != nil {
		return contracts.Integration{}, err
	}
	in := contracts.Integration{Name: name, Kind: req.Kind, Monitors: req.Monitors, Spec: req.Spec, Version: version}
	if err := s.store.SaveIntegration(ctx, a.TenantID, in, event(a, contracts.EventIntegrationSaved, contracts.AggregateIntegration, name)); err != nil {
		return contracts.Integration{}, err
	}
	return s.store.Integration(ctx, a.TenantID, name)
}

func (s *Service) DeleteIntegration(ctx context.Context, a contracts.Actor, name string, version int64) error {
	return s.store.DeleteIntegration(ctx, a.TenantID, name, version, event(a, contracts.EventIntegrationDeleted, contracts.AggregateIntegration, name))
}

func (s *Service) discovered(ctx context.Context, tenantID, serverID string) (contracts.DiscoveryJob, error) {
	if _, err := s.store.Server(ctx, tenantID, serverID); err != nil {
		return contracts.DiscoveryJob{}, err
	}
	job, err := s.store.LatestDiscovery(ctx, tenantID, serverID)
	if err != nil {
		return job, sharedErrors.NewConflictError("run a discovery of this server first")
	}
	return job, nil
}

// GeneratePlan proposes a plan; dry changes nothing.
func (s *Service) GeneratePlan(ctx context.Context, a contracts.Actor, req contracts.GeneratePlanRequest, dry bool) (contracts.Plan, error) {
	job, err := s.discovered(ctx, a.TenantID, req.ServerID)
	if err != nil {
		return contracts.Plan{}, err
	}
	integrations, err := s.store.Integrations(ctx, a.TenantID, "", s.cfg.MaxListLimit)
	if err != nil {
		return contracts.Plan{}, err
	}
	installed, err := s.store.ServerComponents(ctx, a.TenantID, req.ServerID)
	if err != nil {
		return contracts.Plan{}, err
	}
	items, warnings := rules.PlanItems(rules.Applications(job.Sections), integrations, installed)
	return s.newPlan(ctx, a, req.ServerID, job.ID, items, warnings, dry)
}

func (s *Service) newPlan(ctx context.Context, a contracts.Actor, serverID, discoveryID string, items []contracts.PlanItem, warnings []string, dry bool) (contracts.Plan, error) {
	id, err := contracts.NewID(contracts.PlanIDPrefix)
	if err != nil {
		return contracts.Plan{}, err
	}
	plan := contracts.Plan{ID: id, ServerID: serverID, DiscoveryID: discoveryID, Status: contracts.PlanDraft, Items: items, Warnings: warnings, Version: 1, CreatedAt: time.Now().UTC()}
	if dry {
		return plan, nil
	}
	err = s.store.InsertPlan(ctx, a.TenantID, plan, event(a, contracts.EventPlanCreated, contracts.AggregatePlan, id).About(id))
	return plan, err
}

func (s *Service) Plans(ctx context.Context, tenantID, after string, limit int) ([]contracts.Plan, error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return nil, err
	}
	return s.store.Plans(ctx, tenantID, after, limit)
}

func (s *Service) Plan(ctx context.Context, tenantID, id string) (contracts.Plan, error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return contracts.Plan{}, err
	}
	return s.store.Plan(ctx, tenantID, id)
}

func allowed(plan contracts.Plan, states ...string) error {
	if !slices.Contains(states, plan.Status) {
		return sharedErrors.NewConflictError("the plan is " + plan.Status)
	}
	return nil
}

func (s *Service) move(ctx context.Context, a contracts.Actor, plan contracts.Plan, eventType string) (contracts.Plan, error) {
	if err := s.store.UpdatePlan(ctx, a.TenantID, plan, event(a, eventType, contracts.AggregatePlan, plan.ID).About(plan.ID)); err != nil {
		return contracts.Plan{}, err
	}
	return s.store.Plan(ctx, a.TenantID, plan.ID)
}

// ModifyPlan keeps the named items; the plan was read at the version the caller matched.
func (s *Service) ModifyPlan(ctx context.Context, a contracts.Actor, plan contracts.Plan, req contracts.ModifyPlanRequest) (contracts.Plan, error) {
	if err := allowed(plan, contracts.PlanDraft, contracts.PlanApproved); err != nil {
		return contracts.Plan{}, err
	}
	kept := []contracts.PlanItem{}
	for _, name := range req.Items {
		i := slices.IndexFunc(plan.Items, func(item contracts.PlanItem) bool { return item.Name == name })
		if i < 0 {
			return contracts.Plan{}, sharedErrors.NewValidationError("items names something that is not in the plan").At("items")
		}
		kept = append(kept, plan.Items[i])
	}
	plan.Items, plan.Status, plan.ApprovedBy = kept, contracts.PlanDraft, ""
	return s.move(ctx, a, plan, contracts.EventPlanModified)
}

func (s *Service) RejectPlan(ctx context.Context, a contracts.Actor, plan contracts.Plan, dry bool) (contracts.Plan, error) {
	if err := allowed(plan, contracts.PlanDraft, contracts.PlanApproved); err != nil || dry {
		return plan, err
	}
	plan.Status = contracts.PlanRejected
	return s.move(ctx, a, plan, contracts.EventPlanRejected)
}

// ValidatePlan checks a plan against the server without changing it.
func (s *Service) ValidatePlan(ctx context.Context, a contracts.Actor, plan contracts.Plan) error {
	if len(plan.Items) == 0 {
		return sharedErrors.NewRuleViolationError("PLAN_EMPTY", "the plan has nothing to do; configure an integration that matches this server")
	}
	job, err := s.discovered(ctx, a.TenantID, plan.ServerID)
	if err != nil {
		return err
	}
	if job.ID != plan.DiscoveryID {
		return sharedErrors.NewConflictError("the server was discovered again; generate a new plan")
	}
	srv, err := s.store.Server(ctx, a.TenantID, plan.ServerID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, seconds(s.cfg.CommandTimeoutSeconds))
	defer cancel()
	conn, err := s.connect(ctx, srv)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if _, err = s.remote(ctx, a, conn, srv, plan.ID, "", []string{"docker", "version", "--format", "{{.Server.Version}}"}); err != nil {
		return sharedErrors.NewRuleViolationError("DOCKER_UNAVAILABLE", "docker cannot be run on this server")
	}
	var listening bytes.Buffer
	if err = conn.Run(ctx, []string{"ss", "-H", "-tln"}, nil, &listening); err != nil {
		return sharedErrors.NewDownstreamUnavailableError("listening ports could not be read")
	}
	for _, item := range plan.Items {
		if item.Action == contracts.ActionInstall || item.Action == contracts.ActionReplace {
			if err = rules.Mounts(item.Spec.Mounts); err != nil {
				return err
			}
		}
		if rules.NeedsFreePort(item) && strings.Contains(listening.String(), ":"+strconv.Itoa(item.Spec.HostPort)+" ") {
			return sharedErrors.NewRuleViolationError("PORT_IN_USE", "port "+strconv.Itoa(item.Spec.HostPort)+" of "+item.Name+" is already in use")
		}
	}
	return nil
}

// remote runs one docker command with the privileges it needs and records it.
func (s *Service) remote(ctx context.Context, a contracts.Actor, conn ports.Remote, srv contracts.Server, planID, target string, argv []string) (string, error) {
	id, err := contracts.NewID(contracts.CommandIDPrefix)
	if err != nil {
		return "", err
	}
	out := &capped{max: s.cfg.MaxLogBytes}
	runCtx, cancel := context.WithTimeout(ctx, seconds(s.cfg.CommandTimeoutSeconds))
	defer cancel()
	runErr := conn.Run(runCtx, rules.Privileged(srv.User, argv...), nil, out)
	record := contracts.RemoteCommand{ID: id, ServerID: srv.ID, PlanID: planID, Target: target, ActorID: a.ID, Command: rules.Quote(argv), Succeeded: runErr == nil, CreatedAt: time.Now().UTC()}
	if err = s.store.InsertCommand(context.WithoutCancel(ctx), a.TenantID, record); err != nil {
		return "", err
	}
	return out.buf.String(), runErr
}

func (s *Service) ApprovePlan(ctx context.Context, a contracts.Actor, plan contracts.Plan, dry bool) (contracts.Plan, error) {
	if err := allowed(plan, contracts.PlanDraft); err != nil {
		return contracts.Plan{}, err
	}
	if err := s.ValidatePlan(ctx, a, plan); err != nil || dry {
		return plan, err
	}
	plan.Status, plan.ApprovedBy = contracts.PlanApproved, a.ID
	return s.move(ctx, a, plan, contracts.EventPlanApproved)
}

// ExecutePlan runs an approved plan in the background after validating it again.
func (s *Service) ExecutePlan(ctx context.Context, a contracts.Actor, plan contracts.Plan, dry bool) (contracts.Plan, error) {
	if err := allowed(plan, contracts.PlanApproved); err != nil {
		return contracts.Plan{}, err
	}
	if err := s.ValidatePlan(ctx, a, plan); err != nil || dry {
		return plan, err
	}
	plan.Status, plan.Failure = contracts.PlanExecuting, ""
	plan, err := s.move(ctx, a, plan, contracts.EventPlanExecuting)
	if err != nil {
		return contracts.Plan{}, err
	}
	s.runPlan(ctx, a, plan, false)
	return plan, nil
}

func (s *Service) RollbackPlan(ctx context.Context, a contracts.Actor, plan contracts.Plan, dry bool) (contracts.Plan, error) {
	if err := allowed(plan, contracts.PlanExecuted, contracts.PlanFailed); err != nil {
		return contracts.Plan{}, err
	}
	if len(rules.Inverse(plan.Items)) == 0 {
		return contracts.Plan{}, sharedErrors.NewRuleViolationError("NOTHING_TO_ROLL_BACK", "the plan changed nothing that can be reverted")
	}
	if dry {
		return plan, nil
	}
	plan.Status, plan.Failure = contracts.PlanRollingBack, ""
	plan, err := s.move(ctx, a, plan, contracts.EventPlanRollingBack)
	if err != nil {
		return contracts.Plan{}, err
	}
	s.runPlan(ctx, a, plan, true)
	return plan, nil
}

func (s *Service) runPlan(ctx context.Context, a contracts.Actor, plan contracts.Plan, rollback bool) {
	base := context.WithoutCancel(ctx)
	plan.Items = slices.Clone(plan.Items)
	s.wg.Add(1)
	instrument.Launch(base, func(base context.Context) {
		defer s.wg.Done()
		ctx, cancel := context.WithTimeout(base, seconds(s.cfg.DeployTimeoutSeconds))
		defer cancel()
		defer context.AfterFunc(s.stop, cancel)()
		done, eventType := contracts.PlanExecuted, contracts.EventPlanExecuted
		items := plan.Items
		if rollback {
			done, eventType, items = contracts.PlanRolledBack, contracts.EventPlanRolledBack, rules.Inverse(plan.Items)
		}
		plan.Status = done
		failure, err := s.applyPlan(ctx, a, plan, items)
		if err != nil {
			instrument.Log(base, observability.LogLevelWarn, "monitoring plan failed", observability.String("error", err.Error()))
			failure = "a step failed; see the remote command history of this server"
		}
		if failure != "" {
			plan.Status, eventType, plan.Failure = contracts.PlanFailed, contracts.EventPlanFailed, failure
		}
		if _, err := s.move(base, a, plan, eventType); err != nil {
			instrument.Log(base, observability.LogLevelError, "plan outcome could not be recorded", observability.String("error", err.Error()))
		}
	})
}

// applyPlan stops at the first item that did not finish and says why; finished items are marked.
func (s *Service) applyPlan(ctx context.Context, a contracts.Actor, plan contracts.Plan, items []contracts.PlanItem) (string, error) {
	srv, err := s.store.Server(ctx, a.TenantID, plan.ServerID)
	if err != nil {
		return "", err
	}
	conn, err := s.connect(ctx, srv)
	if err != nil {
		return "", err
	}
	defer func() { _ = conn.Close() }()
	// The outcome is read and recorded even after the run's own deadline.
	after := context.WithoutCancel(ctx)
	run := func(ctx context.Context, label string, item contracts.PlanItem) error {
		for _, argv := range rules.PlanCommands(label, item) {
			if _, err := s.remote(ctx, a, conn, srv, plan.ID, item.Name, argv); err != nil {
				return err
			}
		}
		return nil
	}
	reconnect := func() {
		dial, cancel := context.WithTimeout(after, seconds(s.cfg.CommandTimeoutSeconds))
		defer cancel()
		if fresh, err := s.connect(dial, srv); err == nil {
			_ = conn.Close()
			conn = fresh
		}
	}
	// A failed or timed out command may have lost the connection and has an unknown outcome, so reconnect and ask (I-43).
	look := func(label string, item contracts.PlanItem, runErr error) rules.Outcome {
		if runErr != nil {
			reconnect()
		}
		ask := func() (rules.Observed, string) {
			out, lookErr := s.remote(after, a, conn, srv, plan.ID, item.Name, rules.InspectCommand(rules.ComponentContainer(item.Name, item.Spec)))
			return rules.Observe(out, lookErr != nil)
		}
		seen, seenLabel := ask()
		if seen == rules.ObservedUnknown {
			reconnect()
			seen, seenLabel = ask()
		}
		return rules.Judge(item, label, seen, seenLabel, runErr != nil)
	}
	record := func(item contracts.PlanItem, removed bool) error {
		id, err := contracts.NewID(contracts.ComponentIDPrefix)
		if err != nil {
			return err
		}
		component := contracts.Component{ID: id, ServerID: srv.ID, PlanID: plan.ID, Name: item.Name, Kind: item.Kind, Spec: item.Spec}
		return s.store.SaveComponent(after, a.TenantID, component, removed)
	}
	label := plan.ID + "." + strconv.FormatInt(plan.Version, 10)
	for i, item := range items {
		items[i].State = contracts.ItemFailed
		outcome := rules.Outcome{Done: true, Forget: true}
		if !rules.ForgetOnly(item) {
			outcome = look(label, item, run(ctx, label, item))
		}
		if outcome.Save || outcome.Forget {
			if err = record(item, outcome.Forget); err != nil {
				return "", err
			}
		}
		if outcome.Done {
			items[i].State = contracts.ItemDone
			continue
		}
		failure := item.Name + " is not in the planned state; see the remote command history of this server"
		if outcome.Restore && item.Previous != nil {
			previous := item
			previous.Spec = *item.Previous
			if outcome.Absent {
				// Removing a container that is gone fails on some docker versions and would block the restart.
				previous.Action = contracts.ActionInstall
			}
			restoreLabel := label + ".restore"
			if look(restoreLabel, previous, run(after, restoreLabel, previous)).Done {
				failure = item.Name + " did not start; the previous version was started again"
			} else {
				failure = item.Name + " did not start and the previous version could not be started again"
			}
		}
		return failure, nil
	}
	return "", nil
}
