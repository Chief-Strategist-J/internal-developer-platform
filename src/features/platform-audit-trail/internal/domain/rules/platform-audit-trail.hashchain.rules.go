package rules

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
)

const HashSize = sha256.Size

type Hash [HashSize]byte

type ChainEvent struct {
	TenantID       string         `json:"tenant_id"`
	EventID        string         `json:"event_id"`
	OccurredAtNano int64          `json:"occurred_at_nano"`
	EventType      string         `json:"event_type"`
	Actor          string         `json:"actor"`
	Action         string         `json:"action"`
	TargetType     string         `json:"target_type"`
	TargetID       string         `json:"target_id"`
	Outcome        string         `json:"outcome"`
	Payload        map[string]any `json:"payload"`
}

type Link struct {
	Seq       uint64
	PrevHash  Hash
	Hash      Hash
	Nonce     []byte
	Canonical []byte
}

var (
	ErrChainSeqGap       = errors.New("audit chain: sequence gap or reorder")
	ErrChainPrevMismatch = errors.New("audit chain: prev_hash does not match predecessor")
	ErrChainHashMismatch = errors.New("audit chain: event hash does not match content")
)

func Canonicalize(event ChainEvent) ([]byte, error) {
	return json.Marshal(event)
}

func ChainHash(prev Hash, canonical, nonce []byte) Hash {
	h := sha256.New()
	h.Write(prev[:])
	h.Write(canonical)
	h.Write(nonce)
	var out Hash
	h.Sum(out[:0])
	return out
}

func NextLink(prev Link, canonical, nonce []byte) Link {
	return Link{
		Seq:       prev.Seq + 1,
		PrevHash:  prev.Hash,
		Hash:      ChainHash(prev.Hash, canonical, nonce),
		Nonce:     nonce,
		Canonical: canonical,
	}
}

func VerifyChain(anchor Link, links []Link) error {
	prev := anchor
	for i, l := range links {
		if err := verifyLink(prev, l); err != nil {
			return fmt.Errorf("index %d seq %d: %w", i, l.Seq, err)
		}
		prev = l
	}
	return nil
}

func verifyLink(prev, l Link) error {
	if l.Seq != prev.Seq+1 {
		return ErrChainSeqGap
	}
	if l.PrevHash != prev.Hash {
		return ErrChainPrevMismatch
	}
	if ChainHash(l.PrevHash, l.Canonical, l.Nonce) != l.Hash {
		return ErrChainHashMismatch
	}
	return nil
}
