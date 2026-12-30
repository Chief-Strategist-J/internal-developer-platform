/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER SETUP (V.3 role 09)

 1. Role:
    - Installs docker and the chosen web server over SSH, moves live sites to it and records each run with its log.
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
	"strings"
	"time"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/domain/rules"
	"internal-developer-platform/src/features/server-deployment/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *Service) webServerAllowed(web string) error {
	if err := rules.ValidWebServer(web); err != nil {
		return err
	}
	if web == contracts.WebTraefik && s.cfg.TraefikImage == "" {
		return sharedErrors.NewRuleViolationError("TRAEFIK_IMAGE_MISSING", "server_deployment.traefik_image is not set")
	}
	return nil
}

// UpdateServer records the chosen web server; a setup run switches the server to it.
func (s *Service) UpdateServer(ctx context.Context, a contracts.Actor, id string, req contracts.UpdateServerRequest) (contracts.Server, error) {
	if err := s.webServerAllowed(req.WebServer); err != nil {
		return contracts.Server{}, err
	}
	if _, err := s.store.Server(ctx, a.TenantID, id); err != nil {
		return contracts.Server{}, err
	}
	if err := s.store.SetWebServer(ctx, a.TenantID, id, req.WebServer, event(a, contracts.EventWebServerSet, contracts.AggregateServer, id)); err != nil {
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

func (s *Service) Setup(ctx context.Context, a contracts.Actor, serverID string) (contracts.SetupRun, error) {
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
	if err = s.webServerAllowed(srv.WebServer); err != nil {
		return contracts.SetupRun{}, err
	}
	id, err := contracts.NewID("setup_")
	if err != nil {
		return contracts.SetupRun{}, err
	}
	run := contracts.SetupRun{TenantID: a.TenantID, ID: id, ServerID: serverID, WebServer: srv.WebServer, Status: contracts.SetupRunning, CreatedAt: time.Now().UTC()}
	if err = s.store.InsertSetupRun(ctx, run, event(a, contracts.EventSetupRequested, contracts.AggregateServer, serverID)); err != nil {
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
		if err := s.setup(ctx, srv, run.WebServer, log); err != nil {
			_, _ = fmt.Fprintf(log, "\nFAILED: %s\n", err)
			run.Status, run.Failure, eventType = contracts.SetupFailed, err.Error(), contracts.EventSetupFailed
		}
		log.drain()
		if err := s.store.FinishSetupRun(base, run, event(a, eventType, contracts.AggregateServer, srv.ID)); err != nil {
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

func (s *Service) setup(ctx context.Context, srv contracts.Server, web string, log *logSink) error {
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
	packages := append(append([]string{}, family["base"]...), family[web]...)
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
	switch web {
	case contracts.WebApache:
		err = h.run("a2enmod", "proxy", "proxy_http", "headers", "ssl")
	case contracts.WebTraefik:
		if err = h.run("mkdir", "-p", s.cfg.TraefikConfDir, s.cfg.CertDir); err == nil {
			err = h.run("docker", "pull", s.cfg.TraefikImage)
		}
	}
	if err != nil {
		return fmt.Errorf("%s could not be prepared, see the log", web)
	}
	sites, err := s.store.LiveSites(ctx, srv.TenantID, srv.ID)
	if err != nil {
		return err
	}
	for _, l := range sites {
		content := rules.RenderSite(s.cfg, web, rules.Site{AppID: l.AppID, Hostname: l.Hostname, Upstream: l.HostPort, TLS: l.HasCert})
		if err = h.pipe(strings.NewReader(content), io.Discard, "tee", rules.SitePath(s.cfg, web, l.AppID)); err != nil {
			return errors.New("a site could not be written, see the log")
		}
	}
	if argv := rules.ValidateCommand(web); argv != nil {
		if err = h.run(argv...); err != nil {
			return fmt.Errorf("%s rejected the configuration, see the log", web)
		}
	}
	old := srv.ActiveWeb
	if old != web {
		s.stopWeb(h, old)
	}
	if err = s.startWeb(h, web); err != nil {
		if old != web {
			_ = s.startWeb(h, old)
		}
		return fmt.Errorf("%s could not be started, see the log", web)
	}
	return nil
}

func (s *Service) stopWeb(h shell, web string) {
	if web == contracts.WebTraefik {
		_ = h.run("docker", "rm", "-f", contracts.TraefikContainer)
		return
	}
	_ = h.run("systemctl", "disable", "--now", rules.ServiceName(web))
}

func (s *Service) startWeb(h shell, web string) error {
	if web != contracts.WebTraefik {
		name := rules.ServiceName(web)
		if err := h.run("systemctl", "enable", name); err != nil {
			return err
		}
		if err := h.run("systemctl", "reload-or-restart", name); err != nil {
			return err
		}
		return h.run(rules.HealthCommand(web)...)
	}
	state, err := h.output("docker", "inspect", "-f", "{{.State.Running}} {{.Config.Image}}", contracts.TraefikContainer)
	if err == nil && state == "true "+s.cfg.TraefikImage {
		return nil
	}
	_ = h.run("docker", "rm", "-f", contracts.TraefikContainer)
	return h.run(rules.TraefikRun(s.cfg)...)
}
