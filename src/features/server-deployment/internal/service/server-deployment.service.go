/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT SERVICE (V.3 role 08)

 1. Role:
    - Server registry with trust-on-confirm host keys, application lifecycle and release requests.
 2. Invariants:
    - No credential is used against a host before its fingerprint is confirmed.
*/
package service

import (
	"bytes"
	"context"
	"io"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/domain/rules"
	"internal-developer-platform/src/features/server-deployment/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type Service struct {
	cfg    contracts.Config
	store  ports.Store
	ssh    ports.SSH
	keys   ports.Keys
	source ports.Source
	images ports.Images
	runs   ports.Runs
	dns    ports.DNS

	stop   context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

type Deps struct {
	Store  ports.Store
	SSH    ports.SSH
	Keys   ports.Keys
	Source ports.Source
	Images ports.Images
	Runs   ports.Runs
	DNS    ports.DNS
}

func New(cfg contracts.Config, d Deps) *Service {
	stop, cancel := context.WithCancel(context.Background())
	return &Service{cfg: cfg, store: d.Store, ssh: d.SSH, keys: d.Keys, source: d.Source, images: d.Images, runs: d.Runs, dns: d.DNS, stop: stop, cancel: cancel}
}

// Cancel stops running deployments; Wait returns once they have recorded their failure.
func (s *Service) Cancel() { s.cancel() }

func (s *Service) Wait() { s.wg.Wait() }

func seconds(n int) time.Duration { return time.Duration(n) * time.Second }

func event(a contracts.Actor, eventType, aggregate, id string) contracts.Event {
	return contracts.Event{Type: eventType, AggregateType: aggregate, AggregateID: id, ActorID: a.ID}
}

func page[T any](items []T, limit int) contracts.Page[T] {
	if len(items) > limit {
		return contracts.Page[T]{Items: items[:limit], Truncated: true}
	}
	return contracts.Page[T]{Items: items}
}

func (s *Service) Servers(ctx context.Context, tenantID string) (contracts.Page[contracts.Server], error) {
	items, err := s.store.Servers(ctx, tenantID, s.cfg.MaxListLimit+1)
	return page(items, s.cfg.MaxListLimit), err
}

func (s *Service) RegisterServer(ctx context.Context, a contracts.Actor, req contracts.RegisterServerRequest) (contracts.Server, error) {
	req.Name, req.Host, req.User = strings.TrimSpace(req.Name), strings.TrimSpace(req.Host), strings.TrimSpace(req.User)
	if req.Port == 0 {
		req.Port = s.cfg.SSHDefaultPort
	}
	if err := rules.Server(req, s.cfg.MaxPrivateKeyBytes); err != nil {
		return contracts.Server{}, err
	}
	key := []byte(strings.TrimSpace(req.PrivateKey) + "\n")
	defer clear(key)
	if err := s.ssh.ValidateKey(key); err != nil {
		return contracts.Server{}, err
	}
	id, err := contracts.NewID("srv_")
	if err != nil {
		return contracts.Server{}, err
	}
	srv := contracts.Server{TenantID: a.TenantID, ID: id, Name: req.Name, Host: req.Host, Port: req.Port, User: req.User, WebServer: contracts.WebNginx, ActiveWeb: contracts.WebNginx, CreatedAt: time.Now().UTC()}
	if srv.HostKey, srv.Fingerprint, err = s.ssh.HostKey(ctx, srv); err != nil {
		return contracts.Server{}, err
	}
	if err = s.keys.Store(ctx, a.TenantID, contracts.SecretPathPrefix+id, key); err != nil {
		return contracts.Server{}, err
	}
	if err = s.store.InsertServer(ctx, srv, event(a, contracts.EventServerAdded, contracts.AggregateServer, id)); err != nil {
		_ = s.keys.Delete(context.WithoutCancel(ctx), a.TenantID, contracts.SecretPathPrefix+id)
		return contracts.Server{}, err
	}
	return srv, nil
}

func (s *Service) TrustServer(ctx context.Context, a contracts.Actor, id string, req contracts.TrustServerRequest) (contracts.TestResult, error) {
	srv, err := s.store.Server(ctx, a.TenantID, id)
	if err != nil {
		return contracts.TestResult{}, err
	}
	if req.Fingerprint != srv.Fingerprint {
		return contracts.TestResult{}, sharedErrors.NewConflictError("the fingerprint does not match the one presented by the server")
	}
	if err = s.store.TrustServer(ctx, a.TenantID, id, event(a, contracts.EventServerTrusted, contracts.AggregateServer, id)); err != nil {
		return contracts.TestResult{}, err
	}
	return s.TestServer(ctx, a, id)
}

func (s *Service) connect(ctx context.Context, srv contracts.Server) (ports.Remote, error) {
	if !srv.Trusted {
		return nil, sharedErrors.NewConflictError("confirm the server fingerprint first")
	}
	key, err := s.keys.Read(ctx, srv.TenantID, contracts.SecretPathPrefix+srv.ID)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	return s.ssh.Dial(ctx, srv, key)
}

func (s *Service) TestServer(ctx context.Context, a contracts.Actor, id string) (contracts.TestResult, error) {
	ctx, cancel := context.WithTimeout(ctx, seconds(s.cfg.CommandTimeoutSeconds))
	defer cancel()
	srv, err := s.store.Server(ctx, a.TenantID, id)
	if err != nil {
		return contracts.TestResult{}, err
	}
	conn, err := s.connect(ctx, srv)
	if err != nil {
		return contracts.TestResult{}, err
	}
	defer func() { _ = conn.Close() }()
	return s.check(ctx, conn, srv), nil
}

func (s *Service) check(ctx context.Context, conn ports.Remote, srv contracts.Server) contracts.TestResult {
	res := contracts.TestResult{Server: srv, Ready: true}
	web := srv.ActiveWeb
	checks := []struct {
		name string
		argv []string
	}{
		{"docker", rules.Privileged(srv.User, "docker", "version", "--format", "{{.Server.Version}}")},
		{"docker service", []string{"systemctl", "is-active", "docker"}},
		{web, rules.Privileged(srv.User, rules.VersionCommand(web)...)},
		{web + " service", rules.Privileged(srv.User, rules.HealthCommand(web)...)},
		{"tar", []string{"tar", "--version"}},
	}
	if argv := rules.ValidateCommand(web); argv != nil {
		checks = append(checks, struct {
			name string
			argv []string
		}{web + " configuration", rules.Privileged(srv.User, argv...)})
	}
	for _, c := range checks {
		var out bytes.Buffer
		runErr := conn.Run(ctx, c.argv, nil, &out)
		detail, _, _ := strings.Cut(strings.TrimSpace(out.String()), "\n")
		res.Checks = append(res.Checks, contracts.Check{Name: c.name, OK: runErr == nil, Detail: detail})
		res.Ready = res.Ready && runErr == nil
	}
	return res
}

func (s *Service) DeleteServer(ctx context.Context, a contracts.Actor, id string) error {
	if err := s.store.DeleteServer(ctx, a.TenantID, id, event(a, contracts.EventServerRemoved, contracts.AggregateServer, id)); err != nil {
		return err
	}
	return s.keys.Delete(ctx, a.TenantID, contracts.SecretPathPrefix+id)
}

func (s *Service) expire(ctx context.Context, tenantID string) error {
	return s.store.ExpireStale(ctx, tenantID, seconds(s.cfg.DeployTimeoutSeconds+s.cfg.CommandTimeoutSeconds))
}

func (s *Service) Apps(ctx context.Context, tenantID string) (contracts.Page[contracts.App], error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return contracts.Page[contracts.App]{}, err
	}
	items, err := s.store.Apps(ctx, tenantID, s.cfg.MaxListLimit+1)
	for i := range items {
		items[i].URL = s.url(items[i])
	}
	return page(items, s.cfg.MaxListLimit), err
}

