/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT RELEASE PIPELINE (V.3 role 09)

 1. Role:
    - Archive upload, docker build and run, nginx switch, promotion and live release log.
 2. Invariants:
    - The previous release keeps serving until the new container runs and nginx accepts the new site.
    - Git credentials never reach the server; only the commit archive is sent.
*/
package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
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
)

// logSink keeps the tail of command output; SSH writes stdout and stderr concurrently.
type logSink struct {
	mu    sync.Mutex
	buf   []byte
	max   int
	every time.Duration
	last  time.Time
	flush func(string)
}

func (l *logSink) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = append(l.buf, p...)
	if len(l.buf) > l.max {
		l.buf = l.buf[len(l.buf)-l.max:]
	}
	if l.flush != nil && time.Since(l.last) >= l.every {
		l.emit()
	}
	return len(p), nil
}

func (l *logSink) emit() {
	chunk := strings.ReplaceAll(strings.ToValidUTF8(string(l.buf), ""), "\x00", "")
	l.buf, l.last = l.buf[:0], time.Now()
	if chunk != "" {
		l.flush(chunk)
	}
}

func (l *logSink) drain() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.flush != nil {
		l.emit()
	}
}

func (l *logSink) take() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.ReplaceAll(strings.ToValidUTF8(string(l.buf), ""), "\x00", "")
}

type pipeline struct {
	s    *Service
	ctx  context.Context
	conn ports.Remote
	srv  contracts.Server
	app  contracts.App
	rel  contracts.Release
	log  *logSink
	// Set by runPod so a failed release can be undone.
	applied, existed bool
}

func (p *pipeline) step(title string) {
	_, _ = fmt.Fprintf(p.log, "\n==> %s\n", title)
	p.log.drain()
}

func (p *pipeline) run(stdin io.Reader, argv ...string) error {
	defer p.log.drain()
	return p.conn.Run(p.ctx, rules.Privileged(p.srv.User, argv...), stdin, p.log)
}

func (p *pipeline) output(argv ...string) (string, error) {
	var out bytes.Buffer
	err := p.conn.Run(p.ctx, rules.Privileged(p.srv.User, argv...), nil, &out)
	return strings.TrimSpace(out.String()), err
}

func (s *Service) start(ctx context.Context, a contracts.Actor, srv contracts.Server, app contracts.App, rel contracts.Release) {
	base := context.WithoutCancel(ctx)
	s.wg.Add(1)
	instrument.Launch(base, func(base context.Context) {
		defer s.wg.Done()
		ctx, cancel := context.WithTimeout(base, seconds(s.cfg.DeployTimeoutSeconds))
		defer cancel()
		defer context.AfterFunc(s.stop, cancel)()
		p := &pipeline{s: s, ctx: ctx, srv: srv, app: app, rel: rel, log: &logSink{max: s.cfg.MaxLogBytes, every: seconds(s.cfg.LogFlushSeconds)}}
		p.log.flush = func(chunk string) {
			if err := s.store.AppendLog(base, rel.TenantID, rel.ID, chunk, s.cfg.MaxLogBytes); err != nil {
				instrument.Log(base, observability.LogLevelWarn, "release log append failed", observability.String("error", err.Error()))
			}
		}
		err := p.deploy()
		if err == nil {
			return
		}
		p.step("FAILED: " + err.Error())
		p.rel.Failure = err.Error()
		if fErr := s.store.Fail(base, p.rel, event(a, contracts.EventDeployFailed, contracts.AggregateApp, rel.AppID).About(rel.ID)); fErr != nil {
			instrument.Log(base, observability.LogLevelError, "release failure could not be recorded", observability.String("error", fErr.Error()))
		}
	})
}

func (p *pipeline) deploy() (err error) {
	// Every deployment writes the chosen web server's configuration, so it has to be installed first.
	if p.srv.ActiveWeb == contracts.WebNone && p.srv.WebServer != contracts.WebNone {
		return errors.New("run the server setup first, it installs " + p.srv.WebServer)
	}
	p.step("Connecting to " + p.srv.Host)
	if p.conn, err = p.s.connect(p.ctx, p.srv); err != nil {
		return err
	}
	defer func() { _ = p.conn.Close() }()
	if !p.rel.Reuse {
		obtain := p.build
		switch {
		case p.rel.ImageRef != "":
			obtain = p.pull
		case p.rel.Source == contracts.SourceImage:
			obtain = p.send
		}
		if err = obtain(); err != nil {
			return err
		}
	}
	previous, hasPrevious, err := p.s.live(p.ctx, p.rel.TenantID, p.rel.AppID)
	if err != nil {
		return err
	}
	name := containerName(p.rel)
	promoted := false
	defer func() {
		if !promoted {
			p.discard(name)
		}
	}()
	start := p.runContainer
	p.rel.Runtime = runtimeOf(p.srv)
	if p.srv.Kubernetes {
		start = p.runPod
	}
	if err = start(name); err != nil {
		return err
	}
	unlock, err := p.s.store.LockSites(p.ctx, p.rel.TenantID, p.srv.ID)
	if err != nil {
		return err
	}
	defer unlock()
	if err = p.publish(previous, hasPrevious); err != nil {
		return err
	}
	a := contracts.Actor{TenantID: p.rel.TenantID, ID: contracts.FeatureName}
	if err = p.s.store.Promote(p.ctx, p.rel, event(a, contracts.EventDeploySucceeded, contracts.AggregateApp, p.rel.AppID).About(p.rel.ID)); err != nil {
		p.restoreSite(previous, hasPrevious)
		return err
	}
	promoted = true
	if hasPrevious {
		_ = p.run(nil, "docker", "rm", "-f", containerName(previous))
	}
	p.app.ServerHost, p.app.ActiveWeb, p.app.LivePort = p.srv.Host, p.srv.ActiveWeb, p.rel.HostPort
	p.step("Live at " + p.s.url(p.app))
	return nil
}

