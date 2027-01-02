/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DISCOVERY (V.3 role 09)

 1. Role:
    - Runs the read-only probes over SSH as a job and serves what the latest job found.
 2. Invariants:
    - One probe failing never fails the job; a server that cannot be reached does.
*/
package service

import (
	"bytes"
	"context"
	"sync"
	"time"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/domain/rules"
	"internal-developer-platform/src/features/server-deployment/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

// capped keeps the first max bytes of a probe; ssh writes stdout and stderr concurrently.
type capped struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	max       int
	truncated bool
}

func (c *capped) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	keep := min(len(p), c.max-c.buf.Len())
	c.truncated = c.truncated || keep < len(p)
	c.buf.Write(p[:keep])
	return len(p), nil
}

func (s *Service) Server(ctx context.Context, tenantID, id string) (contracts.Server, error) {
	return s.store.Server(ctx, tenantID, id)
}

// ValidateDiscovery runs the checks of Discover and changes nothing (AG-05).
func (s *Service) ValidateDiscovery(ctx context.Context, tenantID, serverID string) (contracts.Server, error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return contracts.Server{}, err
	}
	srv, err := s.store.Server(ctx, tenantID, serverID)
	if err != nil {
		return contracts.Server{}, err
	}
	if !srv.Trusted {
		return contracts.Server{}, sharedErrors.NewConflictError("confirm the server fingerprint first")
	}
	jobs, err := s.store.Discoveries(ctx, tenantID, serverID, "", 1)
	if err != nil {
		return contracts.Server{}, err
	}
	if len(jobs) > 0 && jobs[0].Status == contracts.DiscoveryRunning {
		return contracts.Server{}, sharedErrors.NewConflictError("a discovery of this server is already running")
	}
	return srv, nil
}

func (s *Service) Discover(ctx context.Context, a contracts.Actor, serverID string) (contracts.DiscoveryJob, error) {
	srv, err := s.ValidateDiscovery(ctx, a.TenantID, serverID)
	if err != nil {
		return contracts.DiscoveryJob{}, err
	}
	id, err := contracts.NewID(contracts.DiscoveryIDPrefix)
	if err != nil {
		return contracts.DiscoveryJob{}, err
	}
	job := contracts.DiscoveryJob{TenantID: a.TenantID, ID: id, ServerID: serverID, Status: contracts.DiscoveryRunning, CreatedAt: time.Now().UTC()}
	if err = s.store.InsertDiscovery(ctx, job, event(a, contracts.EventDiscoveryRequested, contracts.AggregateServer, serverID).About(job.ID)); err != nil {
		return contracts.DiscoveryJob{}, err
	}
	s.startDiscovery(ctx, a, srv, job)
	return job, nil
}

func (s *Service) startDiscovery(ctx context.Context, a contracts.Actor, srv contracts.Server, job contracts.DiscoveryJob) {
	base := context.WithoutCancel(ctx)
	s.wg.Add(1)
	instrument.Launch(base, func(base context.Context) {
		defer s.wg.Done()
		ctx, cancel := context.WithTimeout(base, seconds(s.cfg.DeployTimeoutSeconds))
		defer cancel()
		defer context.AfterFunc(s.stop, cancel)()
		eventType := contracts.EventDiscoverySucceeded
		job.Status = contracts.DiscoverySucceeded
		sections, err := s.probe(ctx, srv)
		job.Sections = sections
		if err != nil {
			instrument.Log(base, observability.LogLevelWarn, "discovery failed", observability.String("error", err.Error()))
			job.Status, job.Failure, eventType = contracts.DiscoveryFailed, contracts.DiscoveryUnreachable, contracts.EventDiscoveryFailed
			if ctx.Err() != nil {
				job.Failure = contracts.DiscoveryTimedOut
			}
		}
		if err := s.store.FinishDiscovery(base, job, event(a, eventType, contracts.AggregateServer, srv.ID).About(job.ID)); err != nil {
			instrument.Log(base, observability.LogLevelError, "discovery outcome could not be recorded", observability.String("error", err.Error()))
		}
	})
}

func (s *Service) probe(ctx context.Context, srv contracts.Server) ([]contracts.DiscoverySection, error) {
	sections := []contracts.DiscoverySection{}
	var conn ports.Remote
	defer func() {
		if conn != nil {
			_ = conn.Close()
		}
	}()
	probes := rules.Probes()
	for _, p := range probes {
		if conn == nil {
			c, err := s.connect(ctx, srv)
			if err != nil {
				return sections, err
			}
			conn = c
		}
		out := &capped{max: s.cfg.MaxLogBytes / len(probes)}
		probeCtx, cancel := context.WithTimeout(ctx, seconds(s.cfg.CommandTimeoutSeconds))
		err := conn.Run(probeCtx, p.Argv, nil, out)
		// A timed out command closes the connection, so the next probe dials again.
		if probeCtx.Err() != nil {
			_ = conn.Close()
			conn = nil
		}
		cancel()
		if ctx.Err() != nil {
			return sections, ctx.Err()
		}
		section := contracts.DiscoverySection{Name: p.Section, State: rules.SectionState(out.buf.String(), err), Items: []any{}, Truncated: out.truncated}
		if section.State == contracts.SectionRead {
			section.Items = rules.SectionItems(out.buf.String())
		}
		sections = append(sections, section)
	}
	return sections, nil
}

