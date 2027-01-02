/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL SCHEMA (V.3 role 03, DC-10..DC-13, DC-100)

 1. Role:
    - NormalizeAndValidate enforces the CloudEvents-style AuditEvent contract; ToRow/FromRow map it to storage.
 2. Invariants:
    - Unknown wire fields are rejected; timestamps are normalized to UTC nanoseconds; ids are UUIDv7.
    - Zero inline comments below this header.
*/
package contracts

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

var eventTypePattern = regexp.MustCompile(`^[a-z0-9-]+\.audit\.[a-z0-9_]+\.v[0-9]+$`)

var validOutcomes = map[string]struct{}{OutcomeSuccess: {}, OutcomeFailure: {}, OutcomeDenied: {}}

type DefaultIDGenerator struct{}

type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now().UTC() }

func DefaultRuntime() Runtime { return Runtime{IDs: DefaultIDGenerator{}, Clock: SystemClock{}} }

func (DefaultIDGenerator) NewID() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("%w: uuidv7: %v", ErrInvalidEvent, err)
	}
	return id.String(), nil
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidEvent, fmt.Sprintf(format, args...))
}

func normalizeStrings(ev AuditEvent) AuditEvent {
	ev.SpecVersion = strings.TrimSpace(ev.SpecVersion)
	if ev.SpecVersion == "" {
		ev.SpecVersion = SpecVersion
	}
	ev.ID = strings.ToLower(strings.TrimSpace(ev.ID))
	ev.Source = strings.TrimSpace(ev.Source)
	ev.Type = strings.ToLower(strings.TrimSpace(ev.Type))
	ev.Subject = strings.TrimSpace(ev.Subject)
	ev.TenantID = strings.TrimSpace(ev.TenantID)
	ev.Data.Action.Verb = strings.ToLower(strings.TrimSpace(ev.Data.Action.Verb))
	ev.Data.Outcome.Status = strings.ToLower(strings.TrimSpace(ev.Data.Outcome.Status))
	ev.Data.Actor.SubjectID = strings.TrimSpace(ev.Data.Actor.SubjectID)
	ev.Data.Target.Type = strings.TrimSpace(ev.Data.Target.Type)
	ev.Data.Target.ResourceID = strings.TrimSpace(ev.Data.Target.ResourceID)
	ev.Data.Category = strings.ToLower(strings.TrimSpace(ev.Data.Category))
	return ev
}

func missingFields(ev AuditEvent) []string {
	required := []struct{ name, value string }{
		{"id", ev.ID}, {"source", ev.Source}, {"type", ev.Type}, {"tenant_id", ev.TenantID},
		{"actor.subject_id", ev.Data.Actor.SubjectID}, {"action.verb", ev.Data.Action.Verb},
		{"target.type", ev.Data.Target.Type}, {"target.resource_id", ev.Data.Target.ResourceID},
		{"outcome.status", ev.Data.Outcome.Status},
	}
	var out []string
	for _, f := range required {
		if f.value == "" {
			out = append(out, f.name)
		}
	}
	return out
}

func validateID(id string) error {
	parsed, err := uuid.Parse(id)
	if err != nil || parsed.Version() != 7 {
		return invalid("id must be a UUIDv7")
	}
	return nil
}

func validateFieldLengths(ev AuditEvent) error {
	for _, item := range []struct {
		name string
		val  string
		max  int
	}{
		{"id", ev.ID, 128}, {"tenant_id", ev.TenantID, 128}, {"type", ev.Type, 128}, {"source", ev.Source, 128},
		{"correlationid", ev.CorrelationID, 128}, {"causationid", ev.CausationID, 128},
		{"subject", ev.Subject, 255}, {"actor.subject_id", ev.Data.Actor.SubjectID, 255},
		{"action.verb", ev.Data.Action.Verb, 64}, {"target.type", ev.Data.Target.Type, 128}, {"target.resource_id", ev.Data.Target.ResourceID, 255},
		{"outcome.status", ev.Data.Outcome.Status, 32},
	} {
		if len(item.val) > item.max {
			return invalid("%s exceeds max length %d", item.name, item.max)
		}
	}
	return nil
}

func validateShape(ev AuditEvent) error {
	if ev.SpecVersion != SpecVersion {
		return invalid("specversion must be %s", SpecVersion)
	}
	if !eventTypePattern.MatchString(ev.Type) {
		return invalid("type must match <feature>.audit.<verb_past>.v<n>")
	}
	if _, ok := validOutcomes[ev.Data.Outcome.Status]; !ok {
		return invalid("outcome.status %q is not recognized", ev.Data.Outcome.Status)
	}
	if ev.Tier != Tier0 && ev.Tier != Tier1 {
		return invalid("tier must be 0 or 1")
	}
	if ev.Time.IsZero() {
		return invalid("time is required")
	}
	if ev.Data.Category != "" && !slices.Contains(Categories, ev.Data.Category) {
		return invalid("category %q is not recognized", ev.Data.Category)
	}
	return validateFieldLengths(ev)
}

