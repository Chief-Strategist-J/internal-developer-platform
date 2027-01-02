package kms

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"io"

	"internal-developer-platform/src/shared/errors"
)

const dekSize = 32

type EnvelopeEncryptionEngine struct {
	kmsClient KMSClientPort
	clock     Clock
}

type EngineOption func(*EnvelopeEncryptionEngine)

func WithClock(clock Clock) EngineOption {
	return func(e *EnvelopeEncryptionEngine) {
		if clock != nil {
			e.clock = clock
		}
	}
}

func NewEnvelopeEncryptionEngine(kmsClient KMSClientPort, opts ...EngineOption) *EnvelopeEncryptionEngine {
	e := &EnvelopeEncryptionEngine{kmsClient: kmsClient, clock: SystemClock{}}
	for _, opt := range opts {
		opt(e)
	}
	return e
}

func (e *EnvelopeEncryptionEngine) EncryptSecret(ctx context.Context, keyURI string, plaintext []byte, additionalData string) (*EncryptedEnvelope, error) {
	if err := validateEncryptInput(keyURI, plaintext, additionalData); err != nil {
		return nil, err
	}

	dek, err := generateRandomBytes(dekSize, "failed to generate cryptographic dek: ")
	if err != nil {
		return nil, err
	}
	defer Zeroize(dek)
	nonce, ciphertext, err := sealEnvelopePayload(dek, plaintext, additionalData)
	if err != nil {
		return nil, err
	}
	encryptedDEK, err := e.kmsClient.Encrypt(ctx, keyURI, dek)
	if err != nil {
		return nil, errors.NewDownstreamUnavailableError("kms dek encryption failed: " + err.Error())
	}

	return e.buildEncryptedEnvelope(keyURI, additionalData, encryptedDEK, nonce, ciphertext), nil
}

func validateEncryptInput(keyURI string, plaintext []byte, additionalData string) error {
	if len(plaintext) == 0 {
		return errors.NewValidationError("plaintext secret cannot be empty")
	}
	if keyURI == "" {
		return errors.NewValidationError("kms key uri cannot be empty")
	}
	if additionalData == "" {
		return ErrAADRequired
	}
	return nil
}

func (e *EnvelopeEncryptionEngine) buildEncryptedEnvelope(keyURI string, additionalData string, encryptedDEK []byte, nonce []byte, ciphertext []byte) *EncryptedEnvelope {
	return &EncryptedEnvelope{
		Algorithm:      AlgorithmAES256GCM,
		KeyURI:         keyURI,
		EncryptedDEK:   base64.StdEncoding.EncodeToString(encryptedDEK),
		Nonce:          base64.StdEncoding.EncodeToString(nonce),
		Ciphertext:     base64.StdEncoding.EncodeToString(ciphertext),
		AdditionalData: additionalData,
		CreatedAt:      e.clock.Now().UTC(),
	}
}

func (e *EnvelopeEncryptionEngine) DecryptSecret(ctx context.Context, env *EncryptedEnvelope) (*DecryptedPayload, error) {
	if env == nil {
		return nil, errors.NewValidationError("encrypted envelope cannot be nil")
	}
	if env.KeyURI == "" {
		return nil, errors.NewValidationError("envelope key uri cannot be empty")
	}
	if env.AdditionalData == "" {
		return nil, ErrAADRequired
	}

	encryptedDEK, nonce, ciphertext, err := decodeEnvelopeFields(env)
	if err != nil {
		return nil, err
	}

	dek, err := e.kmsClient.Decrypt(ctx, env.KeyURI, encryptedDEK)
	// A wrong or missing key never decrypts on retry; it is our fault, and the KMS text stays out of the answer.
	if errors.IsValidationError(err) || errors.IsNotFoundError(err) {
		return nil, errors.NewInternalError("kms dek decryption failed")
	}
	if err != nil {
		return nil, errors.NewDownstreamUnavailableError("kms dek decryption failed: " + err.Error())
	}

	defer Zeroize(dek)

	plaintext, err := openEnvelopePayload(dek, nonce, ciphertext, env.AdditionalData)
	if err != nil {
		return nil, err
	}

	return &DecryptedPayload{Plaintext: plaintext, KeyURI: env.KeyURI}, nil
}

func (e *EnvelopeEncryptionEngine) DecryptSecretBound(ctx context.Context, env *EncryptedEnvelope, expectedAAD string) (*DecryptedPayload, error) {
	if expectedAAD == "" {
		return nil, ErrAADRequired
	}
	if env == nil || !aadEqual(env.AdditionalData, expectedAAD) {
		return nil, ErrAADMismatch
	}
	return e.DecryptSecret(ctx, env)
}

func generateRandomBytes(size int, errPrefix string) ([]byte, error) {
	buf := make([]byte, size)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return nil, errors.NewConflictError(errPrefix + err.Error())
	}
	return buf, nil
}

func createGCM(dek []byte, errSuffix string) (cipher.AEAD, error) {
	block, err := aes.NewCipher(dek)
	if err != nil {
		return nil, errors.NewConflictError("failed to create cipher block" + errSuffix + err.Error())
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errors.NewConflictError("failed to create gcm" + errSuffix + err.Error())
	}
	return gcm, nil
}

func sealEnvelopePayload(dek []byte, plaintext []byte, additionalData string) ([]byte, []byte, error) {
	gcm, err := createGCM(dek, ": ")
	if err != nil {
		return nil, nil, err
	}
	nonce, err := generateRandomBytes(gcm.NonceSize(), "failed to generate nonce: ")
	if err != nil {
		return nil, nil, err
	}
	return nonce, gcm.Seal(nil, nonce, plaintext, []byte(additionalData)), nil
}

func decodeEnvelopeFields(env *EncryptedEnvelope) ([]byte, []byte, []byte, error) {
	encryptedDEK, err := base64.StdEncoding.DecodeString(env.EncryptedDEK)
	if err != nil {
		return nil, nil, nil, errors.NewValidationError("malformed base64 encrypted dek")
	}
	nonce, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil {
		return nil, nil, nil, errors.NewValidationError("malformed base64 nonce")
	}
	ciphertext, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil {
		return nil, nil, nil, errors.NewValidationError("malformed base64 ciphertext")
	}
	return encryptedDEK, nonce, ciphertext, nil
}

func openEnvelopePayload(dek []byte, nonce []byte, ciphertext []byte, additionalData string) ([]byte, error) {
	if len(dek) != dekSize {
		return nil, errors.NewValidationError("decrypted dek has invalid length")
	}
	gcm, err := createGCM(dek, " from dek: ")
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, errors.NewValidationError("invalid nonce size")
	}
	plaintext, err := gcm.Open(nil, nonce, ciphertext, []byte(additionalData))
	if err != nil {
		return nil, errors.NewValidationError("envelope payload authentication or decryption failed")
	}
	return plaintext, nil
}
