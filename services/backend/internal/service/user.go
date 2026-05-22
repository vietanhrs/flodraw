package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// MeResult is the shape returned by GET /v1/me.
type MeResult struct {
	User    repository.User
	Teams   []repository.UserTeam
	IsAdmin bool
}

// defaultAdminCacheTTL bounds how long an IsAdmin result is cached
// before it's re-fetched from Postgres. Short enough that a demotion
// takes effect within a minute; long enough that requireAdmin doesn't
// hit the DB on every admin-route request.
const defaultAdminCacheTTL = 60 * time.Second

// adminCacheEntry caches IsAdmin results per user with a TTL.
type adminCacheEntry struct {
	isAdmin   bool
	expiresAt time.Time
}

// UserService loads the current user's profile, teams, and admin flag.
//
// adminCache memoises IsAdmin lookups so requireAdmin doesn't hit
// PostgreSQL on every admin-route request. The entry is invalidated on
// TTL expiry; in the worst case a freshly demoted user keeps admin
// access until their cached entry expires (defaultAdminCacheTTL).
type UserService struct {
	pool  *pgxpool.Pool
	users *repository.UserRepo
	teams *repository.TeamRepo

	adminCacheMu  sync.RWMutex
	adminCache    map[uuid.UUID]adminCacheEntry
	adminCacheTTL time.Duration
	adminCacheNow func() time.Time
}

// NewUserService wires the deps.
func NewUserService(pool *pgxpool.Pool, users *repository.UserRepo, teams *repository.TeamRepo) *UserService {
	return &UserService{
		pool:          pool,
		users:         users,
		teams:         teams,
		adminCache:    make(map[uuid.UUID]adminCacheEntry),
		adminCacheTTL: defaultAdminCacheTTL,
		adminCacheNow: time.Now,
	}
}

// IsAdmin reports whether the given user has an admins row. The lookup
// is cached for adminCacheTTL so admin-routed requests don't hit the
// DB on every call. GetMe deliberately calls the underlying repo
// directly (and refreshes the cache) because /v1/me is the one-stop
// "tell me my permissions" endpoint and must reflect the current truth.
func (s *UserService) IsAdmin(ctx context.Context, userID uuid.UUID) (bool, error) {
	if v, ok := s.adminCacheGet(userID); ok {
		return v, nil
	}
	isAdmin, err := s.teams.IsAdmin(ctx, s.pool, userID)
	if err != nil {
		return false, err
	}
	s.adminCachePut(userID, isAdmin)
	return isAdmin, nil
}

// InvalidateAdminCache drops the cached IsAdmin entry for userID.
// Intended for admin-membership mutations (grant / revoke) — call it
// from those code paths so a privilege change takes effect before the
// TTL would otherwise expire.
func (s *UserService) InvalidateAdminCache(userID uuid.UUID) {
	s.adminCacheMu.Lock()
	delete(s.adminCache, userID)
	s.adminCacheMu.Unlock()
}

func (s *UserService) adminCacheGet(userID uuid.UUID) (bool, bool) {
	s.adminCacheMu.RLock()
	entry, ok := s.adminCache[userID]
	s.adminCacheMu.RUnlock()
	if !ok || s.adminCacheNow().After(entry.expiresAt) {
		return false, false
	}
	return entry.isAdmin, true
}

func (s *UserService) adminCachePut(userID uuid.UUID, isAdmin bool) {
	s.adminCacheMu.Lock()
	defer s.adminCacheMu.Unlock()
	s.adminCache[userID] = adminCacheEntry{
		isAdmin:   isAdmin,
		expiresAt: s.adminCacheNow().Add(s.adminCacheTTL),
	}
}

// GetMe returns the user, their teams, and whether they are an admin.
// Refreshes the admin cache as a side effect so the rest of the
// request's admin checks (requireAdmin middleware on follow-up calls)
// see the fresh truth without another DB roundtrip.
//
// The three lookups are independent so they run concurrently via
// errgroup. On a healthy pgxpool that takes ~max(t_user, t_teams,
// t_admin) instead of the sum. The pool is sized for concurrent use,
// and each goroutine acquires its own conn for the duration of its
// query. errgroup cancels the shared ctx on the first error so the
// remaining queries abort quickly.
func (s *UserService) GetMe(ctx context.Context, userID uuid.UUID) (*MeResult, error) {
	var (
		user    repository.User
		teams   []repository.UserTeam
		isAdmin bool
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		u, err := s.users.GetUserByID(gctx, s.pool, userID)
		if err != nil {
			return fmt.Errorf("get user: %w", err)
		}
		user = u
		return nil
	})
	g.Go(func() error {
		t, err := s.teams.ListTeamsForUser(gctx, s.pool, userID)
		if err != nil {
			return fmt.Errorf("list teams: %w", err)
		}
		teams = t
		return nil
	})
	g.Go(func() error {
		a, err := s.teams.IsAdmin(gctx, s.pool, userID)
		if err != nil {
			return fmt.Errorf("check admin: %w", err)
		}
		isAdmin = a
		return nil
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	s.adminCachePut(userID, isAdmin)
	return &MeResult{User: user, Teams: teams, IsAdmin: isAdmin}, nil
}
