/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OB v4.0 VALUE SNAPSHOTS & REDACTION (OB-41, OB-42, OB-80)

 1. Role:
    - Records sanitized value snapshots as span events ("snapshot.<point>") at depth D3.
    - Enforces data-class redaction: public/internal truncated, personal HMAC-hashed, secret omitted.
 2. Invariants:
    - Snapshots are skipped below D3 to bound telemetry volume.
    - Zero inline comments below this header.
*/
package instrument

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type DataClass string

const (
	DataClassPublic   DataClass = "public"
	DataClassInternal DataClass = "internal"
	DataClassPersonal DataClass = "personal"
	DataClassSecret   DataClass = "secret"
)

type SnapshotField struct {
	Key   string
	Value any
	Class DataClass
}

const maxSnapshotValueLen = 256

// Per-process until SetSnapshotHMACKey: hashes then do not match across replicas or restarts.
var hmacKey = randomKey()

func randomKey() []byte {
	key := make([]byte, sha256.Size)
	_, _ = rand.Read(key)
	return key
}

// SetSnapshotHMACKey is called once at boot, before requests are served.
func SetSnapshotHMACKey(key string) {
	if key != "" {
		hmacKey = []byte(key)
	}
}

func redactValue(val any, class DataClass) (string, bool) {
	if class == DataClassSecret {
		return "", false
	}
	raw := fmt.Sprintf("%v", val)
	if class == DataClassPersonal {
		mac := hmac.New(sha256.New, hmacKey)
		_, _ = mac.Write([]byte(raw))
		return "hmac:" + hex.EncodeToString(mac.Sum(nil))[:16], true
	}
	if len(raw) > maxSnapshotValueLen {
		return raw[:maxSnapshotValueLen] + "...(truncated)", true
	}
	return raw, true
}

func Snapshot(ctx context.Context, point string, fields ...SnapshotField) {
	if ActiveDepth(ctx) < D3 {
		return
	}
	attrs := make([]attribute.KeyValue, 0, len(fields))
	for _, f := range fields {
		if redacted, ok := redactValue(f.Value, f.Class); ok {
			attrs = append(attrs, attribute.String(f.Key, redacted))
		}
	}
	trace.SpanFromContext(ctx).AddEvent("snapshot."+point, trace.WithAttributes(attrs...))
}
