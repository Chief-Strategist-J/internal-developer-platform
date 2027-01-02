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
	"errors"
	"io"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/domain/rules"
	"internal-developer-platform/src/features/server-deployment/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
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

func (s *Service) Servers(ctx context.Context, tenantID, after string, limit int) ([]contracts.Server, error) {
	return s.store.Servers(ctx, tenantID, after, limit)
}

func (s *Service) RegisterServer(ctx context.Context, a contracts.Actor, req contracts.RegisterServerRequest) (contracts.Server, error) {
	req.Name, req.Host, req.User = strings.TrimSpace(req.Name), strings.TrimSpace(req.Host), strings.TrimSpace(req.User)
	if req.Port == 0 {
		req.Port = s.cfg.SSHDefaultPort
	}
	if err := rules.Server(req, s.cfg.MaxPrivateKeyBytes); err != nil {
		return contracts.Server{}, err
	}
	if err := rules.ValidWebServer(s.cfg.DefaultWebServer); err != nil {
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
	srv := contracts.Server{TenantID: a.TenantID, ID: id, Name: req.Name, Host: req.Host, Port: req.Port, User: req.User, WebServer: s.cfg.DefaultWebServer, ActiveWeb: contracts.WebNone, CreatedAt: time.Now().UTC(), CollectLogs: req.CollectLogs, DiscoverOnTrust: req.Discover, SetUpOnTrust: req.SetUp}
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
	res, err := s.TestServer(ctx, a, id)
	res.Refused = s.afterTrust(ctx, a, srv)
	return res, err
}

// afterTrust starts what was asked for at registration; a refusal does not undo the trust.
func (s *Service) afterTrust(ctx context.Context, a contracts.Actor, srv contracts.Server) (refused []string) {
	warn := func(what string, err error) {
		if err != nil {
			// Only a client-side refusal is worded for the user; anything else stays in the log.
			reason := "see the platform log"
			var app *sharedErrors.ApplicationError
			if errors.As(err, &app) && app.StatusCode < http.StatusInternalServerError {
				reason = app.Message
			}
			refused = append(refused, what+" did not start: "+reason)
			instrument.Log(ctx, observability.LogLevelWarn, what+" asked for at registration did not start", observability.String("serverId", srv.ID), observability.String("error", err.Error()))
		}
	}
	if srv.DiscoverOnTrust {
		_, err := s.Discover(ctx, a, srv.ID)
		warn("discovery", err)
	}
	if srv.SetUpOnTrust {
		_, err := s.Setup(ctx, a, srv.ID, contracts.SetupRequest{})
		warn("setup", err)
	}
	return refused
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
	type probe = struct {
		name string
		argv []string
	}
	checks := []probe{
		{"docker", rules.Privileged(srv.User, "docker", "version", "--format", "{{.Server.Version}}")},
		{"docker service", []string{"systemctl", "is-active", "docker"}},
		{"tar", []string{"tar", "--version"}},
	}
	switch {
	case srv.Kubernetes:
		checks = append(checks, probe{"kubernetes", []string{"systemctl", "is-active", "k3s"}})
		if web != contracts.WebNone {
			checks = append(checks, probe{web + " service", rules.Privileged(srv.User, rules.KubeRolloutStatus(s.cfg, rules.ContainerName(web))...)})
		}
	case web != contracts.WebNone:
		checks = append(checks,
			probe{web, rules.Privileged(srv.User, rules.VersionCommand(web)...)},
			probe{web + " service", rules.Privileged(srv.User, rules.HealthCommand(web)...)})
		cfg, err := s.effective(ctx, srv.TenantID)
		if argv := rules.ValidateCommand(cfg, web); err == nil && argv != nil {
			checks = append(checks, probe{web + " configuration", rules.Privileged(srv.User, argv...)})
		}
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

func (s *Service) Apps(ctx context.Context, tenantID, after string, limit int) ([]contracts.App, error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return nil, err
	}
	items, err := s.store.Apps(ctx, tenantID, after, limit)
	for i := range items {
		items[i].URL = s.url(items[i])
	}
	return items, err
}

func (s *Service) App(ctx context.Context, tenantID, id string) (contracts.App, error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return contracts.App{}, err
	}
	app, err := s.store.App(ctx, tenantID, id)
	app.URL = s.url(app)
	return app, err
}

func (s *Service) Releases(ctx context.Context, tenantID, appID, after string, limit int) ([]contracts.Release, error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return nil, err
	}
	return s.store.Releases(ctx, tenantID, appID, after, limit)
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
		Status: contracts.StatusDeploying, Source: contracts.SourceCommit, Runtime: contracts.RuntimeDocker, CreatedAt: time.Now().UTC(),
	}, err
}

