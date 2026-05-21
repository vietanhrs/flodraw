//go:build integration

package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
	"github.com/vietanhrs/flodraw/services/backend/internal/config"
	"github.com/vietanhrs/flodraw/services/backend/internal/realtime"
	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
	"github.com/vietanhrs/flodraw/services/backend/internal/server"
	"github.com/vietanhrs/flodraw/services/backend/internal/service"
)

const defaultDSN = "postgres://flodraw:flodraw@127.0.0.1:5432/flodraw?sslmode=disable"

// truncatedTables mirrors the repository test list to keep each test
// independent. Order does not matter — CASCADE handles dependents.
var truncatedTables = []string{
	"page_collaboration_updates",
	"page_collaboration_states",
	"page_presence_events",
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

type harness struct {
	pool *pgxpool.Pool
	srv  *httptest.Server
	cfg  *config.Config
	hub  *realtime.Hub
}

func newHarness(t *testing.T) *harness {
	t.Helper()

	dsn := os.Getenv("FLODRAW_TEST_DSN")
	if dsn == "" {
		dsn = defaultDSN
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	require.NoError(t, err)
	require.NoError(t, pool.Ping(context.Background()))
	t.Cleanup(pool.Close)

	for _, table := range truncatedTables {
		_, err := pool.Exec(context.Background(), `TRUNCATE TABLE `+table+` CASCADE`)
		require.NoError(t, err)
	}

	cfg := &config.Config{}
	cfg.Auth.CSRFSecret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" // 32 bytes — tests only
	cfg.Auth.SessionTTL = time.Hour
	cfg.Auth.VerificationTTL = time.Hour
	cfg.Auth.InviteTTL = time.Hour
	cfg.Auth.PasswordMinLen = 8
	cfg.Auth.PersonalTeamName = "Personal"
	cfg.Auth.Cookie = config.CookieConfig{
		Name:     "flodraw_session_test",
		Path:     "/",
		Secure:   false, // httptest uses http://, secure cookies would be dropped
		SameSite: "lax",
	}
	cfg.Auth.Argon2 = config.Argon2Config{
		MemoryKiB:   1024, // small for fast tests
		Iterations:  1,
		Parallelism: 1,
		SaltLen:     16,
		KeyLen:      32,
	}
	cfg.HTTP.PublicOrigin = "http://localhost:5173"

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	csrf := auth.NewCSRF(cfg.Auth.CSRFSecret)
	users := repository.NewUserRepo()
	teams := repository.NewTeamRepo()
	sessions := repository.NewSessionRepo()
	verifs := repository.NewEmailVerificationRepo()

	categories := repository.NewCategoryRepo()
	templates := repository.NewTemplateRepo()
	pages := repository.NewPageRepo()
	folders := repository.NewFolderRepo()
	pageVersions := repository.NewPageVersionRepo()
	publishEvents := repository.NewPagePublishEventRepo()
	collaboration := repository.NewPageCollaborationRepo()

	authSvc := service.NewAuthService(cfg, logger, pool, users, teams, sessions, verifs, csrf)
	verifSvc := service.NewEmailVerificationService(cfg, logger, pool, users, verifs)
	userSvc := service.NewUserService(pool, users, teams)
	categorySvc := service.NewCategoryService(pool, categories)
	templateSvc := service.NewTemplateService(pool, templates, service.NewPreviewHTMLSanitizer())
	pageSvc := service.NewPageService(cfg, logger, pool, pages, folders, pageVersions, publishEvents, templates, users, teams, collaboration)
	folderSvc := service.NewFolderService(pool, folders, pages, users, teams)
	teamSvc := service.NewTeamService(cfg, logger, pool, teams, users)
	authSvc.SetInviteLookup(teamSvc)
	verifSvc.SetInviteAcceptor(teamSvc)

	authorize := func(ctx context.Context, pageID, userID uuid.UUID) (string, error) {
		access, err := pageSvc.ResolvePageAccess(ctx, pageID, userID)
		if err != nil {
			return "", err
		}
		return access.Role, nil
	}
	hub := realtime.NewHub(pool, collaboration, pages, logger, authorize)
	pageSvc.SetRealtimeProbe(hub)

	srv := server.New(cfg, logger, authSvc, verifSvc, userSvc, categorySvc, templateSvc, pageSvc, folderSvc, teamSvc, hub)
	mux := chi.NewRouter()
	srv.Mount(mux)

	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	return &harness{pool: pool, srv: ts, cfg: cfg, hub: hub}
}

func (h *harness) client(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return &http.Client{Jar: jar, Timeout: 5 * time.Second}
}

func (h *harness) do(t *testing.T, c *http.Client, method, path string, body any, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, h.srv.URL+path, reader)
	require.NoError(t, err)
	if reader != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp, raw
}

// decodeAuth parses an AuthResponse body.
type authBody struct {
	User struct {
		ID              string  `json:"id"`
		Email           string  `json:"email"`
		DisplayName     string  `json:"displayName"`
		IsEmailVerified bool    `json:"isEmailVerified"`
		AvatarURL       *string `json:"avatarUrl"`
	} `json:"user"`
	Teams []struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		OwnerUserID string `json:"ownerUserId"`
		Role        string `json:"role"`
	} `json:"teams"`
	IsAdmin *bool `json:"isAdmin,omitempty"`
}