func (p *pipeline) build() error {
	p.step("Downloading commit " + p.rel.CommitSHA)
	archive, err := p.s.source.Archive(p.ctx, p.rel.TenantID, p.app.RepositoryID, p.rel.CommitSHA, p.s.cfg.MaxArchiveBytes)
	if err != nil {
		return errors.New("the repository archive could not be downloaded")
	}
	dir := path.Join(p.s.cfg.RemoteWorkDir, "idp-"+p.rel.ID)
	// The work directory belongs to the SSH user, so upload and cleanup run without sudo.
	plain := func(stdin io.Reader, argv ...string) error { return p.conn.Run(p.ctx, argv, stdin, p.log) }
	p.step("Uploading source")
	if err = plain(nil, "mkdir", "-m", "700", dir); err != nil {
		return errors.New("the work directory could not be created on the server")
	}
	defer func() { _ = plain(nil, "rm", "-rf", dir) }()
	if err = plain(bytes.NewReader(archive), "tar", "-xzf", "-", "--strip-components=1", "-C", dir); err != nil {
		return errors.New("the source could not be unpacked on the server")
	}
	p.step("Building image")
	if err = p.run(nil, "docker", "build", "-t", p.rel.Image, "-f", path.Join(dir, p.app.Dockerfile), dir); err != nil {
		return errors.New("docker build failed, see the log")
	}
	return nil
}

// pull fetches a ready image on the server itself; one already there is used when no registry has it.
func (p *pipeline) pull() error {
	p.step("Pulling image " + p.rel.ImageRef)
	if p.run(nil, "docker", "pull", p.rel.ImageRef) != nil && p.run(nil, "docker", "image", "inspect", "-f", "{{.Id}}", p.rel.ImageRef) != nil {
		return errors.New("the image could not be pulled and is not on the server")
	}
	if err := p.run(nil, "docker", "tag", p.rel.ImageRef, p.rel.Image); err != nil {
		return errors.New("the image could not be tagged on the server")
	}
	return nil
}

// runPod imports the image into k3s and applies the release; the pod argument of runContainer is unused here.
func (p *pipeline) runPod(string) error {
	cfg, err := p.s.effective(p.ctx, p.rel.TenantID)
	if err != nil {
		return err
	}
	exposed := p.srv.ActiveWeb == contracts.WebNone
	p.step("Importing the image into kubernetes")
	if err = p.run(nil, rules.ImportImage(p.rel.Image)...); err != nil {
		return errors.New("the image could not be imported into kubernetes, see the log")
	}
	found, err := p.output(rules.KubeExists(cfg, p.app.ID)...)
	if err != nil {
		return errors.New("kubernetes could not be queried")
	}
	p.existed, p.applied = found != "", true
	p.step("Applying the kubernetes deployment")
	manifest := rules.KubeAppManifest(cfg, p.app.ID, p.rel.Image, p.rel.ID, p.app.ContainerPort, exposed)
	if err = p.run(strings.NewReader(manifest), rules.KubeApply()...); err != nil {
		return errors.New("kubernetes rejected the deployment, see the log")
	}
	if err = p.run(nil, rules.KubeRolloutStatus(cfg, rules.KubeName(p.app.ID))...); err != nil {
		_ = p.run(nil, rules.KubeLogs(cfg, p.app.ID, p.s.cfg.RuntimeLogLines)...)
		return errors.New("the pod did not become ready, see the log")
	}
	address, err := p.output(rules.KubeAddress(cfg, p.app.ID, exposed)...)
	if err != nil {
		return errors.New("the port was not published, another service may hold it")
	}
	if exposed {
		p.rel.HostPort = p.app.ContainerPort
		return nil
	}
	if p.rel.HostPort, err = strconv.Atoi(address); err != nil {
		return errors.New("kubernetes did not report a node port")
	}
	return nil
}

