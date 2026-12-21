/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL TREE LISTING CACHE ADAPTER (V.3 role 11)

 1. Role:
    - Thread-safe bounded TTL cache for repository tree listings keyed by tenant, repository id, and ref.
 2. Invariants:
    - Commit SHA refs live for TreeCacheCommitTTLSeconds; branch refs live for TreeCacheBranchTTLSeconds.
    - Partial listings are never cached; tenants never share keys. Zero inline comments below this header.
*/
package adapters

import (
	"strings"
	"sync"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/ports"
)

const treeCacheKeySeparator = "\x00"

type treeCacheEntry struct {
	listing contracts.TreeListing
	expires contracts.Instant
}

type TreeCacheAdapter struct {
	mu      sync.Mutex
	entries map[string]treeCacheEntry
}

func NewTreeCacheAdapter() *TreeCacheAdapter {
	return &TreeCacheAdapter{entries: make(map[string]treeCacheEntry, contracts.TreeCacheMaxEntries)}
}

func treeScopeKey(s ports.TreeScope) string {
	return strings.Join([]string{s.TenantID, s.RepoID, s.Ref}, treeCacheKeySeparator)
}

func treeCacheTTL(ref string) contracts.Span {
	if contracts.ValidCommitSHA(ref) {
		return contracts.Seconds(contracts.TreeCacheCommitTTLSeconds)
	}
	return contracts.Seconds(contracts.TreeCacheBranchTTLSeconds)
}

func (c *TreeCacheAdapter) Get(scope ports.TreeScope, now contracts.Instant) (contracts.TreeListing, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := treeScopeKey(scope)
	entry, ok := c.entries[key]
	if !ok || !now.Before(entry.expires) {
		delete(c.entries, key)
		return contracts.TreeListing{}, false
	}
	return entry.listing, true
}

func (c *TreeCacheAdapter) Put(scope ports.TreeScope, listing contracts.TreeListing, now contracts.Instant) {
	if listing.Partial {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.evict(now)
	c.entries[treeScopeKey(scope)] = treeCacheEntry{listing: listing, expires: now.Add(treeCacheTTL(scope.Ref))}
}

func (c *TreeCacheAdapter) evict(now contracts.Instant) {
	for key, entry := range c.entries {
		if !now.Before(entry.expires) {
			delete(c.entries, key)
		}
	}
	for len(c.entries) >= contracts.TreeCacheMaxEntries {
		oldest, found := "", false
		for key, entry := range c.entries {
			if !found || entry.expires.Before(c.entries[oldest].expires) {
				oldest, found = key, true
			}
		}
		delete(c.entries, oldest)
	}
}
