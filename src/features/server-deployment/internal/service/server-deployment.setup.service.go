/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER SETUP (V.3 role 09)

 1. Role:
    - Installs docker, the chosen web server (or none) and optionally k3s over SSH, moves live sites and records each run.
 2. Invariants:
    - Every step is safe to repeat and only the configured packages are installed; every command is logged.
    - The old web server keeps serving until the new configuration validates, and is restarted if the new one fails to start.
*/
package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/domain/rules"
	"internal-developer-platform/src/features/server-deployment/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *Service) webServerAllowed(ctx context.Context, tenantID, web string) error {
	if err := rules.ValidWebServer(web); err != nil {
		return err
	}
	if !rules.Containerised(web) {
		return nil
	}
	cfg, err := s.effective(ctx, tenantID)
	if err == nil && rules.Image(cfg, web) == "" {
		return sharedErrors.NewRuleViolationError("WEB_SERVER_IMAGE_MISSING", "set server_deployment."+web+"_image")
	}
	return err
}

// UpdateServer renames a server or records the chosen web server; a setup run switches the server to it.
func (s *Service) UpdateServer(ctx context.Context, a contracts.Actor, id string, req contracts.UpdateServerRequest) (contracts.Server, error) {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" && req.WebServer == "" {
		return contracts.Server{}, sharedErrors.NewValidationError("name or webServer is required")
	}
	if req.Name != "" {
		if err := rules.ServerName(req.Name); err != nil {
			return contracts.Server{}, err
		}
	}
	if req.WebServer != "" {
		if err := s.webServerAllowed(ctx, a.TenantID, req.WebServer); err != nil {
			return contracts.Server{}, err
		}
	}
	if _, err := s.store.Server(ctx, a.TenantID, id); err != nil {
		return contracts.Server{}, err
	}
	if err := s.store.UpdateServer(ctx, a.TenantID, id, req.Name, req.WebServer, event(a, contracts.EventWebServerSet, contracts.AggregateServer, id)); err != nil {
		return contracts.Server{}, err
	}
	return s.store.Server(ctx, a.TenantID, id)
}

func (s *Service) SetupRuns(ctx context.Context, tenantID, serverID string) (contracts.Page[contracts.SetupRun], error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return contracts.Page[contracts.SetupRun]{}, err
	}
	if _, err := s.store.Server(ctx, tenantID, serverID); err != nil {
		return contracts.Page[contracts.SetupRun]{}, err
	}
	items, err := s.store.SetupRuns(ctx, tenantID, serverID, s.cfg.MaxListLimit+1)
	return page(items, s.cfg.MaxListLimit), err
}

func (s *Service) SetupRun(ctx context.Context, tenantID, serverID, runID string) (contracts.SetupRun, error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return contracts.SetupRun{}, err
	}
	return s.store.SetupRun(ctx, tenantID, serverID, runID)
}

func (s *Service) notInSetup(ctx context.Context, tenantID, serverID string) error {
	runs, err := s.store.SetupRuns(ctx, tenantID, serverID, 1)
	if err == nil && len(runs) > 0 && runs[0].Status == contracts.SetupRunning {
		return sharedErrors.NewConflictError("wait for the running server setup to finish")
	}
	return err
}

func (s *Service) Status(ctx context.Context, tenantID, id string) (contracts.TestResult, error) {
	return s.TestServer(ctx, contracts.Actor{TenantID: tenantID}, id)
}

