/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER LOG COPY (V.3 role 06)

 1. Role:
    - Copies new log lines over SSH with read-only commands, drops lines older than the retention, and searches the copy.
*/
package service

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	sharedErrors "internal-developer-platform/src/shared/errors"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/domain/rules"
	"internal-developer-platform/src/features/server-deployment/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *Service) Logs(ctx context.Context, tenantID, serverID, source, text, cursor string) (contracts.LogPage, error) {
	var before int64
	if cursor != "" {
		n, err := strconv.ParseInt(cursor, 10, 64)
		if err != nil || n <= 0 {
			return contracts.LogPage{}, sharedErrors.NewValidationError("cursor is not valid").AtQuery("cursor")
		}
		before = n
	}
	if _, err := s.store.Server(ctx, tenantID, serverID); err != nil {
		return contracts.LogPage{}, err
	}
	cfg, err := s.effective(ctx, tenantID)
	if err != nil {
		return contracts.LogPage{}, err
	}
	since := time.Now().UTC().Add(-time.Duration(cfg.LogRetentionHours) * time.Hour)
	items, err := s.store.Logs(ctx, tenantID, serverID, contracts.LogQuery{Since: since, Source: source, Text: text, Before: before, Limit: s.cfg.MaxListLimit + 1})
	if err != nil {
		return contracts.LogPage{}, err
	}
	last, err := s.store.LastLogTimes(ctx, tenantID, serverID)
	if err != nil {
		return contracts.LogPage{}, err
	}
	sources := []string{}
	for stream := range last {
		sources = append(sources, stream.Source)
	}
	slices.Sort(sources)
	out := contracts.LogPage{Items: items, Sources: slices.Compact(sources)}
	if len(items) > s.cfg.MaxListLimit {
		out.Items = items[:s.cfg.MaxListLimit]
		out.NextCursor = strconv.FormatInt(out.Items[len(out.Items)-1].ID, 10)
	}
	return out, nil
}

// LogSummary counts the kept log copy per source and hour and groups its error lines.
func (s *Service) LogSummary(ctx context.Context, tenantID, serverID string) (contracts.LogSummary, error) {
	if _, err := s.store.Server(ctx, tenantID, serverID); err != nil {
		return contracts.LogSummary{}, err
	}
	cfg, err := s.effective(ctx, tenantID)
	if err != nil {
		return contracts.LogSummary{}, err
	}
	now := time.Now().UTC()
	since := now.Add(-time.Duration(cfg.LogRetentionHours) * time.Hour)
	hours, err := s.store.LogHours(ctx, tenantID, serverID, since)
	if err != nil {
		return contracts.LogSummary{}, err
	}
	top, err := s.store.LogErrors(ctx, tenantID, serverID, contracts.LogSummaryQuery{Since: since, Limit: s.cfg.MaxListLimit})
	if err != nil {
		return contracts.LogSummary{}, err
	}
	out := contracts.LogSummary{Since: since.Truncate(time.Hour), Sources: rules.LogActivities(hours, since, now), TopErrors: top}
	if len(top) > 0 {
		out.ErrorGroups = top[0].Groups
	}
	return out, nil
}

// CollectLogs is one pass over every server: expired lines are dropped, then new ones are copied where the user asked.
// The servers of one page (max_list_limit) are read at the same time.
func (s *Service) CollectLogs(ctx context.Context) error {
	after := ""
	for {
		servers, err := s.store.LogServers(ctx, after, s.cfg.MaxListLimit)
		if err != nil {
			return err
		}
		var page sync.WaitGroup
		for _, k := range servers {
			page.Add(1)
			instrument.Launch(ctx, func(ctx context.Context) {
				defer page.Done()
				if err := s.collectServer(ctx, k.TenantID, k.ID); err != nil {
					instrument.Log(ctx, observability.LogLevelWarn, "server logs were not copied", observability.String("serverId", k.ID), observability.String("error", err.Error()))
				}
			})
			after = k.TenantID + "/" + k.ID
		}
		page.Wait()
		if len(servers) < s.cfg.MaxListLimit || ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

func (s *Service) collectServer(ctx context.Context, tenantID, serverID string) error {
	cfg, err := s.effective(ctx, tenantID)
	if err != nil {
		return err
	}
	cutoff := time.Now().UTC().Add(-time.Duration(cfg.LogRetentionHours) * time.Hour)
	if err = s.store.PurgeLogs(ctx, tenantID, serverID, cutoff); err != nil {
		return err
	}
	srv, err := s.store.Server(ctx, tenantID, serverID)
	if err != nil || !srv.CollectLogs || !srv.Trusted {
		return err
	}
	last, err := s.store.LastLogTimes(ctx, tenantID, serverID)
	if err != nil {
		return err
	}
	// One deadline for everything read from this server; what is left over is read in the next pass.
	remote, cancel := context.WithTimeout(ctx, seconds(s.cfg.CommandTimeoutSeconds))
	defer cancel()
	conn, err := s.connect(remote, srv)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	after := map[contracts.LogStream]time.Time{}
	from := func(source string, stderr bool) {
		stream := contracts.LogStream{Source: source, Stderr: stderr}
		after[stream] = cutoff
		if at := last[stream]; at.After(cutoff) {
			after[stream] = at.UTC()
		}
	}
	from(contracts.LogJournal, false)
	names, cut, listErr := s.readServer(remote, conn, srv, rules.ContainerList())
	if cut {
		names = names[:strings.LastIndexByte(names, '\n')+1]
	}
	if listErr == nil {
		for _, name := range strings.Fields(names) {
			from(name, false)
			from(name, true)
		}
	}
	return errors.Join(listErr, rules.DrainLogs(after, func(stream contracts.LogStream, at time.Time) (string, bool, error) {
		argv := rules.DockerLogs(stream, at, s.cfg.MaxLogBytes, s.cfg.LogTailLines)
		if stream.Source == contracts.LogJournal {
			argv = rules.JournalLogs(at, s.cfg.MaxLogBytes)
		}
		return s.readServer(remote, conn, srv, argv)
	}, func(lines []contracts.LogLine) error {
		return s.store.InsertLogs(ctx, tenantID, serverID, lines)
	}))
}

// An answer that reached the limit is cut; its command may then fail only because the rest was not taken.
func (s *Service) readServer(ctx context.Context, conn ports.Remote, srv contracts.Server, argv []string) (string, bool, error) {
	out := &capped{max: s.cfg.MaxLogBytes}
	err := conn.Run(ctx, rules.Privileged(srv.User, argv...), nil, out)
	cut := out.buf.Len() >= out.max
	if err != nil && (!cut || ctx.Err() != nil) {
		return "", false, err
	}
	return out.buf.String(), cut, nil
}