func decodeAuth(t *testing.T, body []byte) authBody {
	t.Helper()
	var out authBody
	require.NoError(t, json.Unmarshal(body, &out))
	return out
}

func TestE2E_SignupCreatesUserPersonalTeamAndSession(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)
	c := h.client(t)

	resp, body := h.do(t, c, http.MethodPost, "/v1/auth/signup", map[string]any{
		"email":       "alice@example.com",
		"password":    "supersecret",
		"displayName": "Alice",
	}, nil)
	must.Equal(http.StatusCreated, resp.StatusCode, "body: %s", body)

	out := decodeAuth(t, body)
	is.Equal("alice@example.com", out.User.Email)
	is.False(out.User.IsEmailVerified, "signup must not auto-verify email/password accounts")
	must.Len(out.Teams, 1, "signup must create a personal team")
	is.Equal("Personal", out.Teams[0].Name)
	is.Equal("owner", out.Teams[0].Role)

	// Session cookie must be set on the response.
	var sessionCookie *http.Cookie
	for _, cookie := range resp.Cookies() {
		if cookie.Name == h.cfg.Auth.Cookie.Name {
			sessionCookie = cookie
			break
		}
	}
	must.NotNil(sessionCookie, "session cookie must be set after signup")
	is.True(sessionCookie.HttpOnly, "session cookie must be HttpOnly")
	is.NotEmpty(sessionCookie.Value)
	is.Positive(sessionCookie.MaxAge)
}

func TestE2E_SignupRejectsShortPassword(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	c := h.client(t)

	resp, body := h.do(t, c, http.MethodPost, "/v1/auth/signup", map[string]any{
		"email":       "short@example.com",
		"password":    "short",
		"displayName": "Short",
	}, nil)
	is.Equal(http.StatusBadRequest, resp.StatusCode)
	is.Contains(string(body), "invalid_input")
}

func TestE2E_SignupRejectsDuplicateEmail(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)
	c := h.client(t)

	resp, _ := h.do(t, c, http.MethodPost, "/v1/auth/signup", map[string]any{
		"email":       "dup@example.com",
		"password":    "supersecret",
		"displayName": "Dup",
	}, nil)
	must.Equal(http.StatusCreated, resp.StatusCode)

	resp, body := h.do(t, h.client(t), http.MethodPost, "/v1/auth/signup", map[string]any{
		"email":       "dup@example.com",
		"password":    "supersecret",
		"displayName": "Dup2",
	}, nil)
	is.Equal(http.StatusConflict, resp.StatusCode)
	is.Contains(string(body), "email_in_use")
}

func TestE2E_LoginWrongPasswordIsGenericUnauthorized(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)
	c := h.client(t)

	resp, _ := h.do(t, c, http.MethodPost, "/v1/auth/signup", map[string]any{
		"email":       "bob@example.com",
		"password":    "supersecret",
		"displayName": "Bob",
	}, nil)
	must.Equal(http.StatusCreated, resp.StatusCode)

	// Wrong password.
	resp, body := h.do(t, h.client(t), http.MethodPost, "/v1/auth/login", map[string]any{
		"email":    "bob@example.com",
		"password": "wrongpassword",
	}, nil)
	is.Equal(http.StatusUnauthorized, resp.StatusCode)
	is.Contains(string(body), "invalid_credentials")

	// Unknown email — same response shape.
	resp, body = h.do(t, h.client(t), http.MethodPost, "/v1/auth/login", map[string]any{
		"email":    "nobody@example.com",
		"password": "anything12",
	}, nil)
	is.Equal(http.StatusUnauthorized, resp.StatusCode)
	is.Contains(string(body), "invalid_credentials")
}

func TestE2E_MeRequiresSession(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	resp, body := h.do(t, h.client(t), http.MethodGet, "/v1/me", nil, nil)
	is.Equal(http.StatusUnauthorized, resp.StatusCode)
	is.Contains(string(body), "unauthorized")
}

