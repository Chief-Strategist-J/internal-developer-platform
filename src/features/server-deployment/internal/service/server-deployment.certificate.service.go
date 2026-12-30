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

func (s *Service) certificateSettings() error {
	var missing []string
	for name, unset := range map[string]bool{
		"acme_directory_url": s.cfg.ACMEDirectoryURL == "", "acme_email": s.cfg.ACMEEmail == "",
		"acme_http_port": s.cfg.ACMEHTTPPort <= 0, "https_listen_port": s.cfg.HTTPSListenPort <= 0,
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

func (s *Service) certificate(app contracts.App) contracts.Certificate {
	window := time.Duration(s.cfg.CertAlertWindowDays) * 24 * time.Hour
	return contracts.Certificate{AppID: app.ID, State: rules.CertState(app.CertExpiresAt, app.CertError, window, time.Now()), ExpiresAt: app.CertExpiresAt, Error: app.CertError}
}

func (s *Service) readExpiry(ctx context.Context, conn ports.Remote, srv contracts.Server, appID string) (time.Time, error) {
	out := &logSink{max: s.cfg.MaxLogBytes}
	if err := conn.Run(ctx, rules.Privileged(srv.User, "openssl", "x509", "-enddate", "-noout", "-in", rules.CertPath(s.cfg, appID)), nil, out); err != nil {
		return time.Time{}, err
	}
	return rules.NotAfter(out.take())
}

// Certificate returns the stored state, refreshed from the server because certbot renews there.
func (s *Service) Certificate(ctx context.Context, tenantID, appID string) (contracts.Certificate, error) {
	ctx, cancel := context.WithTimeout(ctx, seconds(s.cfg.CommandTimeoutSeconds))
	defer cancel()
	app, err := s.store.App(ctx, tenantID, appID)
	if err != nil || app.CertExpiresAt == nil {
		return s.certificate(app), err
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
	return s.certificate(app), nil
}

func (s *Service) IssueCertificate(ctx context.Context, a contracts.Actor, appID string) (contracts.Certificate, error) {
	none := contracts.Certificate{}
	if err := s.certificateSettings(); err != nil {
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
	if err = s.notInSetup(ctx, a.TenantID, srv.ID); err != nil {
		return none, err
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
		err = conn.Run(ctx, rules.Privileged(srv.User, "certbot", "certonly", "--standalone", "--non-interactive", "--agree-tos",
			"-m", s.cfg.ACMEEmail, "--server", s.cfg.ACMEDirectoryURL, "--http-01-address", "127.0.0.1",
			"--http-01-port", strconv.Itoa(s.cfg.ACMEHTTPPort), "--keep-until-expiring", "--cert-name", rules.CertName(appID),
			"-d", app.Hostname, "--deploy-hook", rules.DeployHook(s.cfg, appID)), nil, out)
	}
	if err == nil {
		expires, err = s.readExpiry(ctx, conn, srv, appID)
	}
	if err == nil {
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
		return none, sharedErrors.NewDownstreamUnavailableError("the certificate could not be issued: " + app.CertError)
	}
	app.CertExpiresAt, app.CertError = &expires, ""
	if err = s.store.SetCertificate(record, a.TenantID, appID, &expires, ""); err != nil {
		return none, err
	}
	return s.certificate(app), nil
}
