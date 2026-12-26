// Package ids builds identifiers that cannot be guessed and do not collide across instances (DAT-001.08).
package ids

import (
	"crypto/rand"
	"encoding/hex"
)

func Hex(numBytes int) string {
	b := make([]byte, numBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
