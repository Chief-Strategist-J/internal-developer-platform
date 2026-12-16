package rules

import (
	"crypto/sha256"
	"errors"
)

const (
	merkleLeafPrefix byte = 0x00
	merkleNodePrefix byte = 0x01
	siblingPairWidth      = 2
)

var (
	ErrEmptyBatch     = errors.New("audit merkle: empty leaf batch")
	ErrLeafOutOfRange = errors.New("audit merkle: leaf index out of range")
)

type ProofStep struct {
	Sibling     Hash
	SiblingLeft bool
}

func hashLeaf(leaf Hash) Hash {
	return sha256.Sum256(append([]byte{merkleLeafPrefix}, leaf[:]...))
}

func hashNode(left, right Hash) Hash {
	buf := append([]byte{merkleNodePrefix}, left[:]...)
	return sha256.Sum256(append(buf, right[:]...))
}

func leafLevel(leaves []Hash) []Hash {
	level := make([]Hash, len(leaves))
	for i, l := range leaves {
		level[i] = hashLeaf(l)
	}
	return level
}

func levelUp(level []Hash) []Hash {
	next := make([]Hash, 0, (len(level)+1)/siblingPairWidth)
	for i := 0; i < len(level); i += siblingPairWidth {
		if i+1 == len(level) {
			next = append(next, level[i])
			continue
		}
		next = append(next, hashNode(level[i], level[i+1]))
	}
	return next
}

func MerkleRoot(leaves []Hash) (Hash, error) {
	if len(leaves) == 0 {
		return Hash{}, ErrEmptyBatch
	}
	level := leafLevel(leaves)
	for len(level) > 1 {
		level = levelUp(level)
	}
	return level[0], nil
}

func MerkleProof(leaves []Hash, index int) ([]ProofStep, error) {
	if len(leaves) == 0 {
		return nil, ErrEmptyBatch
	}
	if index < 0 || index >= len(leaves) {
		return nil, ErrLeafOutOfRange
	}
	var proof []ProofStep
	level := leafLevel(leaves)
	for len(level) > 1 {
		if sib := index ^ 1; sib < len(level) {
			proof = append(proof, ProofStep{Sibling: level[sib], SiblingLeft: index%siblingPairWidth == 1})
		}
		index /= siblingPairWidth
		level = levelUp(level)
	}
	return proof, nil
}

func VerifyProof(leaf Hash, proof []ProofStep, root Hash) bool {
	cur := hashLeaf(leaf)
	for _, step := range proof {
		if step.SiblingLeft {
			cur = hashNode(step.Sibling, cur)
		} else {
			cur = hashNode(cur, step.Sibling)
		}
	}
	return cur == root
}
