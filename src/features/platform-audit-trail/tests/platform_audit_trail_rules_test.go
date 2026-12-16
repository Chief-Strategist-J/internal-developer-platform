package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/features/platform-audit-trail/internal/domain/rules"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/ports"
)

func patEvent(verb, status string) contracts.AuditEvent {
	ev := contracts.AuditEvent{}
	ev.Data.Action.Verb = verb
	ev.Data.Outcome.Status = status
	return ev
}

func TestTS04_ClassifyTierDecisionTable(t *testing.T) {
	cases := []struct {
		verb, status string
		want         contracts.Tier
	}{
		{"delete", contracts.OutcomeSuccess, contracts.Tier0},
		{"ACCESS_SECRET", contracts.OutcomeSuccess, contracts.Tier0},
		{"break_glass", contracts.OutcomeSuccess, contracts.Tier0},
		{"read", contracts.OutcomeDenied, contracts.Tier0},
		{"read", contracts.OutcomeSuccess, contracts.Tier1},
		{"list", contracts.OutcomeFailure, contracts.Tier1},
	}
	for _, c := range cases {
		if got := rules.ClassifyTier(patEvent(c.verb, c.status)); got != c.want {
			t.Errorf("%s/%s: got tier %d want %d", c.verb, c.status, got, c.want)
		}
	}
}

const (
	testPAN    = "4111 1111 1111 1111"
	testSSN    = "123-45-6789"
	testJWT    = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abcdefghijk"
	testAWS    = "AKIAIOSFODNN7EXAMPLE"
	testPEM    = "-----BEGIN RSA " + "PRIVATE KEY-----\nMIIEabc\n-----END RSA PRIVATE KEY-----"
	testBearer = "Bearer abcdefghijklmnop12345"
)

func samplePayload() map[string]any {
	return map[string]any{
		"note":   "card " + testPAN + " ssn " + testSSN,
		"auth":   map[string]any{"password": "hunter2", "list": []any{testJWT, testAWS}},
		"header": testBearer,
		"pem":    testPEM,
		"safe":   "hello",
	}
}

func TestRedaction_MasksAllKindsAndLeaksNothing(t *testing.T) {
	res := rules.NewRedactor(nil).Redact(samplePayload())
	out, _ := json.Marshal(res.Payload)
	for _, raw := range []string{testPAN, testSSN, testJWT, testAWS, "hunter2", "MIIEabc", "abcdefghijklmnop12345"} {
		if strings.Contains(string(out), raw) {
			t.Fatalf("raw value leaked: %s", raw)
		}
	}
	if !res.DLP || len(res.Findings) < 6 {
		t.Fatalf("expected DLP findings, got %+v", res.Findings)
	}
	for _, f := range res.Findings {
		if strings.Contains(f.Path, "hunter2") {
			t.Fatal("finding leaks value")
		}
	}
}

func TestRedaction_DeterministicIdempotentAndKeyed(t *testing.T) {
	r := rules.NewRedactor([]byte("test-key"))
	a, b := r.Redact(samplePayload()), r.Redact(samplePayload())
	ja, _ := json.Marshal(a.Payload)
	jb, _ := json.Marshal(b.Payload)
	if string(ja) != string(jb) {
		t.Fatal("not deterministic")
	}
	again := r.Redact(a.Payload)
	jc, _ := json.Marshal(again.Payload)
	if string(ja) != string(jc) || again.DLP {
		t.Fatalf("not idempotent: %s vs %s", ja, jc)
	}
	plain, _ := json.Marshal(rules.NewRedactor(nil).Redact(samplePayload()).Payload)
	if string(plain) == string(ja) {
		t.Fatal("keyed token should differ from plain mask")
	}
}

func TestRedaction_FalsePositivesUntouched(t *testing.T) {
	in := map[string]any{
		"non_luhn":  "4111 1111 1111 1112",
		"uuid":      "41111111-1111-1111-1111-111111111111",
		"ts":        "2026-12-11T10:30:00.123456789Z",
		"epoch_ms":  "1733913000000",
		"count":     float64(42),
		"area_zero": "000-12-3456",
		"free_text": "build 12345 passed",
	}
	res := rules.NewRedactor(nil).Redact(in)
	if res.DLP {
		t.Fatalf("false positive: %+v", res.Findings)
	}
	if out := res.Payload.(map[string]any); out["uuid"] != in["uuid"] || out["non_luhn"] != in["non_luhn"] {
		t.Fatal("payload mutated")
	}
}

func TestRedaction_NestedPathsAndInputNotMutated(t *testing.T) {
	in := map[string]any{"items": []any{map[string]any{"api_key": "xyz"}}}
	res := rules.NewRedactor(nil).Redact(in)
	if len(res.Findings) != 1 || res.Findings[0].Path != "$.items[0].api_key" || res.Findings[0].Kind != rules.KindSecretField {
		t.Fatalf("unexpected findings: %+v", res.Findings)
	}
	if in["items"].([]any)[0].(map[string]any)["api_key"] != "xyz" {
		t.Fatal("input mutated")
	}
}

