/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER COMPONENTS AND CONNECTIONS (V.3 role 09)

 1. Role:
    - Installed agents and collectors, adoption and enrollment, connections, applications, health checks, audit and job control.
*/
package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *Service) Components(ctx context.Context, tenantID, kind, after string, limit int) ([]contracts.Component, error) {
	return s.store.Components(ctx, tenantID, kind, after, limit)
}

func (s *Service) Component(ctx context.Context, tenantID, kind, id string) (contracts.Component, error) {
	return s.store.Component(ctx, tenantID, kind, id)
}

func (s *Service) RegisterComponent(ctx context.Context, a contracts.Actor, kind string, req contracts.RegisterComponentRequest, dry bool) (contracts.Plan, error) {
	in, err := s.store.Integration(ctx, a.TenantID, req.Integration)
	if err != nil {
		return contracts.Plan{}, err
	}
	if in.Kind != kind {
		return contracts.Plan{}, sharedErrors.NewRuleViolationError("INTEGRATION_KIND", "the integration is not a "+kind)
	}
	job, err := s.discovered(ctx, a.TenantID, req.ServerID)
	if err != nil {
		return contracts.Plan{}, err
	}
	installed, err := s.store.ServerComponents(ctx, a.TenantID, req.ServerID)
	if err != nil {
		return contracts.Plan{}, err
	}
	if slices.ContainsFunc(installed, func(c contracts.Component) bool { return c.Name == in.Name }) {
		return contracts.Plan{}, sharedErrors.NewConflictError("it is already installed on this server")
	}
	item := contracts.PlanItem{Action: contracts.ActionInstall, Name: in.Name, Kind: in.Kind, Monitors: in.Monitors, Spec: in.Spec, State: contracts.ItemPending}
	return s.newPlan(ctx, a, req.ServerID, job.ID, []contracts.PlanItem{item}, []string{}, dry)
}

// ChangeComponent drafts the plan of a restart, removal or replacement; it runs only once approved.
func (s *Service) ChangeComponent(ctx context.Context, a contracts.Actor, kind, id, action string, req contracts.ChangeComponentRequest, dry bool) (contracts.Plan, error) {
	c, err := s.store.Component(ctx, a.TenantID, kind, id)
	if err != nil {
		return contracts.Plan{}, err
	}
	previous, spec := c.Spec, c.Spec
	if action == contracts.ActionReplace {
		if c.Spec.Container != "" {
			return contracts.Plan{}, sharedErrors.NewRuleViolationError("ADOPTED_COMPONENT", "the platform did not start this container and cannot recreate it")
		}
		if req.Image != "" {
			spec.Image = req.Image
		}
		if req.ContainerPort != nil {
			spec.ContainerPort = *req.ContainerPort
		}
		if req.HostPort != nil {
			spec.HostPort = *req.HostPort
		}
		if req.Arguments != nil {
			spec.Arguments = *req.Arguments
		}
		if req.Mounts != nil {
			spec.Mounts = *req.Mounts
		}
		if err = rules.Spec(spec); err != nil {
			return contracts.Plan{}, err
		}
	}
	job, err := s.discovered(ctx, a.TenantID, c.ServerID)
	if err != nil {
		return contracts.Plan{}, err
	}
	item := contracts.PlanItem{Action: action, Name: c.Name, Kind: c.Kind, Spec: spec, Previous: &previous, State: contracts.ItemPending}
	return s.newPlan(ctx, a, c.ServerID, job.ID, []contracts.PlanItem{item}, []string{}, dry)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Service) IssueEnrollment(ctx context.Context, a contracts.Actor, req contracts.EnrollmentRequest, dry bool) (contracts.Enrollment, error) {
	if req.TTLSeconds <= 0 {
		return contracts.Enrollment{}, sharedErrors.NewValidationError("ttlSeconds must be positive").At("ttlSeconds")
	}
	if _, err := s.store.Server(ctx, a.TenantID, req.ServerID); err != nil || dry {
		return contracts.Enrollment{}, err
	}
	token, err := contracts.NewID(contracts.EnrollmentIDPrefix)
	if err != nil {
		return contracts.Enrollment{}, err
	}
	id, err := contracts.NewID(contracts.EnrollmentIDPrefix)
	if err != nil {
		return contracts.Enrollment{}, err
	}
	out := contracts.Enrollment{Token: token, ServerID: req.ServerID, ExpiresAt: time.Now().UTC().Add(seconds(req.TTLSeconds))}
	err = s.store.InsertToken(ctx, a.TenantID, id, req.ServerID, hashToken(token), out.ExpiresAt, event(a, contracts.EventTokenIssued, contracts.AggregateServer, req.ServerID))
	return out, err
}