func runtimeOf(srv contracts.Server) string {
	if srv.Kubernetes {
		return contracts.RuntimeKubernetes
	}
	return contracts.RuntimeDocker
}

func (s *Service) CreateApp(ctx context.Context, a contracts.Actor, req contracts.CreateAppRequest) (contracts.Release, error) {
	srv, err := s.store.Server(ctx, a.TenantID, req.ServerID)
	if err != nil {
		return contracts.Release{}, err
	}
	if !srv.Trusted {
		return contracts.Release{}, sharedErrors.NewConflictError("confirm the server fingerprint first")
	}
	req.Name, req.Hostname, req.Dockerfile = strings.TrimSpace(req.Name), strings.ToLower(strings.TrimSpace(req.Hostname)), strings.TrimSpace(req.Dockerfile)
	if req.Hostname == "" {
		req.Hostname = strings.ToLower(srv.Host)
	}
	if req.Dockerfile == "" {
		req.Dockerfile = contracts.DefaultDockerfile
	}
	req.Image = strings.TrimSpace(req.Image)
	if err = rules.App(req); err != nil {
		return contracts.Release{}, err
	}
	commit := req.CommitSHA
	if req.Source == contracts.SourceImage {
		commit = ""
	}
	if req.Source == contracts.SourceImage && req.RunID != "" {
		run, err := s.passedRun(ctx, a.TenantID, req.RunID)
		if err != nil {
			return contracts.Release{}, err
		}
		if _, err = s.builtImage(ctx, a.TenantID, req.RunID); err != nil {
			return contracts.Release{}, err
		}
		commit = run.CommitSHA
	}
	id, err := contracts.NewID("app_")
	if err != nil {
		return contracts.Release{}, err
	}
	app := contracts.App{
		TenantID: a.TenantID, ID: id, ServerID: req.ServerID, Name: req.Name, RepositoryID: req.RepositoryID,
		Dockerfile: path.Clean(req.Dockerfile), ContainerPort: req.ContainerPort, Hostname: req.Hostname, CreatedAt: time.Now().UTC(),
	}
	rel, err := s.newRelease(a.TenantID, id, commit)
	if err != nil {
		return contracts.Release{}, err
	}
	rel.Runtime = runtimeOf(srv)
	if req.Source == contracts.SourceImage {
		rel.Source, rel.RunID, rel.ImageRef = contracts.SourceImage, req.RunID, req.Image
	}
	if err = s.store.InsertApp(ctx, app, rel, event(a, contracts.EventDeployRequested, contracts.AggregateApp, id).About(rel.ID)); err != nil {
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
	rel, err := s.newRelease(a.TenantID, appID, commit)
	if err != nil {
		return contracts.Release{}, err
	}
	rel.Runtime = runtimeOf(srv)
	if err = shape(&rel); err != nil {
		return contracts.Release{}, err
	}
	if err = s.store.InsertRelease(ctx, rel, event(a, contracts.EventDeployRequested, contracts.AggregateApp, appID).About(rel.ID)); err != nil {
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
		app, err := s.store.App(ctx, a.TenantID, appID)
		if err != nil {
			return contracts.Release{}, err
		}
		if app.RepositoryID == "" {
			return contracts.Release{}, sharedErrors.NewRuleViolationError("APP_HAS_NO_REPOSITORY", "this application runs an image, deploy it with source image")
		}
		return s.launch(ctx, a, appID, func(*contracts.Release) error { return nil }, req.CommitSHA)
	case contracts.SourceImage:
		req.Image = strings.TrimSpace(req.Image)
		if err := rules.ImageSource(req.Image, req.RunID); err != nil {
			return contracts.Release{}, err
		}
		if req.Image != "" {
			return s.launch(ctx, a, appID, func(r *contracts.Release) error {
				r.Source, r.ImageRef = contracts.SourceImage, req.Image
				return nil
			}, "")
		}
		run, err := s.passedRun(ctx, a.TenantID, req.RunID)
		if err != nil {
			return contracts.Release{}, err
		}
		if req.CommitSHA != "" && req.CommitSHA != run.CommitSHA {
			return contracts.Release{}, sharedErrors.NewValidationError("commitSha does not match the run").At("commitSha")
		}
		if _, err = s.builtImage(ctx, a.TenantID, req.RunID); err != nil {
			return contracts.Release{}, err
		}
		return s.launch(ctx, a, appID, func(r *contracts.Release) error {
			r.Source, r.RunID = contracts.SourceImage, run.RunID
			return nil
		}, run.CommitSHA)
	}
	return contracts.Release{}, sharedErrors.NewValidationError("source must be commit or image").At("source")
}

// passedRun refuses a run whose image did not pass every gate of the platform.
func (s *Service) passedRun(ctx context.Context, tenantID, runID string) (contracts.BuildRun, error) {
	if runID == "" {
		return contracts.BuildRun{}, sharedErrors.NewValidationError("runId is required when source is image").At("runId")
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
		return "", sharedErrors.NewRuleViolationError("IMAGE_NOT_ON_BUILD_HOST", "the built image is not on the build host; turn on Keep built images in the deployment settings and rebuild")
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
		r.Image, r.Reuse, r.Source, r.RunID, r.ImageRef = target.Image, true, target.Source, target.RunID, target.ImageRef
		return nil
	}, target.CommitSHA)
}