func TestRedaction_RedactJSON(t *testing.T) {
	r := rules.NewRedactor(nil)
	out, res, err := r.RedactJSON([]byte(`{"password":"p","n":12345678901234567890,"s":"` + testSSN + `"}`))
	if err != nil || !res.DLP {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if strings.Contains(string(out), testSSN) || !strings.Contains(string(out), "12345678901234567890") {
		t.Fatalf("bad output %s", out)
	}
	if _, _, err := r.RedactJSON([]byte(`{`)); err == nil {
		t.Fatal("expected error")
	}
}

const (
	chainLength   = 8
	tamperIndex   = 3
	tenantFixture = "tenant-a"
	nonceFixture  = "nonce"
)

func sampleEvent(i int) rules.ChainEvent {
	return rules.ChainEvent{
		TenantID: tenantFixture, EventID: fmt.Sprintf("evt-%d", i), OccurredAtNano: int64(i),
		EventType: "auth.denied", Actor: "u1", Action: "deny", TargetType: "svc", TargetID: "t",
		Outcome: "denied", Payload: map[string]any{"b": 1, "a": "x"},
	}
}

func buildChain(t *testing.T, n int) (rules.Link, []rules.Link) {
	t.Helper()
	anchor := rules.Link{}
	prev := anchor
	links := make([]rules.Link, 0, n)
	for i := 0; i < n; i++ {
		c, err := rules.Canonicalize(sampleEvent(i))
		if err != nil {
			t.Fatal(err)
		}
		prev = rules.NextLink(prev, c, []byte(nonceFixture))
		links = append(links, prev)
	}
	return anchor, links
}

func TestP002_ChainVerifiesIntact(t *testing.T) {
	anchor, links := buildChain(t, chainLength)
	if err := rules.VerifyChain(anchor, links); err != nil {
		t.Fatal(err)
	}
}

func TestP002_ChainDetectsTamperRemovalReorder(t *testing.T) {
	anchor, links := buildChain(t, chainLength)
	altered := append([]rules.Link(nil), links...)
	altered[tamperIndex].Canonical = append([]byte("x"), altered[tamperIndex].Canonical...)
	removed := append(append([]rules.Link(nil), links[:tamperIndex]...), links[tamperIndex+1:]...)
	swapped := append([]rules.Link(nil), links...)
	swapped[tamperIndex], swapped[tamperIndex+1] = swapped[tamperIndex+1], swapped[tamperIndex]
	cases := map[string]struct {
		in   []rules.Link
		want error
	}{
		"altered": {altered, rules.ErrChainHashMismatch},
		"removed": {removed, rules.ErrChainSeqGap},
		"swapped": {swapped, rules.ErrChainSeqGap},
	}
	for name, c := range cases {
		if err := rules.VerifyChain(anchor, c.in); !errors.Is(err, c.want) {
			t.Fatalf("%s: got %v want %v", name, err, c.want)
		}
	}
}

func TestP002_ChainDetectsRelinkedPrevHash(t *testing.T) {
	anchor, links := buildChain(t, chainLength)
	links[tamperIndex].PrevHash[0] ^= 1
	if err := rules.VerifyChain(anchor, links); !errors.Is(err, rules.ErrChainPrevMismatch) {
		t.Fatalf("got %v", err)
	}
}

func TestP002_CanonicalizeDeterministic(t *testing.T) {
	a, _ := rules.Canonicalize(sampleEvent(1))
	b, _ := rules.Canonicalize(sampleEvent(1))
	if string(a) != string(b) {
		t.Fatal("canonical bytes differ")
	}
	_, l1 := buildChain(t, chainLength)
	_, l2 := buildChain(t, chainLength)
	if l1[chainLength-1].Hash != l2[chainLength-1].Hash {
		t.Fatal("chain head differs across builds")
	}
}

func leafSet(n int) []rules.Hash {
	out := make([]rules.Hash, n)
	for i := range out {
		out[i] = rules.ChainHash(rules.Hash{}, []byte(fmt.Sprint(i)), nil)
	}
	return out
}

func TestP002_MerkleProofsVerifyForAllSizes(t *testing.T) {
	for n := 1; n <= chainLength+3; n++ {
		leaves := leafSet(n)
		root, err := rules.MerkleRoot(leaves)
		if err != nil {
			t.Fatal(err)
		}
		for i := range leaves {
			proof, err := rules.MerkleProof(leaves, i)
			if err != nil || !rules.VerifyProof(leaves[i], proof, root) {
				t.Fatalf("n=%d i=%d proof failed: %v", n, i, err)
			}
		}
	}
}

func TestP002_MerkleRejectsWrongLeafAndRoot(t *testing.T) {
	leaves := leafSet(chainLength)
	root, _ := rules.MerkleRoot(leaves)
	proof, _ := rules.MerkleProof(leaves, tamperIndex)
	if rules.VerifyProof(leaves[tamperIndex+1], proof, root) {
		t.Fatal("wrong leaf accepted")
	}
	leaves[0][0] ^= 1
	changed, _ := rules.MerkleRoot(leaves)
	if changed == root {
		t.Fatal("root unchanged after leaf alteration")
	}
}

func TestP002_MerkleEdgeErrors(t *testing.T) {
	if _, err := rules.MerkleRoot(nil); !errors.Is(err, rules.ErrEmptyBatch) {
		t.Fatal(err)
	}
	if _, err := rules.MerkleProof(leafSet(2), 2); !errors.Is(err, rules.ErrLeafOutOfRange) {
		t.Fatal(err)
	}
}

func TestP002_WormPublisherIsWriteOnce(t *testing.T) {
	ctx := context.Background()
	w := adapters.NewMemoryWormPublisher()
	key := ports.AnchorKey{TenantID: tenantFixture, ToSeq: chainLength}
	a := ports.RootAnchor{Key: key, Root: rules.Hash{1}, LeafCount: chainLength}
	if err := w.Publish(ctx, a); err != nil {
		t.Fatal(err)
	}
	if err := w.Publish(ctx, a); err != nil {
		t.Fatalf("idempotent republish failed: %v", err)
	}
	a.Root = rules.Hash{2}
	if err := w.Publish(ctx, a); !errors.Is(err, ports.ErrWormConflict) {
		t.Fatalf("got %v", err)
	}
	if _, err := w.Get(ctx, ports.AnchorKey{TenantID: "x"}); !errors.Is(err, ports.ErrWormNotFound) {
		t.Fatal(err)
	}
}
