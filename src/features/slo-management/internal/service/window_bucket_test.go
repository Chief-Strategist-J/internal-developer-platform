package service

import "testing"

func TestValidWindowBucket(t *testing.T) {
	for bucket, want := range map[string]bool{"": true, "20261223T0700": true, "2026-12-23T07:00:00Z": true, "yesterday": false} {
		if got := validWindowBucket(bucket); got != want {
			t.Errorf("validWindowBucket(%q) = %v, want %v", bucket, got, want)
		}
	}
}
