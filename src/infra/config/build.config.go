/*
ALGORITHM & ARCHITECTURE BLUEPRINT: BUILD CONFIG VALIDATION (CV-18, CFG-01, I-15)

 1. Role:
    - Boot-time validation of the server build executor selection; fail closed when enabled without a valid executor or when the host executor is not allowed in the current environment.
 2. Invariants:
    - No defaults in code; disabled configuration is always valid. Zero inline comments below this header.
*/
package config

import (
	"errors"
	"slices"
)

const (
	BuildExecutorHost     = "host"
	BuildExecutorIsolated = "isolated"
)

var (
	ErrBuildExecutorInvalid    = errors.New("build.server_executor must be host or isolated when build.server_enabled is true")
	ErrBuildHostNotAllowed     = errors.New("build.server_executor host is not allowed in this environment")
	ErrBuildIsolatedIncomplete = errors.New("build isolated executor requires namespace, builder image, fetch image, deadline, ttl, resources, ephemeral storage, workspace size limit, network policy name, archive/extract caps and poll interval")
)

func (c BuildConfig) Validate(environment string) error {
	if !c.ServerEnabled {
		return nil
	}
	switch c.ServerExecutor {
	case BuildExecutorHost:
		if !slices.Contains(c.HostAllowedEnvironments, environment) {
			return ErrBuildHostNotAllowed
		}
		return nil
	case BuildExecutorIsolated:
		return c.validateIsolated()
	}
	return ErrBuildExecutorInvalid
}

func (c BuildConfig) validateIsolated() error {
	if c.IsolatedNamespace == "" || c.IsolatedBuilderImage == "" || c.IsolatedFetchImage == "" || c.IsolatedDeadlineSeconds <= 0 ||
		c.IsolatedTTLSeconds <= 0 || c.IsolatedPollSeconds <= 0 || c.IsolatedCPURequest == "" || c.IsolatedCPULimit == "" ||
		c.IsolatedMemoryRequest == "" || c.IsolatedMemoryLimit == "" || c.IsolatedEphemeralReq == "" || c.IsolatedEphemeralLimit == "" ||
		c.IsolatedWorkspaceLimit == "" || c.IsolatedNetworkPolicy == "" || c.MaxArchiveBytes <= 0 || c.MaxExtractBytes <= 0 || c.MaxExtractFiles <= 0 {
		return ErrBuildIsolatedIncomplete
	}
	return nil
}