func TestE2E_FullAuthFlow(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)
	c := h.client(t)

	// 1. Signup.
	resp, body := h.do(t, c, http.MethodPost, "/v1/auth/signup", map[string]any{
		"email":       "carol@example.com",
		"password":    "supersecret",
		"displayName": "Carol",
	}, nil)
	must.Equal(http.StatusCreated, resp.StatusCode, "signup body: %s", body)

	// 2. /me succeeds because the session cookie is in the jar.
	resp, body = h.do(t, c, http.MethodGet, "/v1/me", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode, "me body: %s", body)
	me := decodeAuth(t, body)
	is.Equal("carol@example.com", me.User.Email)
	must.NotNil(me.IsAdmin)
	is.False(*me.IsAdmin)

	// 3. CSRF token issuance.
	resp, body = h.do(t, c, http.MethodGet, "/v1/auth/csrf", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	var csrf struct{ Token string }
	must.NoError(json.Unmarshal(body, &csrf))
	must.NotEmpty(csrf.Token)

	// 4. Mutating endpoint without X-CSRF-Token → 403.
	resp, _ = h.do(t, c, http.MethodPost, "/v1/auth/logout", nil, nil)
	is.Equal(http.StatusForbidden, resp.StatusCode, "logout without CSRF must be rejected")

	// 5. Mutating endpoint with X-CSRF-Token → 204.
	resp, _ = h.do(t, c, http.MethodPost, "/v1/auth/logout", nil, map[string]string{
		auth.CSRFHeaderName: csrf.Token,
	})
	must.Equal(http.StatusNoContent, resp.StatusCode)

	// 6. /me now returns 401 because session was revoked.
	resp, _ = h.do(t, c, http.MethodGet, "/v1/me", nil, nil)
	is.Equal(http.StatusUnauthorized, resp.StatusCode)

	// 7. Login again with the same credentials.
	resp, body = h.do(t, c, http.MethodPost, "/v1/auth/login", map[string]any{
		"email":    "carol@example.com",
		"password": "supersecret",
	}, nil)
	must.Equal(http.StatusOK, resp.StatusCode, "login body: %s", body)
}

func TestE2E_EmailVerificationFlow(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)
	c := h.client(t)

	resp, body := h.do(t, c, http.MethodPost, "/v1/auth/signup", map[string]any{
		"email":       "dan@example.com",
		"password":    "supersecret",
		"displayName": "Dan",
	}, nil)
	must.Equal(http.StatusCreated, resp.StatusCode, "signup body: %s", body)

	// The signup HTTP response does not surface the verification token by
	// design. Insert a fresh known token directly so we can test the
	// confirm endpoint without spying on the service layer.
	rawToken, hash, err := auth.GenerateSessionToken()
	must.NoError(err)
	_, err = h.pool.Exec(context.Background(),
		`INSERT INTO email_verification_tokens (user_id, email, token_hash, expires_at)
		 SELECT id, email, $1, now() + interval '1 hour' FROM users WHERE email = $2`,
		hash, "dan@example.com")
	must.NoError(err)

	resp, _ = h.do(t, h.client(t), http.MethodPost, "/v1/auth/email/verification/confirm", map[string]any{
		"token": rawToken,
	}, nil)
	is.Equal(http.StatusNoContent, resp.StatusCode)

	resp, body = h.do(t, c, http.MethodGet, "/v1/me", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	me := decodeAuth(t, body)
	is.True(me.User.IsEmailVerified)

	// Re-confirming with the same token → 410 verification_token_consumed.
	resp, body = h.do(t, h.client(t), http.MethodPost, "/v1/auth/email/verification/confirm", map[string]any{
		"token": rawToken,
	}, nil)
	is.Equal(http.StatusGone, resp.StatusCode)
	is.Contains(string(body), "verification_token_consumed")
}

func TestE2E_EmailVerificationDistinguishesStates(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	// Seed a user so we have a valid user_id to attach tokens to.
	resp, _ := h.do(t, h.client(t), http.MethodPost, "/v1/auth/signup", map[string]any{
		"email":       "states@example.com",
		"password":    "supersecret",
		"displayName": "States",
	}, nil)
	must.Equal(http.StatusCreated, resp.StatusCode)

	// Case A: unknown token hash → verification_token_invalid.
	resp, body := h.do(t, h.client(t), http.MethodPost, "/v1/auth/email/verification/confirm", map[string]any{
		"token": "completely-unknown-token-value",
	}, nil)
	is.Equal(http.StatusGone, resp.StatusCode)
	is.Contains(string(body), "verification_token_invalid")

	// Case B: token exists but expired → verification_token_expired.
	expiredRaw, expiredHash, err := auth.GenerateSessionToken()
	must.NoError(err)
	_, err = h.pool.Exec(context.Background(),
		`INSERT INTO email_verification_tokens (user_id, email, token_hash, expires_at)
		 SELECT id, email, $1, now() - interval '1 hour' FROM users WHERE email = $2`,
		expiredHash, "states@example.com")
	must.NoError(err)

	resp, body = h.do(t, h.client(t), http.MethodPost, "/v1/auth/email/verification/confirm", map[string]any{
		"token": expiredRaw,
	}, nil)
	is.Equal(http.StatusGone, resp.StatusCode)
	is.Contains(string(body), "verification_token_expired")

	// Case C: token exists and is already consumed → verification_token_consumed.
	consumedRaw, consumedHash, err := auth.GenerateSessionToken()
	must.NoError(err)
	_, err = h.pool.Exec(context.Background(),
		`INSERT INTO email_verification_tokens (user_id, email, token_hash, expires_at, consumed_at)
		 SELECT id, email, $1, now() + interval '1 hour', now() FROM users WHERE email = $2`,
		consumedHash, "states@example.com")
	must.NoError(err)

	resp, body = h.do(t, h.client(t), http.MethodPost, "/v1/auth/email/verification/confirm", map[string]any{
		"token": consumedRaw,
	}, nil)
	is.Equal(http.StatusGone, resp.StatusCode)
	is.Contains(string(body), "verification_token_consumed")
}
