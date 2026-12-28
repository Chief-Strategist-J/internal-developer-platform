/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT KMS KEY WRAP ADAPTER (V.3 role 11, P0-01, P0-02, I-173)

 1. Role:
    - Implements KeyWrap over the shared EnvelopeEncryptionEngine; AAD is tenant, path and version.
 2. Invariants:
    - Retries and timeouts belong to the injected KMS client, not here (R-01).
    - A missing KMS client fails closed. Engine error text is not propagated.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/kms"
	"internal-developer-platform/src/infra/observability/instrument"
	apperrors "internal-developer-platform/src/shared/errors"
)

type KMSKeyWrap struct {
	engine *kms.EnvelopeEncryptionEngine
}

func NewKMSKeyWrap(client kms.KMSClientPort) *KMSKeyWrap {
	if client == nil {
		return &KMSKeyWrap{}
	}
	return &KMSKeyWrap{engine: kms.NewEnvelopeEncryptionEngine(client)}
}

func additionalData(b ports.Binding) (string, error) {
	return kms.BuildAAD(b.TenantID, b.Path, strconv.Itoa(b.Version))
}

func (a *KMSKeyWrap) Seal(ctx context.Context, keyURI string, value contracts.SecretValue, binding ports.Binding) (contracts.Envelope, error) {
	var out contracts.Envelope
	err := instrument.HelperSpan(ctx, contracts.FeatureName+".keywrap.seal", func(ctx context.Context) error {
		aad, err := additionalData(binding)
		if err != nil || a.engine == nil {
			return keyFailure(contracts.ErrKeyUnavailable, err)
		}
		env, err := a.engine.EncryptSecret(ctx, keyURI, value.Reveal(), aad)
		if err != nil {
			return keyFailure(contracts.ErrKeyUnavailable, err)
		}
		out, err = decodeEnvelope(env)
		return err
	})
	return out, err
}

func keyFailure(kind, cause error) error {
	if cause != nil {
		kind = fmt.Errorf("%w: %T", kind, cause)
	}
	return instrument.Originate(contracts.ErrorType(kind), kind)
}

func decodeEnvelope(env *kms.EncryptedEnvelope) (contracts.Envelope, error) {
	dek, dekErr := base64.StdEncoding.DecodeString(env.EncryptedDEK)
	nonce, nonceErr := base64.StdEncoding.DecodeString(env.Nonce)
	ciphertext, cipherErr := base64.StdEncoding.DecodeString(env.Ciphertext)
	if dekErr != nil || nonceErr != nil || cipherErr != nil {
		return contracts.Envelope{}, keyFailure(contracts.ErrTampered, errors.Join(dekErr, nonceErr, cipherErr))
	}
	return contracts.Envelope{Algorithm: string(env.Algorithm), KeyURI: env.KeyURI, EncryptedDEK: dek, Nonce: nonce, Ciphertext: ciphertext}, nil
}

func engineEnvelope(e contracts.Envelope, aad string) *kms.EncryptedEnvelope {
	return &kms.EncryptedEnvelope{
		Algorithm:      kms.EnvelopeAlgorithm(e.Algorithm),
		KeyURI:         e.KeyURI,
		EncryptedDEK:   base64.StdEncoding.EncodeToString(e.EncryptedDEK),
		Nonce:          base64.StdEncoding.EncodeToString(e.Nonce),
		Ciphertext:     base64.StdEncoding.EncodeToString(e.Ciphertext),
		AdditionalData: aad,
	}
}

func (a *KMSKeyWrap) Open(ctx context.Context, envelope contracts.Envelope, binding ports.Binding) (contracts.SecretValue, error) {
	var out contracts.SecretValue
	err := instrument.HelperSpan(ctx, contracts.FeatureName+".keywrap.open", func(ctx context.Context) error {
		aad, err := additionalData(binding)
		if err != nil || a.engine == nil {
			return keyFailure(contracts.ErrKeyUnavailable, err)
		}
		payload, err := a.engine.DecryptSecretBound(ctx, engineEnvelope(envelope, aad), aad)
		if apperrors.IsDownstreamUnavailableError(err) {
			return keyFailure(contracts.ErrKeyUnavailable, err)
		}
		if err != nil {
			return keyFailure(contracts.ErrTampered, err)
		}
		defer payload.Zeroize()
		out = contracts.NewSecretValue(payload.Plaintext)
		return nil
	})
	return out, err
}
