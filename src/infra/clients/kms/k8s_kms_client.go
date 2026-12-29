/*
ALGORITHM & ARCHITECTURE BLUEPRINT: KUBERNETES SECRET KMS ADAPTER

1. Purpose:
  - Implements KMSClientPort backed by real Kubernetes Secret objects (k8s.io/client-go).
  - Generates 32-byte AES-256 keys via crypto/rand on first Encrypt and seals with AES-256-GCM.

2. Invariants:
  - Zero in-memory key caches or hardcoded keys; fails closed when kubernetes.Interface is nil.
  - Zero inline comments inside function bodies (C-01); every function <= 30 lines and <= 5 params.
*/
package kms

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	apperrors "internal-developer-platform/src/shared/errors"
)

const (
	k8sKMSDefaultNamespace = "default"
	k8sKMSSecretPrefix     = "idp-kms-"
	k8sKMSDataKey          = "aes256_key"
	k8sKMSManagedByLabel   = "app.kubernetes.io/managed-by"
	k8sKMSManagedByValue   = "idp-kms"
	k8sKMSKeyBytes         = 32
)

type K8sKMSClient struct {
	k8s       kubernetes.Interface
	namespace string
}

func NewK8sKMSClient(k8s kubernetes.Interface, namespace string) *K8sKMSClient {
	ns := namespace
	if ns == "" {
		ns = k8sKMSDefaultNamespace
	}
	return &K8sKMSClient{k8s: k8s, namespace: ns}
}

func (c *K8sKMSClient) Encrypt(ctx context.Context, keyURI string, plaintext []byte) ([]byte, error) {
	if c == nil || c.k8s == nil {
		return nil, apperrors.NewDownstreamUnavailableError("kubernetes kms client is not configured")
	}
	key, err := c.ensureKey(ctx, keyURI)
	if err != nil {
		return nil, err
	}
	defer Zeroize(key)
	gcm, err := newAESGCM(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, apperrors.NewInternalError("failed to generate kms nonce")
	}
	return gcm.Seal(nonce, nonce, plaintext, []byte(keyURI)), nil
}

func (c *K8sKMSClient) Decrypt(ctx context.Context, keyURI string, ciphertext []byte) ([]byte, error) {
	if c == nil || c.k8s == nil {
		return nil, apperrors.NewDownstreamUnavailableError("kubernetes kms client is not configured")
	}
	key, err := c.fetchKey(ctx, keyURI)
	if err != nil {
		return nil, err
	}
	defer Zeroize(key)
	gcm, err := newAESGCM(key)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	if len(ciphertext) < ns {
		return nil, apperrors.NewValidationError("ciphertext too short")
	}
	plain, err := gcm.Open(nil, ciphertext[:ns], ciphertext[ns:], []byte(keyURI))
	if err != nil {
		return nil, apperrors.NewValidationError("kms decryption failed")
	}
	return plain, nil
}

func (c *K8sKMSClient) ensureKey(ctx context.Context, keyURI string) ([]byte, error) {
	sec, err := c.k8s.CoreV1().Secrets(c.namespace).Get(ctx, k8sKMSSecretName(keyURI), metav1.GetOptions{})
	if err == nil {
		return extractKMSKey(sec)
	}
	if !apierrors.IsNotFound(err) {
		return nil, unavailable(ctx, "failed to read kms key secret", err)
	}
	raw := make([]byte, k8sKMSKeyBytes)
	if _, rErr := io.ReadFull(rand.Reader, raw); rErr != nil {
		return nil, apperrors.NewInternalError("failed to generate kms key")
	}
	created, cErr := c.k8s.CoreV1().Secrets(c.namespace).Create(ctx, buildKMSSecret(c.namespace, k8sKMSSecretName(keyURI), raw), metav1.CreateOptions{})
	if cErr == nil {
		return extractKMSKey(created)
	}
	if apierrors.IsAlreadyExists(cErr) {
		return c.fetchKey(ctx, keyURI)
	}
	return nil, unavailable(ctx, "failed to persist kms key secret", cErr)
}

func unavailable(ctx context.Context, message string, cause error) error {
	instrument.Log(ctx, observability.LogLevelError, message, observability.Field{Key: "reason", Value: string(apierrors.ReasonForError(cause))})
	return apperrors.NewDownstreamUnavailableError(message)
}

func (c *K8sKMSClient) fetchKey(ctx context.Context, keyURI string) ([]byte, error) {
	sec, err := c.k8s.CoreV1().Secrets(c.namespace).Get(ctx, k8sKMSSecretName(keyURI), metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, apperrors.NewNotFoundError("kms key secret not found")
		}
		return nil, unavailable(ctx, "failed to read kms key secret", err)
	}
	return extractKMSKey(sec)
}

func extractKMSKey(sec *corev1.Secret) ([]byte, error) {
	key := sec.Data[k8sKMSDataKey]
	if len(key) != k8sKMSKeyBytes {
		return nil, apperrors.NewValidationError("invalid kms key length in secret")
	}
	return append([]byte(nil), key...), nil
}

func buildKMSSecret(namespace, name string, raw []byte) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels:    map[string]string{k8sKMSManagedByLabel: k8sKMSManagedByValue},
		},
		Data: map[string][]byte{k8sKMSDataKey: raw},
	}
}

func k8sKMSSecretName(keyURI string) string {
	sum := sha256.Sum256([]byte(keyURI))
	return k8sKMSSecretPrefix + hex.EncodeToString(sum[:12])
}

func newAESGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to initialize aes cipher")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to initialize gcm")
	}
	return gcm, nil
}
