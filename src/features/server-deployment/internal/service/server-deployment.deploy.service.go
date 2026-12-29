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
	return strings.ToValidUTF8(string(l.buf), "")
}

type pipeline struct {
	s    *Service
	ctx  context.Context
	conn ports.Remote
	srv  contracts.Server
	app  contracts.App
	rel  contracts.Release
	log  *logSink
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
		if fErr := s.store.Fail(base, p.rel, event(a, contracts.EventDeployFailed, contracts.AggregateApp, rel.AppID)); fErr != nil {
			instrument.Log(base, observability.LogLevelError, "release failure could not be recorded", observability.String("error", fErr.Error()))
		}
	})
}

func (p *pipeline) deploy() (err error) {
	p.step("Connecting to " + p.srv.Host)
	if p.conn, err = p.s.connect(p.ctx, p.srv); err != nil {
		return err
	}
	defer func() { _ = p.conn.Close() }()
	if !p.rel.Reuse {
		if err = p.build(); err != nil {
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
	if err = p.runContainer(name); err != nil {
		return err
	}
	if err = p.publish(previous, hasPrevious); err != nil {
		return err
	}
	a := contracts.Actor{TenantID: p.rel.TenantID, ID: contracts.FeatureName}
	if err = p.s.store.Promote(p.ctx, p.rel, event(a, contracts.EventDeploySucceeded, contracts.AggregateApp, p.rel.AppID)); err != nil {
		p.restoreSite(previous, hasPrevious)
		return err
	}
	promoted = true
	if hasPrevious {
		_ = p.run(nil, "docker", "rm", "-f", containerName(previous))
	}
	p.step("Live at " + rules.URL(p.app.Hostname, p.s.cfg.NginxListenPort))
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

func (p *pipeline) runContainer(name string) error {
	p.step("Starting container")
	port := strconv.Itoa(p.app.ContainerPort)
	if err := p.run(nil, "docker", "run", "-d", "--name", name, "--label", appLabel(p.app.ID), "--restart", "unless-stopped", "-p", "127.0.0.1::"+port, p.rel.Image); err != nil {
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

func (p *pipeline) writeSite(port int) error {
	site := rules.NginxSite(p.app.Hostname, p.s.cfg.NginxListenPort, port)
	if err := p.conn.Run(p.ctx, rules.Privileged(p.srv.User, "tee", p.s.confPath(p.app.ID)), strings.NewReader(site), io.Discard); err != nil {
		return err
	}
	if err := p.run(nil, "nginx", "-t"); err != nil {
		return err
	}
	return p.run(nil, "nginx", "-s", "reload")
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
	_ = restore.run(nil, "rm", "-f", p.s.confPath(p.app.ID))
	_ = restore.run(nil, "nginx", "-s", "reload")
}

func (p *pipeline) publish(previous contracts.Release, hasPrevious bool) error {
	p.step("Configuring nginx")
	if err := p.writeSite(p.rel.HostPort); err != nil {
		p.restoreSite(previous, hasPrevious)
		return errors.New("nginx rejected the site, see the log")
	}
	return nil
}

func (p *pipeline) discard(name string) {
	if p.conn == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(p.ctx), seconds(p.s.cfg.CommandTimeoutSeconds))
	defer cancel()
	_ = p.conn.Run(ctx, rules.Privileged(p.srv.User, "docker", "rm", "-f", name), nil, io.Discard)
}