func (p *pipeline) runContainer(name string) error {
	p.step("Starting container")
	port := strconv.Itoa(p.app.ContainerPort)
	publish := "127.0.0.1::" + port
	if p.srv.ActiveWeb == contracts.WebNone {
		publish = port // no proxy in front: publish on every interface
	}
	if err := p.run(nil, "docker", "run", "-d", "--name", name, "--label", appLabel(p.app.ID), "--restart", "unless-stopped", "-p", publish, p.rel.Image); err != nil {
		return errors.New("docker run failed, see the log")
	}
	select {
	case <-p.ctx.Done():
		return p.ctx.Err()
	case <-time.After(seconds(p.s.cfg.StartupCheckSeconds)):
	}
	state, err := p.output("docker", "inspect", "-f", "{{.State.Running}} {{.RestartCount}}", name)
	if err != nil || state != "true 0" {
		_ = p.run(nil, "docker", "logs", "--tail", strconv.Itoa(p.s.cfg.RuntimeLogLines), name)
		return errors.New("the container stopped or restarted right after start, see the log")
	}
	mapping, err := p.output("docker", "port", name, port+"/tcp")
	if err != nil {
		return errors.New("the published port could not be read")
	}
	p.rel.HostPort, err = rules.PublishedPort(mapping)
	return err
}

// send streams the image the platform built and checks the server holds the same one.
func (p *pipeline) send() error {
	tag, err := p.s.builtImage(p.ctx, p.rel.TenantID, p.rel.RunID)
	if err != nil {
		return err
	}
	want, err := p.s.images.Digest(p.ctx, tag)
	if err != nil {
		return errors.New("the built image is no longer on the build host")
	}
	p.step("Sending image " + tag)
	stream, err := p.s.images.Save(p.ctx, tag)
	if err != nil {
		return errors.New("the built image could not be read")
	}
	loadErr := p.run(stream, "docker", "load")
	saveErr := stream.Close()
	if loadErr != nil || saveErr != nil {
		return errors.New("the image could not be sent to the server, see the log")
	}
	got, err := p.output("docker", "image", "inspect", "-f", "{{.Id}}", tag)
	if err != nil || got != want {
		return errors.New("the digest on the server differs from the local build")
	}
	p.step("Digest verified " + got)
	if err = p.run(nil, "docker", "tag", tag, p.rel.Image); err != nil {
		return errors.New("the image could not be tagged on the server")
	}
	_ = p.run(nil, "docker", "rmi", tag)
	return nil
}

func (p *pipeline) writeSite(port int) error {
	defer p.log.drain()
	return p.s.writeSite(p.ctx, p.conn, p.srv, p.srv.ActiveWeb, rules.Site{AppID: p.app.ID, Hostname: p.app.Hostname, Upstream: port, TLS: p.app.CertExpiresAt != nil}, p.log)
}

func (p *pipeline) restoreSite(previous contracts.Release, hasPrevious bool) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(p.ctx), seconds(p.s.cfg.CommandTimeoutSeconds))
	defer cancel()
	restore := *p
	restore.ctx = ctx
	if hasPrevious {
		_ = restore.writeSite(previous.HostPort)
		return
	}
	_ = p.s.removeSite(ctx, p.conn, p.srv, p.app.ID, p.log)
}

func (p *pipeline) publish(previous contracts.Release, hasPrevious bool) error {
	p.step("Configuring " + p.srv.ActiveWeb)
	// A certificate may have been issued while the image was built.
	app, err := p.s.store.App(p.ctx, p.rel.TenantID, p.rel.AppID)
	if err != nil {
		return err
	}
	p.app.CertExpiresAt = app.CertExpiresAt
	srv, err := p.s.store.Server(p.ctx, p.rel.TenantID, p.srv.ID)
	if err != nil {
		return err
	}
	// The container was published for the old web server.
	if (srv.ActiveWeb == contracts.WebNone) != (p.srv.ActiveWeb == contracts.WebNone) || srv.Kubernetes != p.srv.Kubernetes {
		return errors.New("the web server changed during the deployment, deploy again")
	}
	p.srv = srv
	if err := p.writeSite(p.rel.HostPort); err != nil {
		p.restoreSite(previous, hasPrevious)
		return errors.New(p.srv.ActiveWeb + " rejected the site, see the log")
	}
	return nil
}

func (p *pipeline) discard(name string) {
	if p.conn == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(p.ctx), seconds(p.s.cfg.CommandTimeoutSeconds))
	defer cancel()
	argv := []string{"docker", "rm", "-f", name}
	if p.srv.Kubernetes {
		if !p.applied {
			return
		}
		argv = rules.KubeRemove(p.s.cfg, p.app.ID)
		if p.existed {
			argv = rules.KubeUndo(p.s.cfg, p.app.ID)
		}
	}
	_ = p.conn.Run(ctx, rules.Privileged(p.srv.User, argv...), nil, io.Discard)
}
