//go:build integration

package repository_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

const defaultDSN = "postgres://flodraw:flodraw@127.0.0.1:5432/flodraw?sslmode=disable"

// truncatedTables is the set of tables each integration test wipes before
// running. Order does not matter — CASCADE clears dependents.
var truncatedTables = []string{
	"page_collaboration_updates",
	"page_collaboration_states",
	"page_versions",
	"page_publish_events",
	"folder_pages",
	"pages",
	"folders",
	"templates",
	"categories",
	"team_invites",
	"team_members",
	"teams",
	"admins",
	"email_verification_tokens",
	"sessions",
	"user_identities",
	"users",
}

func openTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("FLODRAW_TEST_DSN")
	if dsn == "" {
		dsn = defaultDSN
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	require.NoError(t, err)
	require.NoError(t, pool.Ping(context.Background()))
	t.Cleanup(pool.Close)
	return pool
}

func truncateAll(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	for _, table := range truncatedTables {
		_, err := pool.Exec(ctx, `TRUNCATE TABLE `+table+` CASCADE`)
		require.NoError(t, err, "truncate %s", table)
	}
}

// seedUser inserts a minimal user row and returns it.
func seedUser(t *testing.T, pool *pgxpool.Pool, email string) repository.User {
	t.Helper()
	hash := "fake-hash"
	u, err := repository.NewUserRepo().CreateUser(context.Background(), pool, repository.User{
		Email:        email,
		DisplayName:  "Test " + email,
		PasswordHash: &hash,
	})
	require.NoError(t, err)
	return u
}

func TestUserRepo_CreateAndLookup(t *testing.T) {
	pool := openTestPool(t)
	truncateAll(t, pool)
	is := assert.New(t)
	must := require.New(t)

	users := repository.NewUserRepo()
	created, err := users.CreateUser(context.Background(), pool, repository.User{
		Email:       "alice@example.com",
		DisplayName: "Alice",
	})
	must.NoError(err)
	is.NotEqual(uuid.Nil, created.ID)
	is.Equal("alice@example.com", created.Email)

	byID, err := users.GetUserByID(context.Background(), pool, created.ID)
	must.NoError(err)
	is.Equal(created.ID, byID.ID)

	byEmail, err := users.GetUserByEmail(context.Background(), pool, "ALICE@example.com") // CITEXT
	must.NoError(err)
	is.Equal(created.ID, byEmail.ID)
}

func TestUserRepo_DuplicateEmailReturnsUniqueViolation(t *testing.T) {
	pool := openTestPool(t)
	truncateAll(t, pool)
	is := assert.New(t)
	must := require.New(t)

	users := repository.NewUserRepo()
	_, err := users.CreateUser(context.Background(), pool, repository.User{Email: "bob@example.com", DisplayName: "Bob"})
	must.NoError(err)
	_, err = users.CreateUser(context.Background(), pool, repository.User{Email: "bob@example.com", DisplayName: "Bob 2"})
	is.ErrorIs(err, repository.ErrUniqueViolation)
}

func TestUserRepo_MarkEmailVerified(t *testing.T) {
	pool := openTestPool(t)
	truncateAll(t, pool)
	is := assert.New(t)
	must := require.New(t)

	users := repository.NewUserRepo()
	u := seedUser(t, pool, "carol@example.com")

	now := time.Now().UTC()
	must.NoError(users.MarkEmailVerified(context.Background(), pool, u.ID, now))

	got, err := users.GetUserByID(context.Background(), pool, u.ID)
	must.NoError(err)
	must.NotNil(got.EmailVerifiedAt)
	is.WithinDuration(now, *got.EmailVerifiedAt, time.Second)

	// Second call is a no-op (returns ErrNotFound because WHERE
	// email_verified_at IS NULL matches zero rows on the second pass).
	is.ErrorIs(users.MarkEmailVerified(context.Background(), pool, u.ID, now), repository.ErrNotFound)
}

func TestSessionRepo_LifeCycle(t *testing.T) {
	pool := openTestPool(t)
	truncateAll(t, pool)
	is := assert.New(t)
	must := require.New(t)

	u := seedUser(t, pool, "dan@example.com")
	sessions := repository.NewSessionRepo()
	hash := "deadbeef"
	expires := time.Now().UTC().Add(time.Hour)

	created, err := sessions.CreateSession(context.Background(), pool, u.ID, hash, expires)
	must.NoError(err)
	is.WithinDuration(expires, created.ExpiresAt, time.Second)

	got, err := sessions.GetSessionByTokenHash(context.Background(), pool, hash)
	must.NoError(err)
	is.Equal(created.ID, got.ID)

	revoked, err := sessions.RevokeSession(context.Background(), pool, created.ID, time.Now().UTC())
	must.NoError(err)
	is.True(revoked, "first revoke against an active session must report true")
	_, err = sessions.GetSessionByTokenHash(context.Background(), pool, hash)
	is.ErrorIs(err, repository.ErrNotFound, "revoked sessions must not be returned")
}