func (s *Service) Setup(ctx context.Context, a contracts.Actor, serverID string, req contracts.SetupRequest) (contracts.SetupRun, error) {
	if err := s.expire(ctx, a.TenantID); err != nil {
		return contracts.SetupRun{}, err
	}
	srv, err := s.store.Server(ctx, a.TenantID, serverID)
	if err != nil {
		return contracts.SetupRun{}, err
	}
	if !srv.Trusted {
		return contracts.SetupRun{}, sharedErrors.NewConflictError("confirm the server fingerprint first")
	}
	if req.WebServer != "" {
		srv.WebServer = req.WebServer
	}
	if err = s.webServerAllowed(ctx, a.TenantID, srv.WebServer); err != nil {
		return contracts.SetupRun{}, err
	}
	if (srv.Kubernetes || req.InstallKubernetes) && srv.WebServer == contracts.WebLighttpd {
		return contracts.SetupRun{}, sharedErrors.NewRuleViolationError("KUBERNETES_WEB_SERVER_UNSUPPORTED", "lighttpd has no official image; choose another web server for kubernetes")
	}
	if req.InstallKubernetes && (s.cfg.K3sVersion == "" || s.cfg.K3sInstallURL == "") {
		return contracts.SetupRun{}, sharedErrors.NewRuleViolationError("KUBERNETES_SETTINGS_MISSING", "set server_deployment.k3s_version and k3s_install_url")
	}
	if req.WebServer != "" {
		if err = s.store.UpdateServer(ctx, a.TenantID, serverID, "", req.WebServer, event(a, contracts.EventWebServerSet, contracts.AggregateServer, serverID)); err != nil {
			return contracts.SetupRun{}, err
		}
	}
	id, err := contracts.NewID("setup_")
	if err != nil {
		return contracts.SetupRun{}, err
	}
	run := contracts.SetupRun{TenantID: a.TenantID, ID: id, ServerID: serverID, WebServer: srv.WebServer, InstallKubernetes: req.InstallKubernetes, Status: contracts.SetupRunning, CreatedAt: time.Now().UTC()}
	if err = s.store.InsertSetupRun(ctx, run, event(a, contracts.EventSetupRequested, contracts.AggregateServer, serverID).About(run.ID)); err != nil {
		return contracts.SetupRun{}, err
	}
	s.startSetup(ctx, a, srv, run)
	return run, nil
}

func (s *Service) startSetup(ctx context.Context, a contracts.Actor, srv contracts.Server, run contracts.SetupRun) {
	base := context.WithoutCancel(ctx)
	s.wg.Add(1)
	instrument.Launch(base, func(base context.Context) {
		defer s.wg.Done()
		ctx, cancel := context.WithTimeout(base, seconds(s.cfg.DeployTimeoutSeconds))
		defer cancel()
		defer context.AfterFunc(s.stop, cancel)()
		log := &logSink{max: s.cfg.MaxLogBytes, every: seconds(s.cfg.LogFlushSeconds)}
		log.flush = func(chunk string) {
			if err := s.store.AppendSetupLog(base, run.TenantID, run.ID, chunk, s.cfg.MaxLogBytes); err != nil {
				instrument.Log(base, observability.LogLevelWarn, "setup log append failed", observability.String("error", err.Error()))
			}
		}
		eventType := contracts.EventSetupSucceeded
		run.Status = contracts.SetupSucceeded
		// Held until the new web server is recorded, so no deployment writes for the old one.
		unlock, err := s.store.LockSites(ctx, run.TenantID, srv.ID)
		if err == nil {
			defer unlock()
			err = s.setup(ctx, srv, run, log)
		}
		if err != nil {
			_, _ = fmt.Fprintf(log, "\nFAILED: %s\n", err)
			run.Status, run.Failure, eventType = contracts.SetupFailed, err.Error(), contracts.EventSetupFailed
		}
		log.drain()
		if err := s.store.FinishSetupRun(base, run, event(a, eventType, contracts.AggregateServer, srv.ID).About(run.ID)); err != nil {
			instrument.Log(base, observability.LogLevelError, "setup outcome could not be recorded", observability.String("error", err.Error()))
		}
	})
}

type shell struct {
	ctx  context.Context
	conn ports.Remote
	user string
	log  *logSink
}

func (h shell) run(argv ...string) error { return h.pipe(nil, h.log, argv...) }

// pipe logs the command line before running it; no command carries a secret.
func (h shell) pipe(stdin io.Reader, out io.Writer, argv ...string) error {
	full := rules.Privileged(h.user, argv...)
	_, _ = fmt.Fprintf(h.log, "\n$ %s\n", rules.Quote(full))
	defer h.log.drain()
	return h.conn.Run(h.ctx, full, stdin, out)
}

