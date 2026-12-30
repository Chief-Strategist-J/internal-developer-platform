/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD STAGES (V.3 role 07, SV-17, SV-12)

 1. Role:
    - Server stages (source_fetch, build, image_import, image_gate) and ci stages (ci_dispatch, ci_build, ci_artifact) executed through ports.
 2. Invariants:
    - Temp source directory and a failed image are always cleaned, including on error and cancel; the ci artifact is untrusted and must carry a sha256 digest from an allow-listed registry.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"internal-developer-platform/src/infra/observability/instrument"
	"strings"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
)

func (s *DeploymentOrchestratorService) cleanupBuild(ctx context.Context, tenantID, dir string, img contracts.BuiltImage, failed bool) {
	cleanup := context.WithoutCancel(ctx)
	tenant, _ := s.tenantBuildSettings(cleanup, tenantID)
	img.Keep = tenant.KeepImages
	s.build.builder.Cleanup(cleanup, dir, img, failed)
}

func (s *DeploymentOrchestratorService) buildOnServer(ctx context.Context, run *contracts.DeploymentRun) (err error) {
	in := buildInput(*run)
	var dir string
	var img, deployed contracts.BuiltImage
	defer func() {
		s.cleanupBuild(ctx, run.TenantID, dir, img, err != nil)
	}()
	steps := []struct {
		name string
		fn   func(context.Context) (string, error)
	}{
		{contracts.StageSourceFetch, func(c context.Context) (m string, e error) { dir, e = s.build.builder.FetchSource(c, in); return }},
		{contracts.StageBuild, func(c context.Context) (m string, e error) {
			in.ImagePrefix, _ = s.effectiveImagePrefix(c, run.TenantID)
			img, m, e = s.build.builder.Build(c, in, dir)
			return
		}},
		{contracts.StageImageImport, func(c context.Context) (m string, e error) { deployed, e = s.build.builder.Import(c, img); return }},
		{contracts.StageImageGate, func(c context.Context) (string, error) {
			return s.assessImage(c, run.TenantID, run.Namespace, deployed)
		}},
	}
	for _, step := range steps {
		if err = s.runStage(ctx, run, step.name, step.fn); err != nil {
			return err
		}
	}
	run.ImageRepository, run.ImageDigest = deployed.Repository, deployed.Digest
	return nil
}

func (s *DeploymentOrchestratorService) assessImage(ctx context.Context, tenantID, namespace string, img contracts.BuiltImage) (string, error) {
	if s.build.gate == nil {
		return "", instrument.NewError(contracts.RuleBuildGateOff, contracts.MsgBuildGateOff)
	}
	assessment, err := s.build.gate.Assess(ctx, tenantID, namespace, img)
	if err != nil {
		return assessment.Status, err
	}
	if !assessment.Admitted {
		return assessment.Status, &contracts.ReasonsError{Message: contracts.RuleBuildGate + ": " + contracts.MsgBuildGate, Reasons: contracts.GateFailureReasons(assessment)}
	}
	if assessment.BlockReason != "" {
		return assessment.BlockReason, nil
	}
	return assessment.Status, nil
}

func (s *DeploymentOrchestratorService) advanceCI(ctx context.Context, run *contracts.DeploymentRun) (bool, error) {
	in := buildInput(*run)
	if !stagePassed(*run, contracts.StageCIDispatch) {
		if err := s.runStage(ctx, run, contracts.StageCIDispatch, func(c context.Context) (string, error) { return "", s.build.ci.Dispatch(c, in) }); err != nil {
			return false, err
		}
	}
	ref, found, err := s.build.ci.FindRun(ctx, in)
	if err != nil {
		return false, err
	}
	if !found || ref.State == contracts.CIStateRunning {
		return false, s.markStage(ctx, run, contracts.StageCIBuild, contracts.MsgBuildCIWaiting)
	}
	run.CIRunID, run.CIRunURL = ref.RunID, ref.URL
	return s.finishCI(ctx, run, in, ref)
}

func (s *DeploymentOrchestratorService) finishCI(ctx context.Context, run *contracts.DeploymentRun, in contracts.BuildInput, ref contracts.CIRunRef) (bool, error) {
	err := s.runStage(ctx, run, contracts.StageCIBuild, func(context.Context) (string, error) {
		if ref.State != contracts.CIStateSucceeded {
			return "", instrument.NewError(contracts.RuleBuildFailed, contracts.MsgBuildCIFailed)
		}
		return "", nil
	})
	if err != nil {
		return false, err
	}
	if err := s.runStage(ctx, run, contracts.StageCIArtifact, func(c context.Context) (string, error) { return s.readCIImage(c, run, in, ref.RunID) }); err != nil {
		return false, err
	}
	return true, s.runStage(ctx, run, contracts.StageImageGate, func(c context.Context) (string, error) {
		return s.assessImage(c, run.TenantID, run.Namespace, contracts.BuiltImage{Repository: run.ImageRepository, Digest: run.ImageDigest})
	})
}

func (s *DeploymentOrchestratorService) readCIImage(ctx context.Context, run *contracts.DeploymentRun, in contracts.BuildInput, runID string) (string, error) {
	img, err := s.build.ci.ReadImage(ctx, in, runID)
	if err != nil {
		return "", err
	}
	if !rules.ValidBuiltDigest(img.Digest) || !s.repositoryAllowed(img.Repository, in.ServiceName) {
		return "", instrument.NewError(contracts.RuleBuildArtifact, contracts.MsgBuildArtifact)
	}
	run.ImageRepository, run.ImageDigest = img.Repository, img.Digest
	return "", nil
}

func (s *DeploymentOrchestratorService) repositoryAllowed(repository, serviceName string) bool {
	prefix := s.build.settings.ImageRepositoryPrefix
	if prefix == "" || serviceName == "" || !rules.ValidImageRepository(repository) {
		return false
	}
	return repository == strings.TrimSuffix(prefix, contracts.PathSeparator)+contracts.PathSeparator+serviceName && s.registryAllowed(repository)
}

func (s *DeploymentOrchestratorService) registryAllowed(repository string) bool {
	for _, prefix := range s.build.settings.AllowedRegistries {
		if rules.RepositoryWithin(repository, prefix) {
			return true
		}
	}
	return false
}
