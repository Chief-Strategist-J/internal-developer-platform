package kms

import (
	"context"
	"testing"
)

func TestDevKMSOpensDataSealedByAnEarlierProcess(t *testing.T) {
	ctx := context.Background()
	sealed, err := NewDevKMSClient("master").Encrypt(ctx, "dev://k", []byte("dek"))
	if err != nil {
		t.Fatal(err)
	}
	opened, err := NewDevKMSClient("master").Decrypt(ctx, "dev://k", sealed)
	if err != nil || string(opened) != "dek" {
		t.Fatalf("opened %q, err %v", opened, err)
	}
	if _, err := NewDevKMSClient("other").Decrypt(ctx, "dev://k", sealed); err == nil {
		t.Fatal("a different master key must not open the data")
	}
}
