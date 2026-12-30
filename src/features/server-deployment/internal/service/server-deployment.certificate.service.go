/*
ALGORITHM & ARCHITECTURE BLUEPRINT: HTTPS CERTIFICATES (V.3 role 09)

 1. Role:
    - Issues and renews one certificate per application with certbot on the server and switches the site to HTTPS.
 2. Invariants:
    - Issuance starts only when the hostname resolves to the server; HTTP keeps serving when it fails.
    - certbot's own timer renews; the expiry is read back from the server.
*/
package service

import (
	"context"
	"io"
	"path"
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

func certificateSettings(cfg contracts.Config) error {
	var missing []string
	for name, unset := range map[string]bool{
		"acme_directory_url": cfg.ACMEDirectoryURL == "",
		"acme_http_port":     cfg.ACMEHTTPPort <= 0, "https_listen_port": cfg.HTTPSListenPort <= 0,
	} {
		if unset {
			missing = append(missing, "server_deployment."+name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	slices.Sort(missing)
	return sharedErrors.NewRuleViolationError("CERTIFICATE_SETTINGS_MISSING", "set "+strings.Join(missing, ", "))
}

// pointsAt reports whether the name resolves to one of the server's addresses.
func (s *Service) pointsAt(ctx context.Context, name, server string) bool {
	got, err := s.ssh.Resolve(ctx, name)
	if err != nil {
		return false
	}
	want, err := s.ssh.Resolve(ctx, server)
	return err == nil && slices.ContainsFunc(got, func(ip string) bool { return slices.Contains(want, ip) })
}

func certificate(cfg contracts.Config, app contracts.App) contracts.Certificate {
	window := time.Duration(cfg.CertAlertWindowDays) * 24 * time.Hour
	return contracts.Certificate{AppID: app.ID, State: rules.CertState(app.CertExpiresAt, app.CertError, window, time.Now()), ExpiresAt: app.CertExpiresAt, Error: app.CertError}
}

func (s *Service) readExpiry(ctx context.Context, conn ports.Remote, srv contracts.Server, appID string) (time.Time, error) {
	out := &logSink{max: s.cfg.MaxLogBytes}
	if err := conn.Run(ctx, rules.Privileged(srv.User, "openssl", "x509", "-enddate", "-noout", "-in", rules.CertPath(s.cfg, appID)), nil, out); err != nil {
		return time.Time{}, err
	}
	return rules.NotAfter(out.take())
}

// installRenewHook writes the reload hook certbot runs after every renewal.
func installRenewHook(ctx context.Context, conn ports.Remote, srv contracts.Server, cfg contracts.Config, out io.Writer) error {
	file, script := rules.RenewHook(cfg)
	if err := conn.Run(ctx, rules.Privileged(srv.User, "mkdir", "-p", path.Dir(file)), nil, out); err != nil {
		return err
	}
	if err := conn.Run(ctx, rules.Privileged(srv.User, "tee", file), strings.NewReader(script), io.Discard); err != nil {
		return err
	}
	return conn.Run(ctx, rules.Privileged(srv.User, "chmod", "0755", file), nil, out)
}

// Certificate returns the stored state, refreshed from the server because certbot renews there.
func (s *Service) Certificate(ctx context.Context, tenantID, appID string) (contracts.Certificate, error) {
	ctx, cancel := context.WithTimeout(ctx, seconds(s.cfg.CommandTimeoutSeconds))
	defer cancel()
	cfg, err := s.effective(ctx, tenantID)
	if err != nil {
		return contracts.Certificate{}, err
	}
	app, err := s.store.App(ctx, tenantID, appID)
	if err != nil || app.CertExpiresAt == nil {
		return certificate(cfg, app), err
	}
	srv, err := s.store.Server(ctx, tenantID, app.ServerID)
	if err != nil {
		return contracts.Certificate{}, err
	}
	conn, err := s.connect(ctx, srv)
	if err == nil {
		defer func() { _ = conn.Close() }()
		var expires time.Time
		if expires, err = s.readExpiry(ctx, conn, srv, appID); err == nil && !expires.Equal(*app.CertExpiresAt) {
			app.CertExpiresAt = &expires
			err = s.store.SetCertificate(ctx, tenantID, appID, &expires, app.CertError)
		}
	}
	if err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, "certificate expiry could not be refreshed", observability.String("error", err.Error()))
	}
	return certificate(cfg, app), nil
}

func (s *Service) IssueCertificate(ctx context.Context, a contracts.Actor, appID string) (contracts.Certificate, error) {
	none := contracts.Certificate{}
	cfg, err := s.effective(ctx, a.TenantID)
	if err == nil {
		err = certificateSettings(cfg)
	}
	if err != nil {
		return none, err
	}
	ctx, cancel := context.WithTimeout(ctx, seconds(s.cfg.CommandTimeoutSeconds))
	defer cancel()
	app, err := s.App(ctx, a.TenantID, appID)
	if err != nil {
		return none, err
	}
	rel, live, err := s.live(ctx, a.TenantID, appID)
	if err != nil {
		return none, err
	}
	if !live || app.Status == contracts.StatusDeploying {
		return none, sharedErrors.NewConflictError("the application needs a live release and no running deployment")
	}
	srv, err := s.store.Server(ctx, a.TenantID, app.ServerID)
	if err != nil {
		return none, err
	}
	unlock, err := s.store.LockSites(ctx, a.TenantID, srv.ID)
	if err != nil {
		return none, err
	}
	defer unlock()
	if err = s.notInSetup(ctx, a.TenantID, srv.ID); err != nil {
		return none, err
	}
	if srv.ActiveWeb == contracts.WebNone {
		return none, sharedErrors.NewRuleViolationError("WEB_SERVER_REQUIRED", "set up a web server on this server first")
	}
	if rules.RecordType(app.Hostname) != "CNAME" || !s.pointsAt(ctx, app.Hostname, srv.Host) {
		return none, sharedErrors.NewRuleViolationError("HOSTNAME_NOT_POINTED", "the hostname must be a DNS name that resolves to "+srv.Host)
	}
	if err = s.store.Audit(ctx, a.TenantID, event(a, contracts.EventCertRequested, contracts.AggregateApp, appID)); err != nil {
		return none, err
	}
	conn, err := s.connect(ctx, srv)
	if err != nil {
		return none, err
	}
	defer func() { _ = conn.Close() }()
	out := &logSink{max: s.cfg.MaxLogBytes}
	site := rules.Site{AppID: appID, Hostname: app.Hostname, Upstream: rel.HostPort, TLS: app.CertExpiresAt != nil}
	var expires time.Time
	err = s.writeSite(ctx, conn, srv, srv.ActiveWeb, site, out)
	if err == nil {
		err = installRenewHook(ctx, conn, srv, cfg, out)
	}
	if err == nil {
		account := []string{"--register-unsafely-without-email"}
		if cfg.ACMEEmail != "" {
			account = []string{"-m", cfg.ACMEEmail}
		}
		err = conn.Run(ctx, rules.Privileged(srv.User, append([]string{"certbot", "certonly", "--standalone", "--non-interactive", "--agree-tos",
			"--server", cfg.ACMEDirectoryURL, "--http-01-address", "127.0.0.1",
			"--http-01-port", strconv.Itoa(cfg.ACMEHTTPPort), "--keep-until-expiring", "--cert-name", rules.CertName(appID),
			"-d", app.Hostname}, account...)...), nil, out)
	}
	if err == nil {
		expires, err = s.readExpiry(ctx, conn, srv, appID)
	}
	if err == nil {
		// A deployment may have replaced the container while certbot ran.
		if current, ok, lErr := s.live(ctx, a.TenantID, appID); lErr == nil && ok {
			site.Upstream = current.HostPort
		}
		site.TLS = true
		err = s.writeSite(ctx, conn, srv, srv.ActiveWeb, site, out)
		if err != nil {
			site.TLS = app.CertExpiresAt != nil
			_ = s.writeSite(ctx, conn, srv, srv.ActiveWeb, site, out)
		}
	}
	record := context.WithoutCancel(ctx)
	if err != nil {
		app.CertError = out.take()
		if app.CertError == "" {
			app.CertError = err.Error()
		}
		if sErr := s.store.SetCertificate(record, a.TenantID, appID, app.CertExpiresAt, app.CertError); sErr != nil {
			return none, sErr
		}
		return none, sharedErrors.NewDownstreamUnavailableError("the certificate could not be issued; read the certificate state for the log")
	}
	app.CertExpiresAt, app.CertError = &expires, ""
	if err = s.store.SetCertificate(record, a.TenantID, appID, &expires, ""); err != nil {
		return none, err
	}
	return certificate(cfg, app), nil
}
