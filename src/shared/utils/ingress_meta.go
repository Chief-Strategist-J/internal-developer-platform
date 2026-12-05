// Package utils provides centralized pure utility functions for ingress metadata and response formatting.
//
// Architectural Blueprint:
// - Step 15 Utils: Pure formatting helpers without net/http IO imports (G-05).
// - Zero business logic, zero database calls, zero I/O.
// - 100% comment-free function bodies.
package utils

import (
	"time"

	"internal-developer-platform/src/shared/types"
)

const TimestampFormatMillisUTC = "2006-01-02T15:04:05.000Z"

type IngressMetadata struct {
	TraceID        string
	Traceparent    string
	RequestID      string
	CorrelationID  string
	CausationID    string
	TenantID       string
	ClientID       string
	UserID         string
	AuditActorID   string
	IdempotencyKey string
	APIVersion     string
	IfMatch        string
	StartTime      time.Time
	Page           *types.PageMeta
	Next           []string
}

func BuildResponseMeta(meta IngressMetadata) types.ResponseMeta {
	apiVer := meta.APIVersion
	if apiVer == "" {
		apiVer = "v1"
	}
	corr := meta.CorrelationID
	if corr == "" {
		corr = meta.RequestID
	}
	return types.ResponseMeta{
		TraceID:         meta.TraceID,
		RequestID:       meta.RequestID,
		CorrelationID:   corr,
		CausationID:     meta.CausationID,
		Timestamp:       time.Now().UTC().Format(TimestampFormatMillisUTC),
		ExecutionTimeMs: time.Since(meta.StartTime).Milliseconds(),
		APIVersion:      apiVer,
		Page:            meta.Page,
		Next:            meta.Next,
	}
}