func TestSessionRepo_ExpiredSessionIsHidden(t *testing.T) {
	pool := openTestPool(t)
	truncateAll(t, pool)
	is := assert.New(t)
	must := require.New(t)

	u := seedUser(t, pool, "eve@example.com")
	sessions := repository.NewSessionRepo()
	hash := "expired-hash"

	// Insert with expires_at in the past via raw SQL since CreateSession
	// only takes future times.
	_, err := pool.Exec(context.Background(),
		`INSERT INTO sessions (user_id, token_hash, expires_at) VALUES ($1, $2, now() - interval '1 hour')`,
		u.ID, hash)
	must.NoError(err)

	_, err = sessions.GetSessionByTokenHash(context.Background(), pool, hash)
	is.ErrorIs(err, repository.ErrNotFound)
}

func TestTeamRepo_CreateAndListMembership(t *testing.T) {
	pool := openTestPool(t)
	truncateAll(t, pool)
	is := assert.New(t)
	must := require.New(t)

	teams := repository.NewTeamRepo()
	owner := seedUser(t, pool, "fred@example.com")

	// Owner-membership trigger is deferred, so the team + member must land
	// in the same transaction.
	ctx := context.Background()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(ctx) }()

	team, err := teams.CreateTeam(ctx, tx, "Personal", owner.ID, owner.ID)
	must.NoError(err)
	must.NoError(teams.AddMember(ctx, tx, team.ID, owner.ID, "owner"))
	must.NoError(tx.Commit(ctx))

	got, err := teams.ListTeamsForUser(ctx, pool, owner.ID)
	must.NoError(err)
	must.Len(got, 1)
	is.Equal(team.ID, got[0].ID)
	is.Equal("owner", got[0].Role)
	is.Equal(owner.DisplayName, got[0].OwnerDisplayName)
}

func TestTeamRepo_IsAdmin(t *testing.T) {
	pool := openTestPool(t)
	truncateAll(t, pool)
	is := assert.New(t)
	must := require.New(t)

	teams := repository.NewTeamRepo()
	u := seedUser(t, pool, "gail@example.com")

	isAdmin, err := teams.IsAdmin(context.Background(), pool, u.ID)
	must.NoError(err)
	is.False(isAdmin)

	_, err = pool.Exec(context.Background(), `INSERT INTO admins (user_id) VALUES ($1)`, u.ID)
	must.NoError(err)

	isAdmin, err = teams.IsAdmin(context.Background(), pool, u.ID)
	must.NoError(err)
	is.True(isAdmin)
}

func TestEmailVerificationRepo_LifeCycle(t *testing.T) {
	pool := openTestPool(t)
	truncateAll(t, pool)
	is := assert.New(t)
	must := require.New(t)

	u := seedUser(t, pool, "hank@example.com")
	repo := repository.NewEmailVerificationRepo()

	created, err := repo.CreateToken(context.Background(), pool, repository.EmailVerificationToken{
		UserID:    u.ID,
		Email:     u.Email,
		TokenHash: "verif-hash",
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	})
	must.NoError(err)
	is.NotEqual(uuid.Nil, created.ID)

	// GetTokenByHash returns the row regardless of state. The service layer
	// inspects consumed_at / expires_at to decide the stable error code.
	got, err := repo.GetTokenByHash(context.Background(), pool, "verif-hash")
	must.NoError(err)
	is.Equal(created.ID, got.ID)
	is.Nil(got.ConsumedAt)
	is.True(got.ExpiresAt.After(time.Now()))

	must.NoError(repo.MarkConsumed(context.Background(), pool, created.ID, time.Now().UTC()))

	// After consume, the row is still findable but ConsumedAt is set.
	got, err = repo.GetTokenByHash(context.Background(), pool, "verif-hash")
	must.NoError(err)
	must.NotNil(got.ConsumedAt)

	// An unknown hash still returns ErrNotFound.
	_, err = repo.GetTokenByHash(context.Background(), pool, "no-such-hash")
	is.ErrorIs(err, repository.ErrNotFound)
}
