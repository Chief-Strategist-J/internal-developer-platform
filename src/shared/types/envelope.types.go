package types

type TraceContext struct {
	TraceID      string `json:"traceId"`
	SpanID       string `json:"spanId"`
	ParentSpanID string `json:"parentSpanId,omitempty"`
}

type RequestContext struct {
	TraceContext   TraceContext `json:"traceContext"`
	RequestID      string       `json:"requestId"`
	CorrelationID  string       `json:"correlationId"`
	CausationID    string       `json:"causationId"`
	IdempotencyKey string       `json:"idempotencyKey"`
	TenantID       string       `json:"tenantId"`
	ClientID       string       `json:"clientId"`
	UserID         string       `json:"userId"`
}

type PageMeta struct {
	NextCursor string   `json:"nextCursor,omitempty"`
	HasMore    bool     `json:"hasMore"`
	Partial    bool     `json:"partial,omitempty"`
	Warnings   []string `json:"warnings,omitempty"`
}

type ResponseMeta struct {
	TraceID         string    `json:"traceId"`
	RequestID       string    `json:"requestId"`
	CorrelationID   string    `json:"correlationId"`
	CausationID     string    `json:"causationId,omitempty"`
	Timestamp       string    `json:"timestamp"`
	ExecutionTimeMs int64     `json:"executionTimeMs"`
	APIVersion      string    `json:"apiVersion"`
	Page            *PageMeta `json:"page,omitempty"`
	Next            []string  `json:"next,omitempty"`
}

type ResponseErrorDetail struct {
	Field         string      `json:"field"`
	Issue         string      `json:"issue"`
	Rule          string      `json:"rule"`
	RejectedValue interface{} `json:"rejectedValue,omitempty"`
}

type ResponseError struct {
	Code      string                `json:"code"`
	Message   string                `json:"message"`
	Retryable bool                  `json:"retryable"`
	Details   []ResponseErrorDetail `json:"details,omitempty"`
}

type ApiResponse struct {
	Success    bool           `json:"success"`
	StatusCode int            `json:"statusCode"`
	Data       interface{}    `json:"data"`
	Error      *ResponseError `json:"error,omitempty"`
	Meta       ResponseMeta   `json:"meta"`
}
