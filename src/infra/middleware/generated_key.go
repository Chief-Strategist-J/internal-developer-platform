/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PER-PROCESS GENERATED SIGNING KEYS

1. Purpose:
  - Dev/test fallback for signing keys (cursor HMAC, idempotency fingerprint HMAC) when no key is configured.
  - Non-dev startup rejects an unset key in config validation, so this path never runs there.

2. Invariants:
  - Keys come from crypto/rand, live only in memory and are never logged or returned.
*/
package middleware

import (
	"crypto/rand"
	"sync"
)

const generatedKeyBytes = 32

type generatedKey struct {
	once sync.Once
	key  []byte
}

func (g *generatedKey) get() []byte {
	g.once.Do(func() {
		g.key = make([]byte, generatedKeyBytes)
		if _, err := rand.Read(g.key); err != nil {
			panic("crypto/rand unavailable: " + err.Error())
		}
	})
	return g.key
}

var (
	generatedFingerprintKey generatedKey
	generatedCursorKey      generatedKey
)

func processGeneratedKey() []byte {
	return generatedFingerprintKey.get()
}

func cursorSigningKey() []byte {
	if secret := CurrentAPIConfig().Page.CursorSecret; secret != "" {
		return []byte(secret)
	}
	return generatedCursorKey.get()
}
