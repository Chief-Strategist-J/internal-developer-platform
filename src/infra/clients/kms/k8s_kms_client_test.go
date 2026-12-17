package kms

import (
	"bytes"
	"context"
	"testing"

	"k8s.io/client-go/kubernetes/fake"
)

func TestK8sKMSClient_FailClosedWithoutClient(t *testing.T) {
	client := NewK8sKMSClient(nil, "")
	if _, err := client.Encrypt(context.Background(), "k8s://tenant-a/key", []byte("secret")); err == nil {
		t.Fatalf("expected error when kubernetes client is nil")
	}
}

func TestK8sKMSClient_RoundTripInClusterSecret(t *testing.T) {
	ctx := context.Background()
	cs := fake.NewSimpleClientset()
	client := NewK8sKMSClient(cs, "dev")
	plain := []byte("github-pat-token")
	cipherText, err := client.Encrypt(ctx, "k8s://tenant-a/github", plain)
	if err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}
	opened, err := client.Decrypt(ctx, "k8s://tenant-a/github", cipherText)
	if err != nil {
		t.Fatalf("decrypt failed: %v", err)
	}
	if !bytes.Equal(opened, plain) {
		t.Fatalf("got %q want %q", opened, plain)
	}
}