func (s *Service) App(ctx context.Context, tenantID, id string) (contracts.App, error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return contracts.App{}, err
	}
	app, err := s.store.App(ctx, tenantID, id)
	app.URL = s.url(app)
	return app, err
}

func (s *Service) Releases(ctx context.Context, tenantID, appID string) (contracts.Page[contracts.Release], error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return contracts.Page[contracts.Release]{}, err
	}
	items, err := s.store.Releases(ctx, tenantID, appID, s.cfg.MaxListLimit+1)
	return page(items, s.cfg.MaxListLimit), err
}

func (s *Service) Release(ctx context.Context, tenantID, id string) (contracts.Release, error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return contracts.Release{}, err
	}
	return s.store.Release(ctx, tenantID, id)
}

func (s *Service) newRelease(tenantID, appID, commit string) (contracts.Release, error) {
	id, err := contracts.NewID("rel_")
	return contracts.Release{
		TenantID: tenantID, ID: id, AppID: appID, CommitSHA: commit, Image: s.cfg.ImagePrefix + "/" + appID + ":" + id,
		Status: contracts.StatusDeploying, Source: contracts.SourceCommit, CreatedAt: time.Now().UTC(),
	}, err
}

func (s *Service) CreateApp(ctx context.Context, a contracts.Actor, req contracts.CreateAppRequest) (contracts.Release, error) {
	srv, err := s.store.Server(ctx, a.TenantID, req.ServerID)
	if err != nil {
		return contracts.Release{}, err
	}
	if !srv.Trusted {
		return contracts.Release{}, sharedErrors.NewConflictError("confirm the server fingerprint first")
	}
	if err = s.notInSetup(ctx, a.TenantID, srv.ID); err != nil {
		return contracts.Release{}, err
	}
	req.Name, req.Hostname, req.Dockerfile = strings.TrimSpace(req.Name), strings.ToLower(strings.TrimSpace(req.Hostname)), strings.TrimSpace(req.Dockerfile)
	if req.Hostname == "" {
		req.Hostname = strings.ToLower(srv.Host)
	}
	if req.Dockerfile == "" {
		req.Dockerfile = contracts.DefaultDockerfile
	}
	if err = rules.App(req); err != nil {
		return contracts.Release{}, err
	}
	id, err := contracts.NewID("app_")
	if err != nil {
		return contracts.Release{}, err
	}
	app := contracts.App{
		TenantID: a.TenantID, ID: id, ServerID: req.ServerID, Name: req.Name, RepositoryID: req.RepositoryID,
		Dockerfile: path.Clean(req.Dockerfile), ContainerPort: req.ContainerPort, Hostname: req.Hostname, CreatedAt: time.Now().UTC(),
	}
	rel, err := s.newRelease(a.TenantID, id, req.CommitSHA)
	if err != nil {
		return contracts.Release{}, err
	}
	if err = s.store.InsertApp(ctx, app, rel, event(a, contracts.EventDeployRequested, contracts.AggregateApp, id)); err != nil {
		return contracts.Release{}, err
	}
	s.start(ctx, a, srv, app, rel)
	return rel, nil
}

