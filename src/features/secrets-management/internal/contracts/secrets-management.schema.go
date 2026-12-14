/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT SCHEMA (V.3 role 03, DC-34, DC-100)

 1. Role:
    - Normalizes and validates every command before any rule, KMS call or write.
 2. Invariants:
    - Paths are trimmed and lower-cased; the size bound is checked before encryption (413 before KMS).
    - Validation errors never echo the secret value.
    - Zero inline comments below this header.
*/
package contracts

import (
	"regexp"
	"strings"
)

const (
	maxIDLength  = 128
	maxRefLength = 255
)

var (
	pathPattern    = regexp.MustCompile(`^[a-z0-9]([a-z0-9._/-]*[a-z0-9])?$`)
	subjectPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?/[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)
)

func bounded(value string, limit int) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || len(trimmed) > limit {
		return "", ErrInvalid
	}
	return trimmed, nil
}

func NormalizeRef(ref SecretRef, cfg Config) (SecretRef, error) {
	tenant, tenantErr := bounded(ref.TenantID, maxIDLength)
	actor, actorErr := bounded(ref.Actor, maxRefLength)
	path, pathErr := bounded(strings.ToLower(ref.Path), cfg.MaxPathLength)
	if tenantErr != nil || actorErr != nil || pathErr != nil || !pathPattern.MatchString(path) {
		return SecretRef{}, ErrInvalid
	}
	ref.TenantID, ref.Path, ref.Actor = tenant, path, actor
	return ref, nil
}

func NormalizeWrite(cmd WriteCommand, cfg Config) (WriteCommand, error) {
	if cmd.Value.Len() > cfg.MaxSecretBytes {
		return cmd, ErrPayloadTooLarge
	}
	if cmd.Value.Len() == 0 {
		return cmd, ErrInvalid
	}
	ref, err := NormalizeRef(cmd.SecretRef, cfg)
	cmd.SecretRef = ref
	return cmd, err
}

func NormalizeAccess(cmd AccessCommand, cfg Config) (AccessCommand, error) {
	subject, subjectErr := bounded(cmd.Subject.Ref, maxRefLength)
	if subjectErr != nil || cmd.Subject.Kind != SubjectServiceAccount || !subjectPattern.MatchString(subject) {
		return cmd, ErrInvalid
	}
	cmd.Subject.Ref = subject
	ref, err := NormalizeRef(cmd.SecretRef, cfg)
	cmd.SecretRef = ref
	return cmd, err
}

func NormalizeKey(cmd KeyCommand) (KeyCommand, error) {
	tenant, tenantErr := bounded(cmd.TenantID, maxIDLength)
	actor, actorErr := bounded(cmd.Actor, maxRefLength)
	uri := strings.TrimSpace(cmd.KeyURI)
	if tenantErr != nil || actorErr != nil || uri == "" {
		return cmd, ErrInvalid
	}
	return KeyCommand{TenantID: tenant, KeyURI: uri, Actor: actor}, nil
}

func NormalizeList(q ListQuery, cfg Config) (ListQuery, error) {
	tenant, err := bounded(q.TenantID, maxIDLength)
	if err != nil {
		return q, err
	}
	if q.Limit <= 0 || q.Limit > cfg.MaxListLimit+1 {
		q.Limit = cfg.MaxListLimit
	}
	q.TenantID = tenant
	return q, nil
}