// Enroll registers an agent against the server its single use token names.
func (s *Service) Enroll(ctx context.Context, a contracts.Actor, req contracts.EnrollRequest, dry bool) (contracts.Component, error) {
	hash := hashToken(req.Token)
	serverID, err := s.store.TokenServer(ctx, a.TenantID, hash)
	if err != nil {
		return contracts.Component{}, err
	}
	return s.adopt(ctx, a, contracts.AdoptRequest{ServerID: serverID, Name: req.Name, Container: req.Container}, hash, dry)
}

// Adopt records a container the user already runs, after reading it on the server.
func (s *Service) Adopt(ctx context.Context, a contracts.Actor, req contracts.AdoptRequest, dry bool) (contracts.Component, error) {
	return s.adopt(ctx, a, req, "", dry)
}

func (s *Service) adopt(ctx context.Context, a contracts.Actor, req contracts.AdoptRequest, tokenHash string, dry bool) (contracts.Component, error) {
	if err := rules.Adoption(req.Name, req.Container); err != nil {
		return contracts.Component{}, err
	}
	c := contracts.Component{ServerID: req.ServerID, Name: req.Name, Kind: contracts.KindAgent, Spec: contracts.Spec{Container: req.Container}, CreatedAt: time.Now().UTC()}
	image, err := s.inspect(ctx, a, c, "docker", "inspect", "-f", "{{.Config.Image}}", req.Container)
	if err != nil {
		return contracts.Component{}, err
	}
	c.Spec.Image = strings.TrimSpace(image)
	if dry {
		return c, nil
	}
	if c.ID, err = contracts.NewID(contracts.ComponentIDPrefix); err != nil {
		return contracts.Component{}, err
	}
	return c, s.store.AdoptComponent(ctx, a.TenantID, c, tokenHash, event(a, contracts.EventComponentAdopted, contracts.AggregateComponent, c.ID))
}

// RevokeAgent forgets the identity; nothing on the server changes.
func (s *Service) RevokeAgent(ctx context.Context, a contracts.Actor, id string, dry bool) (contracts.Component, error) {
	c, err := s.store.Component(ctx, a.TenantID, contracts.KindAgent, id)
	if err != nil || dry {
		return c, err
	}
	return c, s.store.RevokeComponent(ctx, a.TenantID, c, event(a, contracts.EventComponentRevoked, contracts.AggregateComponent, id))
}

// inspect runs one read of a component on its server.
func (s *Service) inspect(ctx context.Context, a contracts.Actor, c contracts.Component, argv ...string) (string, error) {
	srv, err := s.store.Server(ctx, a.TenantID, c.ServerID)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, seconds(s.cfg.CommandTimeoutSeconds))
	defer cancel()
	conn, err := s.connect(ctx, srv)
	if err != nil {
		return "", err
	}
	defer func() { _ = conn.Close() }()
	out, err := s.remote(ctx, a, conn, srv, c.PlanID, c.Name, argv)
	if err != nil {
		return "", sharedErrors.NewDownstreamUnavailableError("the component could not be read on the server")
	}
	return out, nil
}

func (s *Service) ComponentState(ctx context.Context, a contracts.Actor, kind, id string) (contracts.ComponentState, error) {
	c, err := s.store.Component(ctx, a.TenantID, kind, id)
	if err != nil {
		return contracts.ComponentState{}, err
	}
	out, err := s.inspect(ctx, a, c, "docker", "inspect", "-f", "{{.State.Status}} {{.RestartCount}} {{.Image}}", rules.ComponentContainer(c.Name, c.Spec))
	if err != nil {
		return contracts.ComponentState{}, err
	}
	f := strings.Fields(out)
	if len(f) != 3 {
		return contracts.ComponentState{}, sharedErrors.NewDownstreamUnavailableError("the component state could not be read")
	}
	restarts, err := strconv.Atoi(f[1])
	return contracts.ComponentState{State: f[0], Running: f[0] == "running", Restarts: restarts, ImageID: f[2]}, err
}

