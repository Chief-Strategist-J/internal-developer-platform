// Package restv1 checks that a provider may add fields to a webhook without it being rejected.
package restv1

import (
	"testing"
	"time"

	"internal-developer-platform/src/shared/utils"
)

func TestDecodeWebhookAcceptsUnknownFields(t *testing.T) {
	_, herr := decodeWebhookPayloadBytes([]byte(`{"addedByProvider":true}`), time.Now(), utils.IngressMetadata{})
	if herr != nil {
		t.Fatalf("unknown field rejected: %s", herr.msg)
	}
}
