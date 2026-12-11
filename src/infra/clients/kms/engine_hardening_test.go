package kms

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fixedClock struct{ at time.Time }

func (f fixedClock) Now() time.Time { return f.at }

type capturingKMS struct {
	inner   *MockKMSClient
	lastDEK []byte
}

func (c *capturingKMS) Encrypt(ctx context.Context, keyURI string, plaintext []byte) ([]byte, error) {
	c.lastDEK = plaintext
	return c.inner.Encrypt(ctx, keyURI, plaintext)
}

func (c *capturingKMS) Decrypt(ctx context.Context, keyURI string, ciphertext []byte) ([]byte, error) {
	dek, err := c.inner.Decrypt(ctx, keyURI, ciphertext)
	c.lastDEK = dek
	return dek, err
}

const testKeyURI = "projects/p/locations/l/keyRings/r/cryptoKeys/k"

func newTestEngine(t *testing.T, clock Clock) (*EnvelopeEncryptionEngine, *capturingKMS) {
	t.Helper()
	m := NewMockKMSClient()
	if err := m.RegisterKey(testKeyURI, make([]byte, 32)); err != nil {
		t.Fatal(err)
	}
	c := &capturingKMS{inner: m}
	return NewEnvelopeEncryptionEngine(c, WithClock(clock)), c
}

func TestEmptyAADRejected(t *testing.T) {
	e, _ := newTestEngine(t, SystemClock{})
	if _, err := e.EncryptSecret(context.Background(), testKeyURI, []byte("x"), ""); !errors.Is(err, ErrAADRequired) {
		t.Fatalf("want ErrAADRequired, got %v", err)
	}
	env, _ := e.EncryptSecret(context.Background(), testKeyURI, []byte("x"), "a")
	env.AdditionalData = ""
	if _, err := e.DecryptSecret(context.Background(), env); !errors.Is(err, ErrAADRequired) {
		t.Fatalf("want ErrAADRequired, got %v", err)
	}
}

func TestAADMismatchRejectedAndRoundTrip(t *testing.T) {
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	e, c := newTestEngine(t, fixedClock{at})
	aad, err := BuildAAD("tenant-a", "secret-1", "3")
	if err != nil {
		t.Fatal(err)
	}
	env, err := e.EncryptSecret(context.Background(), testKeyURI, []byte("s3cret"), aad)
	if err != nil {
		t.Fatal(err)
	}
	if !env.CreatedAt.Equal(at) {
		t.Fatalf("clock not used: %v", env.CreatedAt)
	}
	other, _ := BuildAAD("tenant-b", "secret-1", "3")
	if _, err := e.DecryptSecretBound(context.Background(), env, other); !errors.Is(err, ErrAADMismatch) {
		t.Fatalf("want ErrAADMismatch, got %v", err)
	}
	out, err := e.DecryptSecretBound(context.Background(), env, aad)
	if err != nil || string(out.Plaintext) != "s3cret" {
		t.Fatalf("round trip failed: %v", err)
	}
	assertZero(t, c.lastDEK)
	out.Zeroize()
	assertZero(t, out.Plaintext)
}

func TestEncryptZeroizesDEK(t *testing.T) {
	e, c := newTestEngine(t, SystemClock{})
	if _, err := e.EncryptSecret(context.Background(), testKeyURI, []byte("x"), "aad"); err != nil {
		t.Fatal(err)
	}
	assertZero(t, c.lastDEK)
}

func TestBuildAADRejectsEmptyAndIsUnambiguous(t *testing.T) {
	if _, err := BuildAAD("a", ""); !errors.Is(err, ErrAADRequired) {
		t.Fatal("empty part must be rejected")
	}
	x, _ := BuildAAD("ab", "c")
	y, _ := BuildAAD("a", "bc")
	if x == y {
		t.Fatal("aad must be unambiguous")
	}
}

func assertZero(t *testing.T, b []byte) {
	t.Helper()
	if len(b) == 0 {
		t.Fatal("buffer not captured")
	}
	for _, v := range b {
		if v != 0 {
			t.Fatal("buffer not zeroized")
		}
	}
}
