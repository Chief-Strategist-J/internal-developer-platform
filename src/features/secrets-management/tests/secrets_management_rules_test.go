package tests

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/domain/machines"
	"internal-developer-platform/src/features/secrets-management/internal/domain/rules"
)

const smtPlain = "hunter2-plaintext-marker"

func TestP001_SecretValueNeverPrints(t *testing.T) {
	v := contracts.NewSecretValue([]byte(smtPlain))
	cmd := contracts.WriteCommand{Value: v}
	hidden := struct{ v contracts.SecretValue }{v}
	var logs bytes.Buffer
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("x", "value", v, "cmd", cmd)
	asJSON, err := json.Marshal(cmd)
	if err != nil {
		t.Fatal(err)
	}
	outputs := []string{logs.String(), string(asJSON), v.String(), fmt.Sprint(&v)}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		outputs = append(outputs, fmt.Sprintf(verb, v), fmt.Sprintf(verb, cmd), fmt.Sprintf(verb, hidden))
	}
	for _, out := range outputs {
		for _, leak := range []string{smtPlain, fmt.Sprintf("%x", smtPlain), "104 117 110", "0x68, 0x75"} {
			if strings.Contains(out, leak) {
				t.Fatalf("P0-01: plaintext leaked: %s", out)
			}
		}
	}
	v.Zeroize()
	if !bytes.Equal(v.Reveal(), make([]byte, len(smtPlain))) {
		t.Fatal("Zeroize must clear the buffer")
	}
}

func TestDC34_WriteValidation(t *testing.T) {
	cfg := contracts.Config{}.WithDefaults()
	write := func(path string, size int) error {
		_, err := contracts.NormalizeWrite(contracts.WriteCommand{
			SecretRef: contracts.SecretRef{TenantID: "t", Path: path, Actor: "a"},
			Value:     contracts.NewSecretValue(make([]byte, size)),
		}, cfg)
		return err
	}
	cases := []struct {
		path string
		size int
		want error
	}{
		{" Team/DB-Password ", cfg.MaxSecretBytes, nil},
		{"a", cfg.MaxSecretBytes + 1, contracts.ErrPayloadTooLarge},
		{"a", 0, contracts.ErrInvalid},
		{"", 1, contracts.ErrInvalid},
		{"/leading", 1, contracts.ErrInvalid},
		{"has space", 1, contracts.ErrInvalid},
		{strings.Repeat("a", cfg.MaxPathLength+1), 1, contracts.ErrInvalid},
	}
	for _, c := range cases {
		if got := write(c.path, c.size); !errors.Is(got, c.want) {
			t.Errorf("path=%q size=%d: got %v want %v", c.path, c.size, got, c.want)
		}
	}
}

func TestP002_DecisionTables(t *testing.T) {
	active := contracts.Secret{State: contracts.StateActive}
	revoked := contracts.Secret{State: contracts.StateRevoked}
	key := contracts.TenantKey{TenantID: "t", State: contracts.StateActive}
	cases := []struct {
		name      string
		got, want error
	}{
		{"bound", rules.DecideRead(active, true), nil},
		{"unbound", rules.DecideRead(active, false), contracts.ErrNotBound},
		{"revoked overrides binding", rules.DecideRead(revoked, true), contracts.ErrRevoked},
		{"own key", rules.CheckTenantKey("t", key), nil},
		{"foreign key", rules.CheckTenantKey("other", key), contracts.ErrKeyBoundary},
		{"disabled key", rules.CheckTenantKey("t", contracts.TenantKey{TenantID: "t"}), contracts.ErrNoTenantKey},
	}
	for _, c := range cases {
		if !errors.Is(c.got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, c.got, c.want)
		}
	}
}

func TestMachine_VersionTransitions(t *testing.T) {
	states := []string{machines.VersionCommitted, machines.VersionActive, machines.VersionDeprecated, machines.VersionRevoked}
	legal := map[string]bool{
		"committed>active": true, "committed>revoked": true,
		"active>deprecated": true, "active>revoked": true, "deprecated>revoked": true,
	}
	for _, from := range states {
		for _, to := range states {
			if _, err := machines.Transition(from, to); (err == nil) != legal[from+">"+to] {
				t.Errorf("%s -> %s: err=%v", from, to, err)
			}
		}
	}
}