// shortcut: live release and images are looked up in the newest max_list_limit releases; query by status when histories grow past it.
func (s *Service) live(ctx context.Context, tenantID, appID string) (contracts.Release, bool, error) {
	items, err := s.store.Releases(ctx, tenantID, appID, "", s.cfg.MaxListLimit)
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
	// Without a web server the container's published port is the address.
	if app.ActiveWeb == contracts.WebNone {
		if app.LivePort == 0 {
			return ""
		}
		return "http://" + net.JoinHostPort(app.ServerHost, strconv.Itoa(app.LivePort))
	}
	return rules.URL(app.Hostname, s.cfg.NginxListenPort, s.cfg.HTTPSListenPort, app.CertExpiresAt != nil)
}

// sites are the live sites of a server with one application replaced, or dropped when next is nil.
func (s *Service) sites(ctx context.Context, srv contracts.Server, appID string, next *rules.Site) ([]rules.Site, error) {
	live, err := s.store.LiveSites(ctx, srv.TenantID, srv.ID)
	if err != nil {
		return nil, err
	}
	var out []rules.Site
	if next != nil {
		out = append(out, *next)
	}
	for _, l := range live {
		if l.AppID != appID {
			out = append(out, rules.Site{AppID: l.AppID, Hostname: l.Hostname, Upstream: l.HostPort, TLS: l.HasCert})
		}
	}
	return out, nil
}

// The previous file is kept beside the new one; no server includes a .bak file.
const (
	backupScript  = `if [ -f "$0" ]; then cp -p "$0" "$0.bak"; else rm -f "$0.bak"; fi`
	restoreScript = `if [ -f "$0.bak" ]; then mv -f "$0.bak" "$0"; else rm -f "$0"; fi`
)

// apply puts one config file, validates, reloads and health checks; a failure restores the previous file.
func (s *Service) apply(ctx context.Context, conn ports.Remote, srv contracts.Server, cfg contracts.Config, web, file, content string, out io.Writer) error {
	validate, reload, health := rules.Commands(cfg, web, srv.Kubernetes)
	run := func(ctx context.Context, argv []string) error {
		if len(argv) == 0 {
			return nil
		}
		return conn.Run(ctx, rules.Privileged(srv.User, argv...), nil, out)
	}
	if err := run(ctx, []string{"sh", "-c", backupScript, file}); err != nil {
		return err
	}
	err := conn.Run(ctx, rules.Privileged(srv.User, "tee", file), strings.NewReader(content), io.Discard)
	if err == nil {
		err = run(ctx, validate)
	}
	if err == nil {
		err = run(ctx, reload)
	}
	if err == nil {
		err = run(ctx, health)
	}
	if err != nil {
		undo := context.WithoutCancel(ctx)
		if run(undo, []string{"sh", "-c", restoreScript, file}) == nil {
			_ = run(undo, reload)
		}
	}
	return err
}