func (h shell) output(argv ...string) (string, error) {
	var out bytes.Buffer
	err := h.pipe(nil, &out, argv...)
	return strings.TrimSpace(out.String()), err
}

func (s *Service) setup(ctx context.Context, srv contracts.Server, run contracts.SetupRun, log *logSink) error {
	web := run.WebServer
	cfg, err := s.effective(ctx, srv.TenantID)
	if err != nil {
		return err
	}
	conn, err := s.connect(ctx, srv)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	h := shell{ctx: ctx, conn: conn, user: srv.User, log: log}
	release, err := h.output("cat", "/etc/os-release")
	if err != nil {
		return errors.New("the operating system could not be identified")
	}
	id, family, ok := rules.OSFamily(release, s.cfg.OSFamilies)
	if !ok {
		return fmt.Errorf("operating system %q is not in server_deployment.os_families", id)
	}
	// shortcut: only apt families are supported; add a package manager per family when a non-Debian server is needed.
	apt := []string{"env", "DEBIAN_FRONTEND=noninteractive", "apt-get"}
	oldKube := srv.Kubernetes
	srv.Kubernetes = oldKube || run.InstallKubernetes
	packages := append([]string{}, family["base"]...)
	if !srv.Kubernetes {
		packages = append(packages, family[web]...) // on kubernetes the web server is a pod, not a package
	}
	if len(packages) == 0 {
		return errors.New("no packages are configured for this operating system")
	}
	if err = h.run(append(apt, "update")...); err != nil {
		return errors.New("the package index could not be updated, see the log")
	}
	if err = h.run(append(append(apt, "install", "-y", "--no-install-recommends"), packages...)...); err != nil {
		return errors.New("packages could not be installed, see the log")
	}
	if err = h.run("systemctl", "enable", "--now", "docker"); err != nil {
		return errors.New("docker could not be started, see the log")
	}
	if run.InstallKubernetes {
		if err = s.installKubernetes(h); err != nil {
			return err
		}
	}
	old, oldCfg := srv.ActiveWeb, cfg
	if oldKube {
		oldCfg = rules.KubeConfig(cfg, old)
	}
	if srv.Kubernetes {
		cfg = rules.KubeConfig(cfg, web)
	}
	switch {
	case web == contracts.WebNone:
	case web == contracts.WebApache && !srv.Kubernetes:
		err = h.run("a2enmod", "proxy", "proxy_http", "headers", "ssl")
	case srv.Kubernetes || rules.Containerised(web):
		if err = h.run("mkdir", "-p", rules.ConfDir(cfg, web), cfg.CertDir); err == nil {
			err = h.run("docker", "pull", rules.Image(cfg, web))
		}
	}
	if err != nil {
		return fmt.Errorf("%s could not be prepared, see the log", web)
	}
	if web == contracts.WebNone {
		s.stopWeb(oldCfg, h, old, oldKube)
		_, _ = fmt.Fprint(log, "\nNo web server: redeploy applications to publish their ports.\n")
		return nil
	}
	if err = s.writeSites(ctx, cfg, h, srv, web); err != nil {
		return err
	}
	moved := old != web || oldKube != srv.Kubernetes
	if moved {
		s.stopWeb(oldCfg, h, old, oldKube)
	}
	if err = s.startWeb(cfg, h, web, srv.Kubernetes); err != nil {
		if moved {
			s.stopWeb(cfg, h, web, srv.Kubernetes)
			_ = s.startWeb(oldCfg, h, old, oldKube)
		}
		return fmt.Errorf("%s could not be started, see the log", web)
	}
	return nil
}

func (s *Service) installKubernetes(h shell) error {
	// Downloaded to a file first: a failed download piped into sh would pass silently.
	const script = `u=$0; v=$1; shift; f=$(mktemp) && curl -fsSL "$u" -o "$f" && INSTALL_K3S_VERSION="$v" sh "$f" "$@"; rc=$?; rm -f "$f"; exit $rc`
	if err := h.run(append([]string{"sh", "-c", script, s.cfg.K3sInstallURL, s.cfg.K3sVersion}, s.cfg.K3sInstallArgs...)...); err != nil {
		return errors.New("kubernetes could not be installed, see the log")
	}
	if err := h.run("systemctl", "is-active", "k3s"); err != nil {
		return errors.New("kubernetes is not running after installation, see the log")
	}
	return nil
}

