package kms

import (
	"crypto/subtle"
	"strconv"
	"strings"

	"internal-developer-platform/src/shared/errors"
)

var (
	ErrAADRequired = errors.NewValidationError("additional authenticated data is required")
	ErrAADMismatch = errors.NewValidationError("additional authenticated data does not match envelope binding")
)

func BuildAAD(parts ...string) (string, error) {
	if len(parts) == 0 {
		return "", ErrAADRequired
	}
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			return "", ErrAADRequired
		}
		b.WriteString(strconv.Itoa(len(p)))
		b.WriteByte(':')
		b.WriteString(p)
	}
	return b.String(), nil
}

func aadEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
