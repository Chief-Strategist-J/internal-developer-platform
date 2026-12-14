/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MESSAGES

 1. Role:
    - Caller-facing problem texts. They never carry vendor bodies, URLs, queries or causes.
 2. Invariants:
    - Zero inline comments below this header.
*/
package contracts

const (
	MsgInvalidQuery     = "query parameters are invalid"
	MsgInvalidPath      = "path parameters are invalid"
	MsgInvalidLimit     = "limit must be an integer between 1 and the maximum page size"
	MsgCursorInvalid    = "pagination cursor is invalid"
	MsgCursorSortKey    = "pagination cursor was issued for another sort order"
	MsgMissingSubject   = "missing subject"
	MsgTraceNotFound    = "trace not found"
	MsgStoreUnavailable = "telemetry store unavailable"
	MsgStoreThrottled   = "telemetry store is rate limiting requests"
	MsgDeadline         = "request deadline exceeded"
	MsgInternal         = "observability request failed"
	MsgSwitchedOff      = "centralized observability is switched off"
	MsgAuthzUnavailable = "authorization capability unavailable"
)
