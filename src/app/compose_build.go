/*
ALGORITHM & ARCHITECTURE BLUEPRINT: BUILD EXECUTOR COMPOSITION (V.3 role 14, CV-18, I-15)

 1. Role:
    - Selects the server ImageBuilder adapter from build.server_executor (host or isolated); fails closed (no builder) when disabled, invalid, or not allowed in this environment.
 2. Invariants:
    - AppConfig.Build.Validate(environment) is the boot check; a caller that can fail boot must call it and abort on error. Zero inline comments below this header.
*/
package app

import (
	"time"

	"internal-developer-platform/src/app/bridges"
	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	"internal-developer-platform/src/infra/clients/imagebuild"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
)

func resolveImageBuilder(cfg *config.AppConfig, resCfg resilience.ResilienceConfig, out *PlatformServices) deploymentorchestrator.ImageBuilderBridge {
	if cfg == nil || !cfg.Build.ServerEnabled || cfg.Build.Validate(cfg.Environment) != nil {
		return nil
	}
	if cfg.Build.ServerExecutor == config.BuildExecutorHost {
		return &bridges.OrchestratorImageBuilder{Source: sourceBuildProvider(out), Cfg: cfg.Build}
	}
	client, err := k8sclient.NewKubernetesClientFromConfig(cfg.Kubernetes.KubeconfigPath, "", resCfg)
	if err != nil {
		return nil
	}
	return bridges.NewOrchestratorIsolatedBuilder(imagebuild.NewJobBuilder(client.Clientset(), jobConfig(cfg.Build)), nil, cfg.Build)
}

func jobConfig(b config.BuildConfig) imagebuild.JobConfig {
	return imagebuild.JobConfig{
		Namespace: b.IsolatedNamespace, BuilderImage: b.IsolatedBuilderImage, FetchImage: b.IsolatedFetchImage,
		ActiveDeadlineSecs: b.IsolatedDeadlineSeconds, TTLSecondsAfterDone: b.IsolatedTTLSeconds,
		CPURequest: b.IsolatedCPURequest, CPULimit: b.IsolatedCPULimit, MemoryRequest: b.IsolatedMemoryRequest, MemoryLimit: b.IsolatedMemoryLimit,
		PollInterval: time.Duration(b.IsolatedPollSeconds) * time.Second,
	}
}