func (s *Service) launch(ctx context.Context, a contracts.Actor, appID string, shape func(*contracts.Release) error, commit string) (contracts.Release, error) {
	if err := s.expire(ctx, a.TenantID); err != nil {
		return contracts.Release{}, err
	}
	app, err := s.store.App(ctx, a.TenantID, appID)
	if err != nil {
		return contracts.Release{}, err
	}
	srv, err := s.store.Server(ctx, a.TenantID, app.ServerID)
	if err != nil {
		return contracts.Release{}, err
	}
	if err = s.notInSetup(ctx, a.TenantID, srv.ID); err != nil {
		return contracts.Release{}, err
	}
	rel, err := s.newRelease(a.TenantID, appID, commit)
	if err != nil {
		return contracts.Release{}, err
	}
	if err = shape(&rel); err != nil {
		return contracts.Release{}, err
	}
	if err = s.store.InsertRelease(ctx, rel, event(a, contracts.EventDeployRequested, contracts.AggregateApp, appID)); err != nil {
		return contracts.Release{}, err
	}
	s.start(ctx, a, srv, app, rel)
	return rel, nil
}

func (s *Service) Deploy(ctx context.Context, a contracts.Actor, appID string, req contracts.DeployRequest) (contracts.Release, error) {
	switch req.Source {
	case "", contracts.SourceCommit:
		if err := rules.Commit(req.CommitSHA); err != nil {
			return contracts.Release{}, err
		}
		return s.launch(ctx, a, appID, func(*contracts.Release) error { return nil }, req.CommitSHA)
	case contracts.SourceImage:
		run, err := s.passedRun(ctx, a.TenantID, req.RunID)
		if err != nil {
			return contracts.Release{}, err
		}
		if req.CommitSHA != "" && req.CommitSHA != run.CommitSHA {
			return contracts.Release{}, sharedErrors.NewValidationError("commitSha does not match the run")
		}
		if _, err = s.builtImage(ctx, a.TenantID, req.RunID); err != nil {
			return contracts.Release{}, err
		}
		return s.launch(ctx, a, appID, func(r *contracts.Release) error {
			r.Source, r.RunID = contracts.SourceImage, run.RunID
			return nil
		}, run.CommitSHA)
	}
	return contracts.Release{}, sharedErrors.NewValidationError("source must be commit or image")
}