func (s *Service) ComponentErrors(ctx context.Context, a contracts.Actor, kind, id string) (contracts.RuntimeLog, error) {
	c, err := s.store.Component(ctx, a.TenantID, kind, id)
	if err != nil {
		return contracts.RuntimeLog{}, err
	}
	out, err := s.inspect(ctx, a, c, "docker", "logs", "--tail", strconv.Itoa(s.cfg.MaxListLimit), rules.ComponentContainer(c.Name, c.Spec))
	return contracts.RuntimeLog{Log: rules.Redact(out)}, err
}

func (s *Service) Connection(ctx context.Context, tenantID, id string) (contracts.Connection, error) {
	srv, err := s.store.Server(ctx, tenantID, id)
	if err != nil {
		return contracts.Connection{}, err
	}
	return contracts.Connection{ID: srv.ID, Type: "ssh", Host: srv.Host, Port: srv.Port, User: srv.User, Fingerprint: srv.Fingerprint, Trusted: srv.Trusted}, nil
}

// Disconnect stops the platform from using SSH until the host key is confirmed again.
func (s *Service) Disconnect(ctx context.Context, a contracts.Actor, id string, dry bool) (contracts.Connection, error) {
	c, err := s.Connection(ctx, a.TenantID, id)
	if err != nil || dry {
		return c, err
	}
	if err = s.store.Disconnect(ctx, a.TenantID, id, event(a, contracts.EventDisconnected, contracts.AggregateServer, id)); err != nil {
		return contracts.Connection{}, err
	}
	c.Trusted = false
	return c, nil
}

