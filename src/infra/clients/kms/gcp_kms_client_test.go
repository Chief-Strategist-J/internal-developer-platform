package kms

import (
	"encoding/json"
	"net/http"

	"strings"

	"testing"
)

const testAccessToken = "tok-abc"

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

func assertNoLeak(t *testing.T, msg string) {
	t.Helper()
	for _, s := range []string{"dek-material-xyz", testAccessToken} {
		if strings.Contains(msg, s) {
			t.Fatalf("error leaks %q: %s", s, msg)
		}
	}
}