// passedRun refuses a run whose image did not pass every gate of the platform.
func (s *Service) passedRun(ctx context.Context, tenantID, runID string) (contracts.BuildRun, error) {
	if runID == "" {
		return contracts.BuildRun{}, sharedErrors.NewValidationError("runId is required when source is image")
	}
	run, err := s.runs.Run(ctx, tenantID, runID)
	if err != nil {
		return run, err
	}
	if run.Status != contracts.RunReady || run.ImageRepository == "" {
		return run, sharedErrors.NewRuleViolationError("IMAGE_NOT_PASSED", "only the image of a run that passed its gates and is READY can be sent")
	}
	if rules.Commit(run.CommitSHA) != nil {
		return run, sharedErrors.NewRuleViolationError("IMAGE_HAS_NO_COMMIT", "the run has no commit SHA")
	}
	return run, nil
}

func (s *Service) builtImage(ctx context.Context, tenantID, runID string) (string, error) {
	run, err := s.passedRun(ctx, tenantID, runID)
	if err != nil {
		return "", err
	}
	tag := rules.ImageTag(run.ImageRepository, run.RunID)
	if _, err = s.images.Digest(ctx, tag); err != nil {
		return "", sharedErrors.NewRuleViolationError("IMAGE_NOT_ON_BUILD_HOST", "the built image is not on the build host; enable build keep_images and rebuild")
	}
	return tag, nil
}

func (s *Service) Rollback(ctx context.Context, a contracts.Actor, appID string, req contracts.RollbackRequest) (contracts.Release, error) {
	target, err := s.store.Release(ctx, a.TenantID, req.ReleaseID)
	if err != nil {
		return contracts.Release{}, err
	}
	if target.AppID != appID || target.Status != contracts.StatusSuperseded {
		return contracts.Release{}, sharedErrors.NewConflictError("only a release that was live before can be restored")
	}
	return s.launch(ctx, a, appID, func(r *contracts.Release) error {
		r.Image, r.Reuse, r.Source, r.RunID = target.Image, true, target.Source, target.RunID
		return nil
	}, target.CommitSHA)
}

// shortcut: live release and images are looked up in the newest max_list_limit releases; query by status when histories grow past it.
func (s *Service) live(ctx context.Context, tenantID, appID string) (contracts.Release, bool, error) {
	items, err := s.store.Releases(ctx, tenantID, appID, s.cfg.MaxListLimit)
	for _, r := range items {
		if r.Status == contracts.StatusLive {
			return r, true, err
		}
	}
	return contracts.Release{}, false, err
}

func containerName(r contracts.Release) string { return r.AppID + "-" + r.ID }

func appLabel(appID string) string { return "idp.app=" + appID }

func (s *Service) url(app contracts.App) string {
	return rules.URL(app.Hostname, s.cfg.NginxListenPort, s.cfg.HTTPSListenPort, app.CertExpiresAt != nil)
}

// writeSite writes, validates and reloads one site of the given web server.
func (s *Service) writeSite(ctx context.Context, conn ports.Remote, srv contracts.Server, web string, site rules.Site, out io.Writer) error {
	content := strings.NewReader(rules.RenderSite(s.cfg, web, site))
	if err := conn.Run(ctx, rules.Privileged(srv.User, "tee", rules.SitePath(s.cfg, web, site.AppID)), content, io.Discard); err != nil {
		return err
	}
	for _, argv := range [][]string{rules.ValidateCommand(web), rules.ReloadCommand(web)} {
		if argv == nil {
			continue
		}
		if err := conn.Run(ctx, rules.Privileged(srv.User, argv...), nil, out); err != nil {
			return err
		}
	}
	if web != contracts.WebTraefik {
		return nil
	}
	// traefik has no reload command; give its file watcher time before the old container goes.
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(seconds(s.cfg.StartupCheckSeconds)):
		return nil
	}
}