// Permissions reports what the latest discovery could and could not read.
func (s *Service) Permissions(ctx context.Context, tenantID, id string) ([]contracts.SectionSummary, error) {
	job, err := s.discovered(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	return s.DiscoveryReport(ctx, tenantID, id, job.ID, rules.Permission)
}

func (s *Service) Applications(ctx context.Context, tenantID, serverID string) ([]contracts.Application, error) {
	job, err := s.store.LatestDiscovery(ctx, tenantID, serverID)
	if err != nil {
		return nil, err
	}
	return rules.Applications(job.Sections), nil
}

func (s *Service) Application(ctx context.Context, tenantID, serverID, id string) (contracts.Application, error) {
	apps, err := s.Applications(ctx, tenantID, serverID)
	if err != nil {
		return contracts.Application{}, err
	}
	i := slices.IndexFunc(apps, func(a contracts.Application) bool { return a.ID == id })
	if i < 0 {
		return contracts.Application{}, sharedErrors.NewNotFoundError("application not found in the latest discovery")
	}
	return apps[i], nil
}

func (s *Service) Dependencies(ctx context.Context, tenantID, serverID, id string) ([]string, error) {
	app, err := s.Application(ctx, tenantID, serverID, id)
	if err != nil {
		return nil, err
	}
	job, err := s.store.LatestDiscovery(ctx, tenantID, serverID)
	if err != nil {
		return nil, err
	}
	return rules.Dependencies(app, job.Sections), nil
}

// SaveCheck records a check; the observability probe worker picks it up and runs it.
func (s *Service) SaveCheck(ctx context.Context, a contracts.Actor, serverID, appID string, req contracts.SaveCheckRequest, dry bool) (contracts.HealthCheck, error) {
	if err := rules.Check(req); err != nil {
		return contracts.HealthCheck{}, err
	}
	if _, err := s.Application(ctx, a.TenantID, serverID, appID); err != nil {
		return contracts.HealthCheck{}, err
	}
	id, err := contracts.NewID(contracts.CheckIDPrefix)
	if err != nil {
		return contracts.HealthCheck{}, err
	}
	check := contracts.HealthCheck{TenantID: a.TenantID, ID: id, ServerID: serverID, ApplicationID: appID, SaveCheckRequest: req, CreatedAt: time.Now().UTC()}
	if dry {
		return check, nil
	}
	return check, s.store.InsertCheck(ctx, a.TenantID, check, event(a, contracts.EventCheckSaved, contracts.AggregateCheck, id))
}

// DeleteCheck also works for an application that is no longer discovered.
func (s *Service) DeleteCheck(ctx context.Context, a contracts.Actor, serverID, appID, id string) error {
	return s.store.DeleteCheck(ctx, a.TenantID, serverID, appID, id, event(a, contracts.EventCheckDeleted, contracts.AggregateCheck, id))
}

func (s *Service) Check(ctx context.Context, tenantID, id string) (contracts.HealthCheck, error) {
	return s.store.Check(ctx, tenantID, id)
}

func (s *Service) AllChecks(ctx context.Context, afterKey string, limit int) ([]contracts.HealthCheck, error) {
	return s.store.AllChecks(ctx, afterKey, limit)
}

// PlanRetention drafts a replacement of the metrics store with a new retention; it runs only once approved.
func (s *Service) PlanRetention(ctx context.Context, a contracts.Actor, componentID, retention string) (string, error) {
	var c contracts.Component
	var err error
	for _, kind := range []string{contracts.KindCollector, contracts.KindAgent} {
		if c, err = s.store.Component(ctx, a.TenantID, kind, componentID); err == nil {
			break
		}
	}
	if err != nil {
		return "", err
	}
	args := slices.Clone(c.Spec.Arguments)
	at := slices.IndexFunc(args, func(v string) bool { return strings.HasPrefix(v, contracts.RetentionFlag) })
	if at < 0 {
		return "", sharedErrors.NewRuleViolationError("RETENTION_NOT_MANAGED", "this component is not started with a retention flag")
	}
	args[at] = contracts.RetentionFlag + retention
	plan, err := s.ChangeComponent(ctx, a, c.Kind, c.ID, contracts.ActionReplace, contracts.ChangeComponentRequest{Arguments: &args}, false)
	return plan.ID, err
}

func (s *Service) Checks(ctx context.Context, tenantID, serverID, appID, after string, limit int) ([]contracts.HealthCheck, error) {
	if _, err := s.Application(ctx, tenantID, serverID, appID); err != nil {
		return nil, err
	}
	return s.store.Checks(ctx, tenantID, serverID, appID, after, limit)
}

func (s *Service) Commands(ctx context.Context, tenantID, serverID, target, after string, limit int) ([]contracts.RemoteCommand, error) {
	return s.store.Commands(ctx, tenantID, serverID, target, after, limit)
}

func (s *Service) Events(ctx context.Context, tenantID, aggregate, subject, after string, limit int) ([]contracts.Activity, error) {
	return s.store.Events(ctx, tenantID, aggregate, subject, after, limit)
}

// CancelJob stops the only kind of job that can be stopped, a discovery.
func (s *Service) CancelJob(ctx context.Context, a contracts.Actor, id string, dry bool) (contracts.Job, error) {
	job, err := s.Job(ctx, a.TenantID, id)
	if err != nil {
		return contracts.Job{}, err
	}
	if job.Kind != "discovery" || job.Status != contracts.DiscoveryRunning {
		return contracts.Job{}, sharedErrors.NewConflictError("only a running discovery can be cancelled")
	}
	if dry {
		return job, nil
	}
	if _, err = s.CancelDiscovery(ctx, a, job.ResourceID, id); err != nil {
		return contracts.Job{}, err
	}
	return s.Job(ctx, a.TenantID, id)
}

// RetryJob starts a new discovery; other work is repeated through its own route, which needs its input again.
func (s *Service) RetryJob(ctx context.Context, a contracts.Actor, id string, dry bool) (contracts.Job, error) {
	job, err := s.Job(ctx, a.TenantID, id)
	if err != nil {
		return contracts.Job{}, err
	}
	if job.Kind != "discovery" || (job.Status != contracts.DiscoveryFailed && job.Status != contracts.DiscoveryCancelled) {
		return contracts.Job{}, sharedErrors.NewConflictError("only a failed or cancelled discovery can be retried")
	}
	if dry {
		_, err = s.ValidateDiscovery(ctx, a.TenantID, job.ResourceID)
		return job, err
	}
	next, err := s.RetryDiscovery(ctx, a, job.ResourceID, id)
	if err != nil {
		return contracts.Job{}, err
	}
	return s.Job(ctx, a.TenantID, next.ID)
}