func (s *Service) Discoveries(ctx context.Context, tenantID, serverID, after string, limit int) ([]contracts.DiscoveryJob, error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return nil, err
	}
	if _, err := s.store.Server(ctx, tenantID, serverID); err != nil {
		return nil, err
	}
	return s.store.Discoveries(ctx, tenantID, serverID, after, limit)
}

func (s *Service) Discovery(ctx context.Context, tenantID, serverID, id string) (contracts.DiscoveryJob, error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return contracts.DiscoveryJob{}, err
	}
	return s.store.Discovery(ctx, tenantID, serverID, id)
}

func (s *Service) Inventory(ctx context.Context, tenantID, serverID string) (contracts.Inventory, error) {
	job, err := s.store.LatestDiscovery(ctx, tenantID, serverID)
	if err != nil {
		return contracts.Inventory{}, err
	}
	inv := contracts.Inventory{JobID: job.ID, DiscoveredAt: job.CreatedAt, Sections: []contracts.SectionSummary{}}
	for _, sec := range job.Sections {
		inv.Sections = append(inv.Sections, rules.Summary(sec))
	}
	return inv, nil
}

func (s *Service) InventorySection(ctx context.Context, tenantID, serverID, name string) (contracts.DiscoverySection, error) {
	if !rules.KnownSection(name) {
		return contracts.DiscoverySection{}, sharedErrors.NewNotFoundError("unknown inventory section")
	}
	job, err := s.store.LatestDiscovery(ctx, tenantID, serverID)
	if err != nil {
		return contracts.DiscoverySection{}, err
	}
	for _, sec := range job.Sections {
		if sec.Name == name {
			return sec, nil
		}
	}
	return contracts.DiscoverySection{}, sharedErrors.NewNotFoundError("run a discovery to read this section")
}

func (s *Service) Runtimes(ctx context.Context, tenantID, serverID string) ([]contracts.SectionSummary, error) {
	job, err := s.store.LatestDiscovery(ctx, tenantID, serverID)
	if err != nil {
		return nil, err
	}
	return rules.Runtimes(job.Sections), nil
}

// DiscoveryReport summarises the sections of a succeeded job that keep accepts.
func (s *Service) DiscoveryReport(ctx context.Context, tenantID, serverID, id string, keep func(contracts.DiscoverySection) bool) ([]contracts.SectionSummary, error) {
	job, err := s.Discovery(ctx, tenantID, serverID, id)
	if err != nil {
		return nil, err
	}
	if job.Status != contracts.DiscoverySucceeded {
		return nil, sharedErrors.NewConflictError("the discovery has no results")
	}
	out := []contracts.SectionSummary{}
	for _, sec := range job.Sections {
		if keep(sec) {
			out = append(out, rules.Summary(sec))
		}
	}
	return out, nil
}

func (s *Service) RetryDiscovery(ctx context.Context, a contracts.Actor, serverID, id string) (contracts.DiscoveryJob, error) {
	job, err := s.Discovery(ctx, a.TenantID, serverID, id)
	if err != nil {
		return contracts.DiscoveryJob{}, err
	}
	if job.Status != contracts.DiscoveryFailed && job.Status != contracts.DiscoveryCancelled {
		return contracts.DiscoveryJob{}, sharedErrors.NewConflictError("only a failed or cancelled discovery can be retried")
	}
	return s.Discover(ctx, a, serverID)
}

// CancelDiscovery closes the job; its result is then discarded.
// shortcut: the read-only probes run to their own timeout, signal the running replica if that load matters.
func (s *Service) CancelDiscovery(ctx context.Context, a contracts.Actor, serverID, id string) (contracts.DiscoveryJob, error) {
	job, err := s.Discovery(ctx, a.TenantID, serverID, id)
	if err != nil {
		return contracts.DiscoveryJob{}, err
	}
	job.Status, job.Sections = contracts.DiscoveryCancelled, []contracts.DiscoverySection{}
	if err = s.store.FinishDiscovery(ctx, job, event(a, contracts.EventDiscoveryCancelled, contracts.AggregateServer, serverID).About(job.ID)); err != nil {
		return contracts.DiscoveryJob{}, err
	}
	return job, nil
}