// writeSite writes one site of the given web server; callers hold the server's site lock.
func (s *Service) writeSite(ctx context.Context, conn ports.Remote, srv contracts.Server, web string, site rules.Site, out io.Writer) error {
	if web == contracts.WebNone {
		return nil
	}
	cfg, err := s.effective(ctx, srv.TenantID)
	if err != nil {
		return err
	}
	if srv.Kubernetes {
		cfg = rules.KubeConfig(cfg, web)
	}
	if web == contracts.WebHAProxy && site.TLS {
		if err = conn.Run(ctx, rules.Privileged(srv.User, rules.KeyLink(cfg, site.AppID)...), nil, out); err != nil {
			return err
		}
	}
	var content string
	if rules.SharedConfig(web) {
		sites, err := s.sites(ctx, srv, site.AppID, &site)
		if err != nil {
			return err
		}
		content = rules.RenderShared(cfg, web, sites)
	} else {
		content = rules.RenderSite(cfg, web, site)
	}
	if err = s.apply(ctx, conn, srv, cfg, web, rules.SitePath(cfg, web, site.AppID), content, out); err != nil {
		return err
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
	web := srv.ActiveWeb
	if web == contracts.WebNone {
		return nil
	}
	cfg, err := s.effective(ctx, srv.TenantID)
	if err != nil {
		return err
	}
	if srv.Kubernetes {
		cfg = rules.KubeConfig(cfg, web)
	}
	if rules.SharedConfig(web) {
		sites, err := s.sites(ctx, srv, appID, nil)
		if err != nil {
			return err
		}
		return s.apply(ctx, conn, srv, cfg, web, rules.SitePath(cfg, web, appID), rules.RenderShared(cfg, web, sites), out)
	}
	if err = conn.Run(ctx, rules.Privileged(srv.User, "rm", "-f", rules.SitePath(cfg, web, appID)), nil, out); err != nil {
		return err
	}
	if _, argv, _ := rules.Commands(cfg, web, srv.Kubernetes); argv != nil {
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
	logs := []string{"docker", "logs", "--tail", strconv.Itoa(s.cfg.RuntimeLogLines), containerName(rel)}
	if rel.Runtime == contracts.RuntimeKubernetes {
		logs = rules.KubeLogs(s.cfg, appID, s.cfg.RuntimeLogLines)
	}
	err = conn.Run(ctx, rules.Privileged(srv.User, logs...), nil, out)
	if err != nil {
		return contracts.RuntimeLog{}, sharedErrors.NewDownstreamUnavailableError("container logs could not be read")
	}
	return contracts.RuntimeLog{Log: rules.Redact(out.take())}, nil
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
	unlock, err := s.store.LockSites(ctx, a.TenantID, app.ServerID)
	if err != nil {
		return err
	}
	defer unlock()
	// A deployment may have started while the lock was awaited.
	if app, err = s.App(ctx, a.TenantID, appID); err != nil {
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
	if err == nil && srv.Kubernetes {
		err = run(rules.KubeRemove(s.cfg, appID)...)
	}
	var ids bytes.Buffer
	if err == nil {
		err = conn.Run(ctx, rules.Privileged(srv.User, "docker", "ps", "-aq", "--filter", "label="+appLabel(appID)), nil, &ids)
	}
	if err == nil && ids.Len() > 0 {
		err = run(append([]string{"docker", "rm", "-f"}, strings.Fields(ids.String())...)...)
	}
	if err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, "application removal failed", observability.String("output", out.take()))
		return sharedErrors.NewDownstreamUnavailableError("the application could not be removed from the server")
	}
	releases, err := s.store.Releases(ctx, a.TenantID, appID, "", s.cfg.MaxListLimit)
	if err != nil {
		return err
	}
	for _, r := range releases {
		_ = run("docker", "rmi", r.Image)
		if srv.Kubernetes {
			_ = run(rules.RemoveImage(r.Image)...)
		}
	}
	if app.CertExpiresAt != nil {
		_ = run("certbot", "delete", "--non-interactive", "--cert-name", rules.CertName(appID))
	}
	s.dropDNS(ctx, a.TenantID, app)
	return s.store.DeleteApp(ctx, a.TenantID, appID, event(a, contracts.EventAppRemoved, contracts.AggregateApp, appID))
}
