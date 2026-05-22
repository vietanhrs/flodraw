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
	"net/url"
	"os"
	"sync"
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
	"oauth_states",
	"sessions",
	"user_identities",
	"users",
}

type harness struct {
	pool   *pgxpool.Pool
	srv    *httptest.Server
	cfg    *config.Config
	hub    *realtime.Hub
	emails *recordingVerificationEmailSender
}

type sentVerificationEmail struct {
	ToEmail     string
	DisplayName string
	RawToken    string
}

type recordingVerificationEmailSender struct {
	mu       sync.Mutex
	messages []sentVerificationEmail
}

func (s *recordingVerificationEmailSender) SendVerificationEmail(_ context.Context, toEmail, displayName, rawToken string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messages = append(s.messages, sentVerificationEmail{ToEmail: toEmail, DisplayName: displayName, RawToken: rawToken})
	return nil
}

func (s *recordingVerificationEmailSender) Last(t *testing.T) sentVerificationEmail {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	require.NotEmpty(t, s.messages)
	return s.messages[len(s.messages)-1]
}

type fakeGoogleProvider struct {
	profile service.GoogleProfile
}

func (p *fakeGoogleProvider) AuthCodeURL(state string) string {
	return "https://accounts.google.test/o/oauth2/v2/auth?state=" + url.QueryEscape(state)
}

func (p *fakeGoogleProvider) Exchange(_ context.Context, code string) (*service.GoogleProfile, error) {
	profile := p.profile
	if code == "unverified" {
		profile.EmailVerified = false
	}
	return &profile, nil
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
		Name:          "flodraw_session_test",
		Path:          "/",
		Secure:        false, // httptest uses http://, secure cookies would be dropped
		SameSite:      "lax",
		AllowInsecure: true, // ditto — opt out of the prod cookie-secure guard
	}
	cfg.Auth.Google = config.GoogleOAuthConfig{
		ClientID:             "test-client-id",
		ClientSecret:         "test-client-secret",
		RedirectURL:          "http://api.flodraw.local/v1/auth/google/callback",
		AllowedReturnOrigins: "http://localhost:5173,http://localhost:5174",
		StateTTL:             time.Hour,
	}
	cfg.Auth.Argon2 = config.Argon2Config{
		MemoryKiB:       1024, // small for fast tests
		Iterations:      1,
		Parallelism:     1,
		SaltLen:         16,
		KeyLen:          32,
		HashConcurrency: 1,
	}
	cfg.HTTP.PublicOrigin = "http://localhost:5173"

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	csrf := auth.NewCSRF(cfg.Auth.CSRFSecret, cfg.Auth.CSRFTokenTTL)
	users := repository.NewUserRepo()
	identities := repository.NewUserIdentityRepo()
	teams := repository.NewTeamRepo()
	sessions := repository.NewSessionRepo()
	verifs := repository.NewEmailVerificationRepo()
	oauthStates := repository.NewOAuthStateRepo()

	categories := repository.NewCategoryRepo()
	templates := repository.NewTemplateRepo()
	pages := repository.NewPageRepo()
	folders := repository.NewFolderRepo()
	pageVersions := repository.NewPageVersionRepo()
	publishEvents := repository.NewPagePublishEventRepo()
	collaboration := repository.NewPageCollaborationRepo()

	authSvc := service.NewAuthService(cfg, logger, pool, users, identities, teams, sessions, verifs, oauthStates, csrf)
	authSvc.SetGoogleOAuthProvider(&fakeGoogleProvider{
		profile: service.GoogleProfile{
			Subject: "google-subject-1", Email: "google@example.com", EmailVerified: true,
			Name: "Google User", Picture: "https://lh3.googleusercontent.com/avatar.png",
		},
	})
	emails := &recordingVerificationEmailSender{}
	verifSvc := service.NewEmailVerificationService(cfg, logger, pool, users, verifs, emails)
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

	return &harness{pool: pool, srv: ts, cfg: cfg, hub: hub, emails: emails}
}

func (h *harness) client(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return &http.Client{Jar: jar, Timeout: 5 * time.Second}
}

