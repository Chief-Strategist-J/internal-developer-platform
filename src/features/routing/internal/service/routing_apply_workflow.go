/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing APPLY WORKFLOW

  - One step per claimed change per tick: commit, sync, verify. Unknown outcomes stay PENDING_CONFIRMATION.
*/
package service

import (
	"context"
	"errors"
	"path"
	"strings"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/domain/rules"
	"internal-developer-platform/src/features/routing/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	failCommit = "GIT_COMMIT_FAILED"
	failSync   = "ARGO_SYNC_FAILED"
	failVerify = "VERIFICATION_FAILED"
)

type job struct {
	scope    contracts.Scope
	change   contracts.NetworkChange
	settings contracts.DeliverySettings
}

func (s *RoutingService) Tick(ctx context.Context, owner string) error {
	platform, err := s.ports.Repository.Platform(ctx)
	if err != nil || platform.ApplyLeaseSeconds == nil {
		return err
	}
	var failures []error
	var handled []string
	for ctx.Err() == nil {
		claims, err := s.ports.Repository.ClaimChanges(ctx, owner, *platform.ApplyLeaseSeconds, handled)
		if err != nil || len(claims) == 0 {
			return errors.Join(append(failures, err)...)
		}
		handled = append(handled, claims[0].ID)
		failures = append(failures, s.advance(ctx, claims[0]))
	}
	return errors.Join(append(failures, ctx.Err())...)
}

func (s *RoutingService) advance(ctx context.Context, claim ports.ClaimedChange) error {
	scope := contracts.Scope{TenantID: claim.TenantID}
	change, err := s.Change(ctx, scope, claim.ID)
	if err != nil {
		return err
	}
	j := job{scope: scope, change: change}
	switch change.State {
	case contracts.ChangeStateAwaitingApproval, contracts.ChangeStateApproved:
		return s.move(ctx, &j, contracts.ChangeStateExpired, "")
	}
	if j.settings, err = s.configured(ctx, scope, change.ClusterID); err != nil {
		return err
	}
	switch change.State {
	case contracts.ChangeStateCommitting, contracts.ChangeStatePendingConfirmation:
		return s.commit(ctx, &j)
	case contracts.ChangeStateAwaitingSync:
		return s.sync(ctx, &j)
	case contracts.ChangeStateVerifying:
		return s.verify(ctx, &j)
	}
	return nil
}

func (s *RoutingService) move(ctx context.Context, j *job, state, failure string) error {
	if err := rules.Transition(&j.change, state); err != nil {
		return err
	}
	j.change.FailureCode = failure
	return s.ports.Repository.SaveChange(ctx, j.scope.TenantID, j.change)
}

func manifestOf(j *job, diff contracts.NetworkChangeDiff) (ports.Manifest, error) {
	source := diff.ManifestAfter
	if source == "" {
		source = diff.ManifestBefore
	}
	resource, ok, err := rules.Restore(source, j.change.ResourceKind)
	if err != nil || !ok {
		return ports.Manifest{}, errors.Join(err, errors.New("the change has no manifest"))
	}
	head := resource.Base()
	file := strings.ToLower(j.change.ResourceKind) + "-" + head.Name + ".yaml"
	return ports.Manifest{
		Path:    path.Join(j.settings.ManifestPath, j.change.ClusterID, head.Namespace, file),
		Content: []byte(diff.ManifestAfter),
		Message: "routing: " + strings.ToLower(j.change.Operation) + " " + j.change.ResourceID + " (" + j.change.ID + ")",
	}, nil
}

func (s *RoutingService) commit(ctx context.Context, j *job) error {
	step, err := s.ports.Repository.BeginStep(ctx, j.scope.TenantID, j.change.ID, contracts.LedgerCommit)
	if err != nil {
		return err
	}
	diff, err := s.Diff(ctx, j.scope, j.change.ID)
	if err != nil {
		return err
	}
	j.change.GitCommit, err = s.publish(ctx, j, diff)
	if err != nil && j.change.State == contracts.ChangeStatePendingConfirmation {
		if step.ElapsedSeconds >= j.settings.SyncTimeoutSeconds {
			return errors.Join(err, s.move(ctx, j, contracts.ChangeStateFailed, failCommit))
		}
		return err
	}
	var app *sharedErrors.ApplicationError
	if errors.As(err, &app) {
		return errors.Join(err, s.move(ctx, j, contracts.ChangeStatePendingConfirmation, failCommit))
	}
	if err != nil {
		return errors.Join(err, s.move(ctx, j, contracts.ChangeStateFailed, failCommit))
	}
	return s.move(ctx, j, contracts.ChangeStateAwaitingSync, "")
}

func (s *RoutingService) publish(ctx context.Context, j *job, diff contracts.NetworkChangeDiff) (string, error) {
	manifest, err := manifestOf(j, diff)
	if err != nil {
		return "", err
	}
	if manifest.AllowedHosts, err = s.allowedHosts(ctx); err != nil {
		return "", err
	}
	return s.ports.Manifests.CommitManifest(ctx, j.settings, manifest)
}

func (s *RoutingService) sync(ctx context.Context, j *job) error {
	step, err := s.ports.Repository.BeginStep(ctx, j.scope.TenantID, j.change.ID, contracts.LedgerSync)
	if err != nil {
		return err
	}
	state, err := s.ports.Sync.Sync(ctx, j.settings.ArgoApplicationName, j.change.GitCommit)
	switch {
	case state.Done:
		return s.move(ctx, j, contracts.ChangeStateVerifying, "")
	case state.Failed || step.ElapsedSeconds >= j.settings.SyncTimeoutSeconds:
		return errors.Join(err, s.move(ctx, j, contracts.ChangeStateFailed, failSync))
	}
	return err
}

func (s *RoutingService) healthy(ctx context.Context, j *job) (bool, error) {
	diff, err := s.Diff(ctx, j.scope, j.change.ID)
	if err != nil {
		return false, err
	}
	resource, ok, err := rules.Restore(diff.ManifestAfter, j.change.ResourceKind)
	if err != nil || !ok {
		return true, err
	}
	_, destinations := targets(resource)
	for _, d := range destinations {
		if s.ports.Health == nil {
			return false, nil
		}
		sample, err := s.ports.Health.Sample(ctx, serviceRef(j.scope, resource.Base(), d.Host, d.Subset))
		if err != nil || sample.ErrorRatio > j.settings.MaxErrorRatio || sample.P99LatencyMs > float64(j.settings.MaxP99LatencyMs) {
			return false, err
		}
	}
	return true, nil
}

func (s *RoutingService) verify(ctx context.Context, j *job) error {
	step, err := s.ports.Repository.BeginStep(ctx, j.scope.TenantID, j.change.ID, contracts.LedgerVerify)
	if err != nil {
		return err
	}
	ok, err := s.healthy(ctx, j)
	if err != nil && step.ElapsedSeconds < j.settings.VerifyTimeoutSecs {
		return err // no reading is unknown, not unhealthy: ask again until the verify timeout, then fail
	}
	if !ok {
		return errors.Join(err, s.move(ctx, j, contracts.ChangeStateFailed, failVerify))
	}
	if step.ElapsedSeconds < j.settings.VerifyTimeoutSecs {
		return err
	}
	return s.move(ctx, j, contracts.ChangeStateSucceeded, "")
}