func NormalizeAndValidate(ev AuditEvent, maxPayloadBytes int) (AuditEvent, error) {
	ev = normalizeStrings(ev)
	ev.Time = ev.Time.UTC()
	if missing := missingFields(ev); len(missing) > 0 {
		return AuditEvent{}, invalid("missing required fields: %s", strings.Join(missing, ","))
	}
	if err := validateID(ev.ID); err != nil {
		return AuditEvent{}, err
	}
	if err := validateShape(ev); err != nil {
		return AuditEvent{}, err
	}
	raw, err := json.Marshal(ev.Data)
	if err != nil || len(raw) > maxPayloadBytes {
		return AuditEvent{}, invalid("payload exceeds %d bytes", maxPayloadBytes)
	}
	return ev, nil
}

func (d EventData) Map() (map[string]any, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, invalid("marshal data: %v", err)
	}
	out := map[string]any{}
	return out, json.Unmarshal(raw, &out)
}

func decodeStrict(raw []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return invalid("decode: %v", err)
	}
	return nil
}

func EventDataFromMap(m map[string]any) (EventData, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return EventData{}, invalid("marshal data: %v", err)
	}
	var d EventData
	return d, decodeStrict(raw, &d)
}

func ToRow(ev AuditEvent) (Row, error) {
	payload, err := json.Marshal(ev.Data)
	if err != nil {
		return Row{}, invalid("marshal payload: %v", err)
	}
	headers, err := json.Marshal(Headers{
		SpecVersion: ev.SpecVersion, Source: ev.Source, Subject: ev.Subject,
		CorrelationID: ev.CorrelationID, CausationID: ev.CausationID,
		Traceparent: ev.Traceparent, SchemaVersion: SchemaVersion, Redacted: ev.Redacted,
	})
	if err != nil {
		return Row{}, invalid("marshal headers: %v", err)
	}
	return Row{
		ID: ev.ID, TenantID: ev.TenantID, EventType: ev.Type, Tier: int(ev.Tier),
		OccurredAtNS: ev.Time.UnixNano(), Payload: string(payload), Headers: string(headers),
	}, nil
}

func FromRow(r Row) (AuditEvent, error) {
	var data EventData
	if err := decodeStrict([]byte(r.Payload), &data); err != nil {
		return AuditEvent{}, err
	}
	var h Headers
	if err := json.Unmarshal([]byte(r.Headers), &h); err != nil {
		return AuditEvent{}, invalid("decode headers: %v", err)
	}
	return AuditEvent{
		SpecVersion: h.SpecVersion, ID: r.ID, Source: h.Source, Type: r.EventType,
		Time: time.Unix(0, r.OccurredAtNS).UTC(), Subject: h.Subject, TenantID: r.TenantID,
		CorrelationID: h.CorrelationID, CausationID: h.CausationID, Traceparent: h.Traceparent,
		Tier: Tier(r.Tier), Redacted: h.Redacted, Data: data,
	}, nil
}

func ParseAuditData(raw []byte) (EventData, error) {
	var d EventData
	return d, decodeStrict(raw, &d)
}

func ErrorCode(err error) string {
	var de *DomainError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &de):
		return de.Code
	}
	return CodeInternal
}

func inboundID(in InboundEvent) string {
	if validateID(in.ID) == nil {
		return in.ID
	}
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte(in.Source+"/"+in.ID))
	var millis [8]byte
	binary.BigEndian.PutUint64(millis[:], uint64(in.Time.UnixMilli()))
	copy(id[:6], millis[2:])
	id[6] = id[6]&0x0f | 0x70
	return id.String()
}

func inboundOutcome(verb string) string {
	if strings.HasSuffix(verb, "_denied") || strings.HasSuffix(verb, "_rejected") {
		return OutcomeDenied
	}
	return OutcomeSuccess
}

func inboundPayload(raw []byte) (map[string]any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, invalid("inbound data: %v", err)
	}
	return out, nil
}

func inboundFields(in InboundEvent, verb string, payload map[string]any) (actor, outcome string) {
	actor, outcome = InboundActorPrefix+in.Source, inboundOutcome(verb)
	for _, field := range []string{InboundActorIDField, InboundActorField} {
		if v, ok := payload[field].(string); ok && v != "" {
			actor = v
		}
	}
	if v, ok := payload[InboundOutcomeField].(string); ok && v != "" {
		outcome = v
	}
	return actor, outcome
}

func AuditEventFromInbound(in InboundEvent) (AuditEvent, error) {
	parts := strings.Split(in.Type, ".")
	if in.ID == "" || in.Time.IsZero() || len(parts) != 4 || parts[1] != "audit" {
		return AuditEvent{}, invalid("event %q has no id, time or audit type", in.Type)
	}
	target := in.Subject
	if target == "" {
		target = in.ID
	}
	payload, err := inboundPayload(in.Data)
	if err != nil {
		return AuditEvent{}, err
	}
	actor, outcome := inboundFields(in, parts[2], payload)
	return AuditEvent{
		ID: inboundID(in), Source: in.Source, Type: in.Type, Time: in.Time, Subject: in.Subject,
		TenantID: in.TenantID, CausationID: in.ID, Traceparent: in.Traceparent,
		Data: EventData{
			Actor:   Actor{SubjectID: actor, TenantID: in.TenantID},
			Action:  Action{Verb: parts[2], Service: in.Source},
			Target:  TargetResource{Type: in.Source, ResourceID: target, TenantID: in.TenantID},
			Outcome: Outcome{Status: outcome},
			After:   payload,
		},
	}, nil
}
