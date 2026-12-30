/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT IDENTIFIERS (V.3 role 04)

 1. Role:
    - Prefixed random public identifiers, safe for container names, image repositories and file names.
*/
package contracts

import (
	"crypto/rand"
	"encoding/hex"
)

const idBytes = 13

func NewID(prefix string) (string, error) {
	b := make([]byte, idBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b), nil
}
