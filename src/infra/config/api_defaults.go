/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED API v2.0 CONFIGURATION DEFAULTS

1. Purpose:
  - Single authoritative Go fallback defaults mirroring config/default.yaml api.* parameters (AP-12).
  - Eliminates hardcoded threshold, TTL, rate-limit, and pagination literals from middleware packages.

2. Invariants:
  - Zero inline comments inside function bodies (C-01).
*/
package config

const (
	defaultProblemBaseURI         = "https://errors.platform.internal/problems"
	defaultIdempRetentionSeconds  = 86400
	defaultIdempLeaseSeconds      = 30
	defaultIdempRetryAfterSec     = 1
	defaultIdempKeyMaxLen         = 128
	defaultRequestIDFormat        = "^[A-Za-z0-9_.:-]{1,128}$"
	defaultTimestampPrecision     = "millisecond"
	defaultMaxBodyBytes           = 1048576
	defaultMaxHeaderBytes         = 65536
	defaultMaxJSONDepth           = 32
	defaultMaxArrayItems          = 1000
	defaultPreAuthRPS             = 200
	defaultPreAuthBurst           = 400
	defaultPrincipalRPS           = 100
	defaultPrincipalBurst         = 200
	defaultAgentRPS               = 60
	defaultAgentBurst             = 120
	defaultRateLimitRetrySec      = 1
	defaultPageLimit              = 50
	defaultPageMaxLimit           = 200
	defaultBatchMaxItems          = 100
	defaultCORSOrigin             = "https://idp.internal"
	defaultErrorsMaxItems         = 50
	defaultTXRetryBudget          = 3
	defaultPlanTTLSeconds         = 900
	defaultMinSupportWindowDays   = 90
	defaultZeroUsagePeriodDays    = 14
	defaultDeadlineSeconds        = 30
	defaultReadDeadlineSeconds    = 15
	defaultWriteDeadlineSeconds   = 30
	defaultWebhookDeadlineSeconds = 10
)

func DefaultAPIConfig() APIConfig {
	return APIConfig{
		ProblemBaseURI: defaultProblemBaseURI,
		Idempotency:    defaultIdempConfig(),
		RequestID:      APIRequestIDConfig{Format: defaultRequestIDFormat},
		Timestamp:      APITimestampConfig{Precision: defaultTimestampPrecision},
		Limits:         defaultLimitsConfig(),
		RateLimit:      defaultRateLimitConfig(),
		Page:           APIPageConfig{DefaultLimit: defaultPageLimit, MaxLimit: defaultPageMaxLimit},
		Batch:          APIBatchConfig{MaxItems: defaultBatchMaxItems},
		CORS:           APICORSConfig{AllowedOrigins: []string{defaultCORSOrigin}},
		Errors:         APIErrorsConfig{MaxItems: defaultErrorsMaxItems},
		TX:             APITXConfig{RetryBudget: defaultTXRetryBudget},
		Plan:           APIPlanConfig{TTLSeconds: defaultPlanTTLSeconds},
		Deprecation:    APIDeprecationConfig{MinSupportWindowDays: defaultMinSupportWindowDays, ZeroUsagePeriodDays: defaultZeroUsagePeriodDays},
		Deadlines:      defaultDeadlinesConfig(),
	}
}

func defaultDeadlinesConfig() APIDeadlinesConfig {
	return APIDeadlinesConfig{
		DefaultSeconds: defaultDeadlineSeconds,
		ReadSeconds:    defaultReadDeadlineSeconds,
		WriteSeconds:   defaultWriteDeadlineSeconds,
		WebhookSeconds: defaultWebhookDeadlineSeconds,
	}
}

func defaultIdempConfig() APIIdempotencyConfig {
	return APIIdempotencyConfig{
		RetentionSeconds:  defaultIdempRetentionSeconds,
		LeaseSeconds:      defaultIdempLeaseSeconds,
		RetryAfterSeconds: defaultIdempRetryAfterSec,
		KeyMaxLength:      defaultIdempKeyMaxLen,
	}
}

func defaultLimitsConfig() APILimitsConfig {
	return APILimitsConfig{
		MaxBodyBytes:   defaultMaxBodyBytes,
		MaxHeaderBytes: defaultMaxHeaderBytes,
		MaxJSONDepth:   defaultMaxJSONDepth,
		MaxArrayItems:  defaultMaxArrayItems,
	}
}

func defaultRateLimitConfig() APIRateLimitConfig {
	return APIRateLimitConfig{
		PreAuthRPS:        defaultPreAuthRPS,
		PreAuthBurst:      defaultPreAuthBurst,
		PrincipalRPS:      defaultPrincipalRPS,
		PrincipalBurst:    defaultPrincipalBurst,
		AgentRPS:          defaultAgentRPS,
		AgentBurst:        defaultAgentBurst,
		RetryAfterSeconds: defaultRateLimitRetrySec,
	}
}
