// Package errors checks that decoder messages naming Go types never reach a client, while field errors still do.
package errors

import (
	"encoding/json"
	"testing"
)

func TestRevealsInternals_Decoder(t *testing.T) {
	var out struct{ Count int }
	err := json.Unmarshal([]byte(`{"Count":"x"}`), &out)
	if err == nil || !revealsInternals(err.Error()) {
		t.Fatalf("decoder error exposing Go types must be hidden: %v", err)
	}
	if revealsInternals(`json: unknown field "extra"`) {
		t.Fatal("unknown field message must stay visible")
	}
}
