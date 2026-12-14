/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL WEBHOOK RULES (V.3 role 07, SEC-WEBHOOK)

 1. Role:
    - Pure per-provider signature verification, secret overlap selection, replay window and payload extraction.
 2. Invariants:
    - Every comparison is constant time; a verification failure never says which check failed.
    - Zero inline comments below this header.
*/
package rules

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

type Signature struct {
	Scheme    string
	Header    string
	BasicUser string
	Headers   map[string]string
	Body      []byte
	Now       contracts.Instant
	Window    contracts.Span
}

func mac(secret string, parts ...[]byte) []byte {
	h := hmac.New(sha256.New, []byte(secret))
	for _, part := range parts {
		h.Write(part)
	}
	return h.Sum(nil)
}

func equalHex(want []byte, got string) bool {
	decoded, err := hex.DecodeString(strings.TrimSpace(got))
	return err == nil && hmac.Equal(want, decoded)
}

func VerifySignature(sig Signature, secret string) bool {
	value := sig.Headers[strings.ToLower(sig.Header)]
	if value == "" || secret == "" {
		return false
	}
	switch sig.Scheme {
	case contracts.SchemeHMACPrefixed:
		rest, found := strings.CutPrefix(value, contracts.SignaturePrefix)
		return found && equalHex(mac(secret, sig.Body), rest)
	case contracts.SchemeHMACHex:
		return equalHex(mac(secret, sig.Body), value)
	case contracts.SchemeTokenHeader:
		return subtle.ConstantTimeCompare([]byte(value), []byte(secret)) == 1
	case contracts.SchemeBasicAuth:
		return verifyBasic(value, sig.BasicUser, secret)
	case contracts.SchemeTimestamped:
		return verifyTimestamped(sig, value, secret)
	}
	return false
}

func verifyBasic(header, user, secret string) bool {
	encoded, found := strings.CutPrefix(header, "Basic ")
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if !found || err != nil {
		return false
	}
	want := user + ":" + secret
	return subtle.ConstantTimeCompare(raw, []byte(want)) == 1
}

func parseTimestamped(value string) (stamp int64, digest string, ok bool) {
	for _, part := range strings.Split(value, ",") {
		key, val, cut := strings.Cut(strings.TrimSpace(part), "=")
		if !cut {
			continue
		}
		switch key {
		case contracts.TimestampKey:
			parsed, err := strconv.ParseInt(val, 10, 64)
			stamp, ok = parsed, err == nil
		case contracts.SignatureKey:
			digest = val
		}
	}
	return stamp, digest, ok && digest != ""
}

func verifyTimestamped(sig Signature, value, secret string) bool {
	stamp, digest, ok := parseTimestamped(value)
	if !ok {
		return false
	}
	skew := sig.Now.Unix() - stamp
	if skew < 0 {
		skew = -skew
	}
	if skew > int64(sig.Window.Seconds()) {
		return false
	}
	return equalHex(mac(secret, []byte(strconv.FormatInt(stamp, 10)+"."), sig.Body), digest)
}

func VerifyWebhookTimestamp(headers map[string]string, now contracts.Instant, window contracts.Span) bool {
	if window <= 0 {
		return true
	}
	for _, key := range []string{"x-github-hook-timestamp", "x-signature-timestamp", "date"} {
		raw := strings.TrimSpace(headers[key])
		if raw == "" {
			continue
		}
		ts, ok := contracts.ParseWebhookTime(raw)
		if !ok {
			return false
		}
		skew := now.Sub(ts)
		if skew < 0 {
			skew = -skew
		}
		return skew <= window
	}
	return true
}

func WebhookSecretRefs(repo contracts.Repository, now contracts.Instant, overlap contracts.Span) []string {
	refs := []string{repo.WebhookSecretRef}
	if repo.PrevSecretRef != "" && repo.SecretRotatedAt != nil && now.Before(repo.SecretRotatedAt.Add(overlap)) {
		refs = append(refs, repo.PrevSecretRef)
	}
	return refs
}

func WithinReplayWindow(seen, now contracts.Instant, window contracts.Span) bool {
	return now.Sub(seen) <= window
}

type payloadShape struct {
	repo, ref, sha, runID, runState string
}

var payloadShapes = map[string]payloadShape{
	"github":       {repo: "repository.full_name", ref: "ref", sha: "after", runID: "workflow_run.id", runState: "workflow_run.conclusion"},
	"gitlab":       {repo: "project.path_with_namespace", ref: "ref", sha: "checkout_sha", runID: "object_attributes.id", runState: "object_attributes.status"},
	"bitbucket":    {repo: "repository.full_name", ref: "push.changes.0.new.name", sha: "push.changes.0.new.target.hash"},
	"gitea":        {repo: "repository.full_name", ref: "ref", sha: "after"},
	"azure-devops": {repo: "resource.repository.name", sha: "resource.refUpdates.0.newObjectId", ref: "resource.refUpdates.0.name"},
	"generic":      {repo: "repository", ref: "ref", sha: "sha", runID: "runId", runState: "state"},
}

func dig(node any, path string) string {
	for _, key := range strings.Split(path, ".") {
		switch typed := node.(type) {
		case map[string]any:
			node = typed[key]
		case []any:
			index, err := strconv.Atoi(key)
			if err != nil || index >= len(typed) {
				return ""
			}
			node = typed[index]
		default:
			return ""
		}
	}
	return scalar(node)
}

func scalar(node any) string {
	switch typed := node.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	}
	return ""
}

func ParseWebhookEvent(spec contracts.ProviderSpec, headers map[string]string, body []byte) (contracts.WebhookEvent, error) {
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		return contracts.WebhookEvent{}, contracts.ErrInvalid
	}
	shape, known := payloadShapes[spec.Type]
	if !known {
		shape = payloadShapes["generic"]
	}
	event := contracts.WebhookEvent{
		Repository: dig(doc, shape.repo), Ref: dig(doc, shape.ref), SHA: dig(doc, shape.sha),
		RunID: dig(doc, shape.runID), RunState: dig(doc, shape.runState),
		EventType:  headers[strings.ToLower(spec.WebhookEventHeader)],
		DeliveryID: headers[strings.ToLower(spec.WebhookDeliveryHeader)],
	}
	return fillEventDefaults(event, doc, body), nil
}

func fillEventDefaults(event contracts.WebhookEvent, doc map[string]any, body []byte) contracts.WebhookEvent {
	if event.EventType == "" {
		event.EventType = dig(doc, "eventType")
	}
	if event.DeliveryID == "" {
		sum := sha256.Sum256(body)
		event.DeliveryID = hex.EncodeToString(sum[:])
	}
	return event
}
