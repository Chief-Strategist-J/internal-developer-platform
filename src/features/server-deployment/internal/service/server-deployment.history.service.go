/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER HISTORY (V.3 role 09)

 1. Role:
    - Serves audit activity and background jobs and rotates the SSH key of a server.
*/
package service

import (
	"context"
	"fmt"
	"strings"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

// Activity keeps the history of a removed server readable; an unknown server with none is not found.
func (s *Service) Activity(ctx context.Context, tenantID, serverID, after string, limit int) ([]contracts.Activity, error) {
	items, err := s.store.Activity(ctx, tenantID, serverID, after, limit)
	if err != nil || len(items) > 0 {
		return items, err
	}
	_, err = s.store.Server(ctx, tenantID, serverID)
	return items, err
}

func (s *Service) Jobs(ctx context.Context, tenantID, after string, limit int) ([]contracts.Job, error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return nil, err
	}
	return s.store.Jobs(ctx, tenantID, after, limit)
}

func (s *Service) Job(ctx context.Context, tenantID, id string) (contracts.Job, error) {
	if err := s.expire(ctx, tenantID); err != nil {
		return contracts.Job{}, err
	}
	return s.store.Job(ctx, tenantID, id)
}

func (s *Service) JobLog(ctx context.Context, tenantID, id string) (contracts.RuntimeLog, error) {
	return s.store.JobLog(ctx, tenantID, id)
}

// ValidateRotation logs in with the new key and changes nothing.
func (s *Service) ValidateRotation(ctx context.Context, tenantID, serverID string, req contracts.RotateKeyRequest) (contracts.Server, error) {
	if req.PrivateKey == "" || len(req.PrivateKey) > s.cfg.MaxPrivateKeyBytes {
		return contracts.Server{}, sharedErrors.NewValidationError(fmt.Sprintf("privateKey is required and allows at most %d bytes", s.cfg.MaxPrivateKeyBytes)).At("privateKey")
	}
	srv, err := s.store.Server(ctx, tenantID, serverID)
	if err != nil {
		return contracts.Server{}, err
	}
	if !srv.Trusted {
		return contracts.Server{}, sharedErrors.NewConflictError("confirm the server fingerprint first")
	}
	key := newKey(req)
	defer clear(key)
	if err = s.ssh.ValidateKey(key); err != nil {
		return contracts.Server{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, seconds(s.cfg.CommandTimeoutSeconds))
	defer cancel()
	conn, err := s.ssh.Dial(ctx, srv, key)
	if err != nil {
		return contracts.Server{}, err
	}
	return srv, conn.Close()
}

func newKey(req contracts.RotateKeyRequest) []byte {
	return []byte(strings.TrimSpace(req.PrivateKey) + "\n")
}

// RotateKey replaces the stored key only after the new one has logged in.
func (s *Service) RotateKey(ctx context.Context, a contracts.Actor, serverID string, req contracts.RotateKeyRequest) (contracts.Server, error) {
	srv, err := s.ValidateRotation(ctx, a.TenantID, serverID, req)
	if err != nil {
		return contracts.Server{}, err
	}
	key := newKey(req)
	defer clear(key)
	if err = s.keys.Store(ctx, a.TenantID, contracts.SecretPathPrefix+serverID, key); err != nil {
		return contracts.Server{}, err
	}
	return srv, s.store.Audit(ctx, a.TenantID, event(a, contracts.EventCredentialsMoved, contracts.AggregateServer, serverID))
}
