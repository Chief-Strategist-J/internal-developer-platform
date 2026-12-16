package kms

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
)

// DevKMSClient is for local development only: each key URI gets a key derived from one master
// secret, so data sealed before a restart still opens afterwards.
type DevKMSClient struct {
	master []byte
	mock   *MockKMSClient
}

func NewDevKMSClient(master string) *DevKMSClient {
	return &DevKMSClient{master: []byte(master), mock: NewMockKMSClient()}
}

func (d *DevKMSClient) ensure(keyURI string) error {
	mac := hmac.New(sha256.New, d.master)
	mac.Write([]byte(keyURI))
	return d.mock.RegisterKey(keyURI, mac.Sum(nil))
}

func (d *DevKMSClient) Encrypt(ctx context.Context, keyURI string, plaintext []byte) ([]byte, error) {
	if err := d.ensure(keyURI); err != nil {
		return nil, err
	}
	return d.mock.Encrypt(ctx, keyURI, plaintext)
}

func (d *DevKMSClient) Decrypt(ctx context.Context, keyURI string, ciphertext []byte) ([]byte, error) {
	if err := d.ensure(keyURI); err != nil {
		return nil, err
	}
	return d.mock.Decrypt(ctx, keyURI, ciphertext)
}
