/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ONE-TIME LEASE PASSWORD RETRIEVAL (AP-21)

 1. Role:
    - Seals an issued password under a random retrieval token and returns it exactly once to the issuer.
 2. Invariants:
    - Only the token's hash and the sealed password are stored; the database alone cannot open it.
    - A retrieval is deleted when taken, and only the issuer of an active lease may take it.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
)

const retrievalTokenBytes = 32

func retrievalDigest(purpose string, token []byte) []byte {
	sum := sha256.Sum256(append([]byte("idp-lease-"+purpose+"\x00"), token...))
	return sum[:]
}

func retrievalCipher(token []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(retrievalDigest("key", token))
	if err != nil {
		return nil, instrument.Originate(contracts.ErrorType(err), err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	return aead, instrument.Originate(contracts.ErrorType(err), err)
}

func retrievalAAD(tenantID, publicID string) []byte { return []byte(tenantID + "\x00" + publicID) }

func (s *SecretsService) sealRetrieval(ctx context.Context, out *contracts.IssuedLease, password contracts.SecretValue) error {
	raw := make([]byte, retrievalTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return instrument.Originate(contracts.ErrorType(err), err)
	}
	token := []byte(base64.RawURLEncoding.EncodeToString(raw))
	aead, err := retrievalCipher(token)
	if err != nil {
		return err
	}
	now, lease := s.rt.Clock.Now(), out.Lease
	r := contracts.Retrieval{
		TenantID: lease.TenantID, LeaseID: lease.PublicID, TokenHash: retrievalDigest("hash", token),
		Ciphertext: aead.Seal(nil, nil, password.Reveal(), retrievalAAD(lease.TenantID, lease.PublicID)),
		ExpiresAt:  now.Add(contracts.Seconds(s.cfg.RetrievalTTLSeconds)),
	}
	out.RetrievalToken, out.RetrievalExpiresAt = contracts.NewSecretValue(token), r.ExpiresAt
	return s.repo.RunTenant(ctx, lease.TenantID, func(ctx context.Context) error {
		return s.repo.InsertRetrieval(ctx, r, now)
	})
}

func (s *SecretsService) RetrievePassword(ctx context.Context, cmd contracts.RetrieveCommand) (contracts.SecretValue, error) {
	var out contracts.SecretValue
	err := s.observe(ctx, contracts.OpRetrieveLease, func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) (e error) {
			out, e = s.takePassword(ctx, cmd)
			return e
		})
	})
	return out, err
}

func (s *SecretsService) takePassword(ctx context.Context, cmd contracts.RetrieveCommand) (contracts.SecretValue, error) {
	var none contracts.SecretValue
	lease, err := s.repo.LockLease(ctx, cmd.TenantID, cmd.PublicID)
	if err != nil {
		return none, err
	}
	if lease.IssuedBy != cmd.Actor {
		return none, contracts.ErrNotFound
	}
	if lease.State != contracts.LeaseActive {
		return none, contracts.ErrLeaseNotActive
	}
	token := cmd.Token.Reveal()
	sealed, err := s.repo.TakeRetrieval(ctx, cmd.TenantID, cmd.PublicID, retrievalDigest("hash", token), s.rt.Clock.Now())
	if err != nil {
		return none, err
	}
	aead, err := retrievalCipher(token)
	if err != nil {
		return none, err
	}
	plain, err := aead.Open(nil, nil, sealed, retrievalAAD(cmd.TenantID, cmd.PublicID))
	if err != nil {
		return none, instrument.Originate(contracts.ErrorType(err), err)
	}
	return contracts.NewSecretValue(plain), s.audit(ctx, leaseRecord(contracts.EventLeaseRetrieved, lease, cmd.Actor))
}
