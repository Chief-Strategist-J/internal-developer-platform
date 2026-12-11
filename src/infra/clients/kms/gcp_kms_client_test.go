package kms

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"internal-developer-platform/src/infra/clients/resilience"
)

const testAccessToken = "tok-abc"

func newGCPTestClient(t *testing.T, h http.HandlerFunc, timeout time.Duration) *GCPKMSClient {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	res := resilience.DefaultResilienceConfig()
	res.MaxRetries = 3
	res.BackoffBase = time.Millisecond
	res.BackoffMax = 2 * time.Millisecond
	res.RetryMaxBudgetRatio = 1
	c, err := NewGCPKMSClient(GCPKMSConfig{BaseURL: srv.URL, RequestTimeout: timeout, MaxResponseBytes: 1 << 16, Resilience: res},
		oauth2.StaticTokenSource(&oauth2.Token{AccessToken: testAccessToken}))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func echoHandler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testAccessToken {
			t.Errorf("missing bearer")
		}
		var in map[string][]byte
		_ = json.NewDecoder(r.Body).Decode(&in)
		key := "plaintext"
		if strings.HasSuffix(r.URL.Path, ":encrypt") {
			key = "ciphertext"
			in["plaintext"] = append([]byte("w:"), in["plaintext"]...)
			in["ciphertext"] = in["plaintext"]
		} else {
			in["plaintext"] = in["ciphertext"][2:]
		}
		_ = json.NewEncoder(w).Encode(map[string][]byte{key: in[key]})
	}
}

func TestGCPWrapUnwrapRoundTrip(t *testing.T) {
	c := newGCPTestClient(t, echoHandler(t), time.Second)
	ct, err := c.Encrypt(context.Background(), testKeyURI, []byte("dek"))
	if err != nil {
		t.Fatal(err)
	}
	pt, err := c.Decrypt(context.Background(), testKeyURI, ct)
	if err != nil || string(pt) != "dek" {
		t.Fatalf("got %q %v", pt, err)
	}
}

func TestGCP4xxNotRetriedAndNoLeak(t *testing.T) {
	var n int32
	c := newGCPTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&n, 1)
		http.Error(w, "echo of dek-material-xyz and "+testAccessToken, http.StatusForbidden)
	}, time.Second)
	_, err := c.Encrypt(context.Background(), testKeyURI, []byte("dek-material-xyz"))
	if err == nil || atomic.LoadInt32(&n) != 1 {
		t.Fatalf("want single failing call, err=%v n=%d", err, n)
	}
	assertNoLeak(t, err.Error())
}

func TestGCP5xxRetriedThenSucceeds(t *testing.T) {
	var n int32
	ok := echoHandler(t)
	c := newGCPTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&n, 1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		ok(w, r)
	}, time.Second)
	if _, err := c.Encrypt(context.Background(), testKeyURI, []byte("dek")); err != nil || n != 3 {
		t.Fatalf("err=%v n=%d", err, n)
	}
}

func TestGCP5xxExhaustsRetries(t *testing.T) {
	var n int32
	c := newGCPTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&n, 1)
		w.WriteHeader(http.StatusTooManyRequests)
	}, time.Second)
	if _, err := c.Decrypt(context.Background(), testKeyURI, []byte("c")); err == nil || atomic.LoadInt32(&n) != 3 {
		t.Fatalf("err=%v n=%d", err, n)
	}
}

func TestGCPTimeout(t *testing.T) {
	c := newGCPTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}, 30*time.Millisecond)
	_, err := c.Encrypt(context.Background(), testKeyURI, []byte("dek-material-xyz"))
	if err == nil {
		t.Fatal("want timeout error")
	}
	assertNoLeak(t, err.Error())
}

func TestGCPRejectsBadKeyURIAndConfig(t *testing.T) {
	c := newGCPTestClient(t, echoHandler(t), time.Second)
	for _, k := range []string{"", "/abs", "a/../b", "a?x=1"} {
		if _, err := c.Encrypt(context.Background(), k, []byte("x")); err == nil {
			t.Fatalf("key %q accepted", k)
		}
	}
	if _, err := NewGCPKMSClient(GCPKMSConfig{}, nil); err == nil {
		t.Fatal("empty config accepted")
	}
}

func assertNoLeak(t *testing.T, msg string) {
	t.Helper()
	for _, s := range []string{"dek-material-xyz", testAccessToken} {
		if strings.Contains(msg, s) {
			t.Fatalf("error leaks %q: %s", s, msg)
		}
	}
}
