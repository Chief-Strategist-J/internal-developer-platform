package kms

import (
	"context"
	"encoding/base64"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	apperrors "internal-developer-platform/src/shared/errors"
)

// Needs KUBECONFIG; reads a key that does not exist and writes nothing.
func TestCluster_DecryptWithMissingKeyIsAFixedInternalError(t *testing.T) {
	kubeconfig := os.Getenv("KUBECONFIG")
	if kubeconfig == "" {
		t.Skip("KUBECONFIG not set")
	}
	cfg, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	require.NoError(t, err)
	engine := NewEnvelopeEncryptionEngine(NewK8sKMSClient(kubernetes.NewForConfigOrDie(cfg), ""))
	blob := base64.StdEncoding.EncodeToString([]byte("unused"))

	_, err = engine.DecryptSecret(context.Background(), &EncryptedEnvelope{
		KeyURI: "missing-" + uuid.NewString(), AdditionalData: "aad", EncryptedDEK: blob, Nonce: blob, Ciphertext: blob,
	})

	var appErr *apperrors.ApplicationError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "INTERNAL_ERROR", appErr.CanonicalCode)
	require.Equal(t, "kms dek decryption failed", appErr.Message)
}
