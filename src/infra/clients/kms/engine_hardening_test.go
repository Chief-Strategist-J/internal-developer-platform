package kms

import (
	"errors"
	"testing"
	"time"
)

type fixedClock struct{ at time.Time }

func (f fixedClock) Now() time.Time { return f.at }

const testKeyURI = "projects/p/locations/l/keyRings/r/cryptoKeys/k"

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
