/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITHUB CLIENT CACHE AND LIMITER BOUND TESTS (I-147, R-01)

 1. Role:
    - Verifies the read cache evicts by total byte budget in LRU order and that the tenant limiter table never resets an active tenant.
 2. Invariants:
    - Written but not run in the authoring session; zero sleeps; zero inline comments below this header.
*/
package github

import (
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestReadCacheEvictsByByteBudgetI_147(t *testing.T) {
	rc := newReadCache(time.Minute, 30)
	body := func() rawReply { return rawReply{body: make([]byte, 8)} }
	rc.put("a", body())
	rc.put("b", body())
	rc.put("c", body())
	if _, ok := rc.get("a"); !ok {
		t.Fatal("a evicted early")
	}
	rc.put("d", body())
	if _, ok := rc.get("b"); ok {
		t.Fatal("least recently used entry survived the byte budget")
	}
	if rc.bytes > rc.maxBytes {
		t.Fatalf("bytes %d over budget %d", rc.bytes, rc.maxBytes)
	}
	rc.put("huge", rawReply{body: make([]byte, 64)})
	if _, ok := rc.get("huge"); ok {
		t.Fatal("entry larger than the whole budget was cached")
	}
}

func TestReadCacheReplaceKeepsByteAccountingI_147(t *testing.T) {
	rc := newReadCache(time.Minute, 100)
	rc.put("k", rawReply{body: make([]byte, 10)})
	rc.put("k", rawReply{body: make([]byte, 20)})
	if rc.bytes != replySize("k", rawReply{body: make([]byte, 20)}) || rc.lru.Len() != 1 {
		t.Fatalf("bytes = %d len = %d", rc.bytes, rc.lru.Len())
	}
}

func TestLimiterKeepsActiveTenantAndRejectsAtHardCapR_01(t *testing.T) {
	l := newTenantRateLimiter(5)
	first, err := l.getOrCreate("tenant-0")
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < maxLimiterTenantsHard; i++ {
		if _, err := l.getOrCreate("tenant-" + strconv.Itoa(i)); err != nil {
			t.Fatalf("tenant %d: %v", i, err)
		}
	}
	if _, err := l.getOrCreate("overflow"); !errors.Is(err, ErrLimiterSaturated) {
		t.Fatalf("overflow err = %v", err)
	}
	again, err := l.getOrCreate("tenant-0")
	if err != nil || again != first {
		t.Fatalf("active limiter was reset: %v", err)
	}
}

func TestLimiterEvictsIdleTenantBeforeGrowingR_01(t *testing.T) {
	l := newTenantRateLimiter(5)
	for i := 0; i < maxLimiterTenants; i++ {
		if _, err := l.getOrCreate("tenant-" + strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
	}
	l.lru.Back().Value.(*tenantLimiterEntry).lastUsed = time.Now().Add(-2 * limiterIdleTTL)
	if _, err := l.getOrCreate("fresh"); err != nil {
		t.Fatal(err)
	}
	if l.lru.Len() != maxLimiterTenants {
		t.Fatalf("len = %d", l.lru.Len())
	}
}
