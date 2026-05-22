package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestUserService_AdminCache_GetSetAndExpiry exercises the private
// cache helpers directly so we can lock down the S8 fix without
// standing up a fake repo. The cache key is the user id; entries
// expire after adminCacheTTL.
func TestUserService_AdminCache_GetSetAndExpiry(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000_000, 0) // arbitrary fixed instant
	s := &UserService{
		adminCache:    make(map[uuid.UUID]adminCacheEntry),
		adminCacheTTL: 30 * time.Second,
		adminCacheNow: func() time.Time { return now },
	}

	uid := uuid.New()

	// Empty cache: lookup misses.
	if _, ok := s.adminCacheGet(uid); ok {
		t.Fatal("empty cache should miss")
	}

	// Put true. Lookup returns true within TTL.
	s.adminCachePut(uid, true)
	got, ok := s.adminCacheGet(uid)
	require.True(t, ok)
	require.True(t, got)

	// Advance past TTL — entry must be treated as missing.
	now = now.Add(31 * time.Second)
	if _, ok := s.adminCacheGet(uid); ok {
		t.Fatal("entry past TTL must be treated as miss")
	}

	// Re-put false, observe negative cache works too (we cache
	// non-admin to avoid hammering the DB for non-admin users
	// hitting admin routes — the response is the same 403).
	s.adminCachePut(uid, false)
	got, ok = s.adminCacheGet(uid)
	require.True(t, ok)
	require.False(t, got)
}

// TestUserService_InvalidateAdminCache pins the explicit invalidation
// path for future grant/revoke admin-membership mutations.
func TestUserService_InvalidateAdminCache(t *testing.T) {
	t.Parallel()

	s := &UserService{
		adminCache:    make(map[uuid.UUID]adminCacheEntry),
		adminCacheTTL: time.Minute,
		adminCacheNow: time.Now,
	}
	uid := uuid.New()
	s.adminCachePut(uid, true)
	if _, ok := s.adminCacheGet(uid); !ok {
		t.Fatal("entry should be present before invalidate")
	}
	s.InvalidateAdminCache(uid)
	if _, ok := s.adminCacheGet(uid); ok {
		t.Fatal("entry should be gone after invalidate")
	}
}
