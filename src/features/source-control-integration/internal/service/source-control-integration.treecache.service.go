/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL TREE LISTING CACHE

 1. Role:
    - Short-lived in-memory cache of repository tree listings keyed by tenant, repository id and ref, so repeated Dockerfile and service page loads do not re-walk the provider tree.
 2. Invariants:
    - A commit sha ref is immutable and lives for the commit TTL; a branch name ref lives only for the short branch TTL. Partial listings are never stored. Entries are bounded by TreeCacheMaxEntries and tenants never share a key. Zero inline comments below this header.
*/
package service

import (
	"strings"
	"sync"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

const treeCacheKeySeparator = "\x00"

type treeCacheEntry struct {
	listing contracts.TreeListing
	expires contracts.Instant
}

type treeCache struct {
	mu      sync.Mutex
	entries map[string]treeCacheEntry
}

func newTreeCache() *treeCache {
	return &treeCache{entries: make(map[string]treeCacheEntry, contracts.TreeCacheMaxEntries)}
}

type treeScope struct {
	tenantID string
	repoID   string
	ref      string
}

func (s treeScope) key() string {
	return strings.Join([]string{s.tenantID, s.repoID, s.ref}, treeCacheKeySeparator)
}

func treeCacheTTL(ref string) contracts.Span {
	if contracts.ValidCommitSHA(ref) {
		return contracts.Seconds(contracts.TreeCacheCommitTTLSeconds)
	}
	return contracts.Seconds(contracts.TreeCacheBranchTTLSeconds)
}

func (c *treeCache) get(scope treeScope, now contracts.Instant) (contracts.TreeListing, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := scope.key()
	entry, ok := c.entries[key]
	if !ok || !now.Before(entry.expires) {
		delete(c.entries, key)
		return contracts.TreeListing{}, false
	}
	return entry.listing, true
}

func (c *treeCache) put(scope treeScope, listing contracts.TreeListing, now contracts.Instant) {
	if listing.Partial {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.evict(now)
	c.entries[scope.key()] = treeCacheEntry{listing: listing, expires: now.Add(treeCacheTTL(scope.ref))}
}

func (c *treeCache) evict(now contracts.Instant) {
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