func (h *harness) redirectClient(t *testing.T) *http.Client {
	t.Helper()
	c := h.client(t)
	c.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return c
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

func oauthStateFromLocation(t *testing.T, location string) string {
	t.Helper()
	u, err := url.Parse(location)
	require.NoError(t, err)
	state := u.Query().Get("state")
	require.NotEmpty(t, state)
	return state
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

	sent := h.emails.Last(t)
	is.Equal("alice@example.com", sent.ToEmail)
	is.Equal("Alice", sent.DisplayName)
	is.NotEmpty(sent.RawToken)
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

func TestE2E_GoogleOAuthCreatesVerifiedUserPersonalTeamAndSession(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)
	c := h.redirectClient(t)

	resp, _ := h.do(t, c, http.MethodGet, "/v1/auth/google/start?returnTo=http://localhost:5173/pages", nil, nil)
	must.Equal(http.StatusFound, resp.StatusCode)
	state := oauthStateFromLocation(t, resp.Header.Get("Location"))

	resp, _ = h.do(t, c, http.MethodGet, "/v1/auth/google/callback?state="+url.QueryEscape(state)+"&code=ok", nil, nil)
	must.Equal(http.StatusFound, resp.StatusCode)
	is.Equal("http://localhost:5173/pages", resp.Header.Get("Location"))

	resp, body := h.do(t, c, http.MethodGet, "/v1/me", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode, "me body: %s", body)
	me := decodeAuth(t, body)
	is.Equal("google@example.com", me.User.Email)
	is.Equal("Google User", me.User.DisplayName)
	is.True(me.User.IsEmailVerified)
	must.Len(me.Teams, 1)
	is.Equal("owner", me.Teams[0].Role)

	var identities int
	must.NoError(h.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM user_identities WHERE provider = 'google' AND provider_subject = 'google-subject-1'`).Scan(&identities))
	is.Equal(1, identities)
}

func TestE2E_GoogleOAuthLinksExistingPasswordUserByVerifiedEmail(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	resp, body := h.do(t, h.client(t), http.MethodPost, "/v1/auth/signup", map[string]any{
		"email": "google@example.com", "password": "supersecret", "displayName": "Existing",
	}, nil)
	must.Equal(http.StatusCreated, resp.StatusCode, "signup body: %s", body)
	existing := decodeAuth(t, body)

	c := h.redirectClient(t)
	resp, _ = h.do(t, c, http.MethodGet, "/v1/auth/google/start?returnTo=http://localhost:5173/pages", nil, nil)
	must.Equal(http.StatusFound, resp.StatusCode)
	state := oauthStateFromLocation(t, resp.Header.Get("Location"))

	resp, _ = h.do(t, c, http.MethodGet, "/v1/auth/google/callback?state="+url.QueryEscape(state)+"&code=ok", nil, nil)
	must.Equal(http.StatusFound, resp.StatusCode)

	resp, body = h.do(t, c, http.MethodGet, "/v1/me", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode, "me body: %s", body)
	me := decodeAuth(t, body)
	is.Equal(existing.User.ID, me.User.ID)
	is.True(me.User.IsEmailVerified)

	var teams int
	must.NoError(h.pool.QueryRow(context.Background(), `SELECT count(*) FROM teams WHERE owner_user_id = $1`, existing.User.ID).Scan(&teams))
	is.Equal(1, teams)
}

func TestE2E_GoogleOAuthDoubleStartForNewEmailCreatesOneUser(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	states := make([]string, 2)
	for i := range states {
		c := h.redirectClient(t)
		resp, _ := h.do(t, c, http.MethodGet, "/v1/auth/google/start?returnTo=http://localhost:5173/pages", nil, nil)
		must.Equal(http.StatusFound, resp.StatusCode)
		states[i] = oauthStateFromLocation(t, resp.Header.Get("Location"))
	}

	var wg sync.WaitGroup
	type callbackResult struct {
		status int
		err    error
	}
	results := make(chan callbackResult, len(states))
	for _, state := range states {
		wg.Add(1)
		go func(state string) {
			defer wg.Done()
			c := h.redirectClient(t)
			req, err := http.NewRequest(http.MethodGet, h.srv.URL+"/v1/auth/google/callback?state="+url.QueryEscape(state)+"&code=ok", nil)
			if err != nil {
				results <- callbackResult{err: err}
				return
			}
			resp, err := c.Do(req)
			if err != nil {
				results <- callbackResult{err: err}
				return
			}
			defer func() { _ = resp.Body.Close() }()
			results <- callbackResult{status: resp.StatusCode}
		}(state)
	}
	wg.Wait()
	close(results)
	for result := range results {
		must.NoError(result.err)
		is.Equal(http.StatusFound, result.status)
	}

	var users, teams, identities int
	must.NoError(h.pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE email = 'google@example.com'`).Scan(&users))
	must.NoError(h.pool.QueryRow(context.Background(), `SELECT count(*) FROM teams WHERE owner_user_id = (SELECT id FROM users WHERE email = 'google@example.com')`).Scan(&teams))
	must.NoError(h.pool.QueryRow(context.Background(), `SELECT count(*) FROM user_identities WHERE provider = 'google' AND provider_subject = 'google-subject-1'`).Scan(&identities))
	is.Equal(1, users)
	is.Equal(1, teams)
	is.Equal(1, identities)
}

func TestE2E_GoogleOAuthRejectsUnverifiedGoogleEmail(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)
	c := h.redirectClient(t)

	resp, _ := h.do(t, c, http.MethodGet, "/v1/auth/google/start?returnTo=http://localhost:5173/login", nil, nil)
	must.Equal(http.StatusFound, resp.StatusCode)
	state := oauthStateFromLocation(t, resp.Header.Get("Location"))

	resp, _ = h.do(t, c, http.MethodGet, "/v1/auth/google/callback?state="+url.QueryEscape(state)+"&code=unverified", nil, nil)
	must.Equal(http.StatusFound, resp.StatusCode)
	location := resp.Header.Get("Location")
	is.Contains(location, "http://localhost:5173/login")
	is.Contains(location, "error=email_not_verified")
}

func TestE2E_GoogleOAuthDeniedRedirectsToAppAndConsumesState(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)
	c := h.redirectClient(t)

	resp, _ := h.do(t, c, http.MethodGet, "/v1/auth/google/start?returnTo=http://localhost:5173/login", nil, nil)
	must.Equal(http.StatusFound, resp.StatusCode)
	state := oauthStateFromLocation(t, resp.Header.Get("Location"))

	resp, _ = h.do(t, c, http.MethodGet, "/v1/auth/google/callback?state="+url.QueryEscape(state)+"&error=access_denied", nil, nil)
	must.Equal(http.StatusFound, resp.StatusCode)
	location := resp.Header.Get("Location")
	is.Contains(location, "http://localhost:5173/login")
	is.Contains(location, "error=oauth_denied")

	resp, body := h.do(t, c, http.MethodGet, "/v1/auth/google/callback?state="+url.QueryEscape(state)+"&code=ok", nil, nil)
	is.Equal(http.StatusBadRequest, resp.StatusCode)
	is.Contains(string(body), "oauth_state_invalid")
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