// writeSites writes every live site for the new web server and validates before the old one stops.
func (s *Service) writeSites(ctx context.Context, cfg contracts.Config, h shell, srv contracts.Server, web string) error {
	sites, err := s.sites(ctx, srv, "", nil)
	if err != nil {
		return err
	}
	files := map[string]string{}
	if rules.SharedConfig(web) {
		files[rules.SitePath(cfg, web, "")] = rules.RenderShared(cfg, web, sites)
	}
	for _, site := range sites {
		if web == contracts.WebHAProxy && site.TLS {
			if err = h.run(rules.KeyLink(cfg, site.AppID)...); err != nil {
				return errors.New("a certificate key could not be linked, see the log")
			}
		}
		if !rules.SharedConfig(web) {
			files[rules.SitePath(cfg, web, site.AppID)] = rules.RenderSite(cfg, web, site)
		}
	}
	if srv.Kubernetes && web == contracts.WebApache {
		main, content := rules.ApacheMain(cfg)
		files[main] = content
	}
	file, script := rules.RenewHook(cfg)
	if err = h.run("mkdir", "-p", path.Dir(file)); err == nil {
		err = h.pipe(strings.NewReader(script), io.Discard, "tee", file)
	}
	if err == nil {
		err = h.run("chmod", "0755", file)
	}
	if err != nil {
		return errors.New("the renewal hook could not be written, see the log")
	}
	names := slices.Sorted(maps.Keys(files))
	for _, name := range names {
		if err = h.run("sh", "-c", backupScript, name); err == nil {
			err = h.pipe(strings.NewReader(files[name]), io.Discard, "tee", name)
		}
		if err != nil {
			break
		}
	}
	if argv, _, _ := rules.Commands(cfg, web, srv.Kubernetes); err == nil && argv != nil {
		err = h.run(argv...)
	}
	if err != nil {
		for _, name := range names {
			_ = h.run("sh", "-c", restoreScript, name)
		}
		return fmt.Errorf("%s rejected the configuration, see the log", web)
	}
	return nil
}

func (s *Service) stopWeb(cfg contracts.Config, h shell, web string, kube bool) {
	switch {
	case web == contracts.WebNone:
	case kube:
		_ = h.run(rules.KubeRemoveWeb(cfg, web)...)
	case rules.Containerised(web):
		_ = h.run("docker", "rm", "-f", rules.ContainerName(web))
	default:
		_ = h.run("systemctl", "disable", "--now", rules.ServiceName(web))
	}
}

func (s *Service) startWeb(cfg contracts.Config, h shell, web string, kube bool) error {
	if web == contracts.WebNone {
		return nil
	}
	if kube {
		if err := h.pipe(strings.NewReader(rules.KubeWebManifest(cfg, web)), h.log, rules.KubeApply()...); err != nil {
			return err
		}
		_, reload, _ := rules.Commands(cfg, web, true)
		return h.run(reload...)
	}
	if !rules.Containerised(web) {
		name := rules.ServiceName(web)
		if err := h.run("systemctl", "enable", name); err != nil {
			return err
		}
		if err := h.run("systemctl", "reload-or-restart", name); err != nil {
			return err
		}
		return h.run(rules.HealthCommand(web)...)
	}
	state, err := h.output("docker", "inspect", "-f", "{{.State.Running}} {{.Config.Image}}", rules.ContainerName(web))
	if err == nil && state == "true "+rules.Image(cfg, web) {
		if argv := rules.ReloadCommand(cfg, web); argv != nil {
			return h.run(argv...)
		}
		return nil
	}
	_ = h.run("docker", "rm", "-f", rules.ContainerName(web))
	if err = h.run(rules.ContainerRun(cfg, web)...); err != nil {
		return err
	}
	select {
	case <-h.ctx.Done():
		return h.ctx.Err()
	case <-time.After(seconds(s.cfg.StartupCheckSeconds)):
	}
	return h.run(rules.HealthCommand(web)...)
}