func (s *Service) removeSite(ctx context.Context, conn ports.Remote, srv contracts.Server, appID string, out io.Writer) error {
	if err := conn.Run(ctx, rules.Privileged(srv.User, "rm", "-f", rules.SitePath(s.cfg, srv.ActiveWeb, appID)), nil, out); err != nil {
		return err
	}
	if argv := rules.ReloadCommand(srv.ActiveWeb); argv != nil {
		return conn.Run(ctx, rules.Privileged(srv.User, argv...), nil, out)
	}
	return nil
}

func (s *Service) RuntimeLog(ctx context.Context, tenantID, appID string) (contracts.RuntimeLog, error) {
	ctx, cancel := context.WithTimeout(ctx, seconds(s.cfg.CommandTimeoutSeconds))
	defer cancel()
	app, err := s.store.App(ctx, tenantID, appID)
	if err != nil {
		return contracts.RuntimeLog{}, err
	}
	rel, ok, err := s.live(ctx, tenantID, appID)
	if err != nil || !ok {
		return contracts.RuntimeLog{}, err
	}
	srv, err := s.store.Server(ctx, tenantID, app.ServerID)
	if err != nil {
		return contracts.RuntimeLog{}, err
	}
	conn, err := s.connect(ctx, srv)
	if err != nil {
		return contracts.RuntimeLog{}, err
	}
	defer func() { _ = conn.Close() }()
	out := &logSink{max: s.cfg.MaxLogBytes}
	err = conn.Run(ctx, rules.Privileged(srv.User, "docker", "logs", "--tail", strconv.Itoa(s.cfg.RuntimeLogLines), containerName(rel)), nil, out)
	if err != nil {
		return contracts.RuntimeLog{}, sharedErrors.NewDownstreamUnavailableError("container logs could not be read")
	}
	return contracts.RuntimeLog{Log: out.take()}, nil
}

// DeleteApp removes the site, containers and images from the server, then the records.
func (s *Service) DeleteApp(ctx context.Context, a contracts.Actor, appID string) error {
	ctx, cancel := context.WithTimeout(ctx, seconds(s.cfg.CommandTimeoutSeconds))
	defer cancel()
	app, err := s.App(ctx, a.TenantID, appID)
	if err != nil {
		return err
	}
	if app.Status == contracts.StatusDeploying {
		return sharedErrors.NewConflictError("wait for the running deployment to finish")
	}
	srv, err := s.store.Server(ctx, a.TenantID, app.ServerID)
	if err != nil {
		return err
	}
	conn, err := s.connect(ctx, srv)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	out := &logSink{max: s.cfg.MaxLogBytes}
	run := func(argv ...string) error { return conn.Run(ctx, rules.Privileged(srv.User, argv...), nil, out) }
	err = s.removeSite(ctx, conn, srv, appID, out)
	var ids bytes.Buffer
	if err == nil {
		err = conn.Run(ctx, rules.Privileged(srv.User, "docker", "ps", "-aq", "--filter", "label="+appLabel(appID)), nil, &ids)
	}
	if err == nil && ids.Len() > 0 {
		err = run(append([]string{"docker", "rm", "-f"}, strings.Fields(ids.String())...)...)
	}
	if err != nil {
		return sharedErrors.NewDownstreamUnavailableError("the application could not be removed from the server: " + out.take())
	}
	releases, err := s.store.Releases(ctx, a.TenantID, appID, s.cfg.MaxListLimit)
	if err != nil {
		return err
	}
	for _, r := range releases {
		_ = run("docker", "rmi", r.Image)
	}
	if app.CertExpiresAt != nil {
		_ = run("certbot", "delete", "--non-interactive", "--cert-name", rules.CertName(appID))
	}
	s.dropDNS(ctx, a.TenantID, app)
	return s.store.DeleteApp(ctx, a.TenantID, appID, event(a, contracts.EventAppRemoved, contracts.AggregateApp, appID))
}
