//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
)

// hashOf is a convenience for tests that need to seed team_invites.token_hash
// to a known pre-image (so the test can later use the raw token through the
// HTTP surface).
func hashOf(t *testing.T, raw string) string {
	t.Helper()
	return auth.HashSessionToken(raw)
}

// verifyEmail flips email_verified_at directly via SQL so tests don't have
// to mint and confirm a verification token end-to-end every time.
func verifyEmail(t *testing.T, h *harness, email string) {
	t.Helper()
	_, err := h.pool.Exec(context.Background(),
		`UPDATE users SET email_verified_at = now() WHERE email = $1`, email)
	require.NoError(t, err)
}

// fetchInviteToken pulls the SHA-256 hash from team_invites for the (team,
// email) pair. Tests pre-image with auth.HashSessionToken(rawToken). The
// raw token is only ever returned in-process to the service caller, so
// tests dig into the DB via the same fixture the production mailer would.
func fetchInviteRow(t *testing.T, h *harness, teamID, email string) (id, status string, expiresAtIsAfterNow bool) {
	t.Helper()
	row := h.pool.QueryRow(context.Background(),
		`SELECT id::text, status, expires_at > now() FROM team_invites WHERE team_id = $1 AND email = $2`,
		teamID, email)
	require.NoError(t, row.Scan(&id, &status, &expiresAtIsAfterNow))
	return
}

func TestE2E_InviteRequiresVerifiedEmailOnInviter(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	owner := signupSession(t, h, "owner-unverified@example.com")
	resp, body := h.do(t, owner.client, http.MethodPost,
		"/v1/teams/"+owner.teamID+"/members",
		map[string]any{"email": "guest@example.com", "role": "editor"}, owner.withCSRF())
	is.Equal(http.StatusForbidden, resp.StatusCode, "body: %s", body)
	is.Contains(string(body), "email_not_verified")
}

func TestE2E_InviteRejectsOwnerRole(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	owner := signupSession(t, h, "owner-owner-role@example.com")
	verifyEmail(t, h, "owner-owner-role@example.com")

	resp, body := h.do(t, owner.client, http.MethodPost,
		"/v1/teams/"+owner.teamID+"/members",
		map[string]any{"email": "guest@example.com", "role": "owner"}, owner.withCSRF())
	is.Equal(http.StatusBadRequest, resp.StatusCode, "body: %s", body)
	is.Contains(string(body), "invalid_input")
}

func TestE2E_InviteSucceedsAndIsIdempotentForSameEmail(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	owner := signupSession(t, h, "owner-invite@example.com")
	verifyEmail(t, h, "owner-invite@example.com")

	// First invite → 202, row created with status pending.
	resp, body := h.do(t, owner.client, http.MethodPost,
		"/v1/teams/"+owner.teamID+"/members",
		map[string]any{"email": "guest@example.com", "role": "editor"}, owner.withCSRF())
	is.Equal(http.StatusAccepted, resp.StatusCode, "body: %s", body)

	id1, status, fresh := fetchInviteRow(t, h, owner.teamID, "guest@example.com")
	is.Equal("pending", status)
	is.True(fresh)

	// Second invite with viewer role on the same email refreshes the
	// row in place (same id) and rewrites role per design L186.
	resp, _ = h.do(t, owner.client, http.MethodPost,
		"/v1/teams/"+owner.teamID+"/members",
		map[string]any{"email": "guest@example.com", "role": "viewer"}, owner.withCSRF())
	is.Equal(http.StatusAccepted, resp.StatusCode)

	id2, status, fresh := fetchInviteRow(t, h, owner.teamID, "guest@example.com")
	is.Equal(id1, id2, "re-invite should refresh the existing pending row, not create a new one")
	is.Equal("pending", status)
	is.True(fresh)

	var role string
	require.NoError(t, h.pool.QueryRow(context.Background(),
		`SELECT role FROM team_invites WHERE id = $1`, id2).Scan(&role))
	is.Equal("viewer", role)
}

func TestE2E_ListMembersRequiresMembership(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	owner := signupSession(t, h, "owner-list@example.com")
	stranger := signupSession(t, h, "stranger@example.com")

	resp, body := h.do(t, stranger.client, http.MethodGet,
		"/v1/teams/"+owner.teamID+"/members", nil, nil)
	is.Equal(http.StatusForbidden, resp.StatusCode, "body: %s", body)
}

func TestE2E_ListInvitesIsOwnerOnly(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "owner-list-invites@example.com")
	verifyEmail(t, h, "owner-list-invites@example.com")

	// Owner can list (empty initially).
	resp, body := h.do(t, owner.client, http.MethodGet,
		"/v1/teams/"+owner.teamID+"/invites", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode, "body: %s", body)
	var list struct {
		Invites []map[string]any `json:"invites"`
	}
	must.NoError(json.Unmarshal(body, &list))
	is.Empty(list.Invites)

	// Stranger gets 403.
	stranger := signupSession(t, h, "stranger-invites@example.com")
	resp, _ = h.do(t, stranger.client, http.MethodGet,
		"/v1/teams/"+owner.teamID+"/invites", nil, nil)
	is.Equal(http.StatusForbidden, resp.StatusCode)
}

func TestE2E_ListIncomingInvitesAndAcceptByID(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "owner-incoming@example.com")
	verifyEmail(t, h, "owner-incoming@example.com")
	invitee := signupSession(t, h, "invitee-incoming@example.com")
	verifyEmail(t, h, "invitee-incoming@example.com")

	resp, body := h.do(t, owner.client, http.MethodPost,
		"/v1/teams/"+owner.teamID+"/members",
		map[string]any{"email": "invitee-incoming@example.com", "role": "editor"}, owner.withCSRF())
	must.Equal(http.StatusAccepted, resp.StatusCode, "body: %s", body)

	resp, body = h.do(t, invitee.client, http.MethodGet, "/v1/invites/incoming", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode, "body: %s", body)
	var list struct {
		Invites []struct {
			Invite struct {
				ID     string `json:"id"`
				TeamID string `json:"teamId"`
				Role   string `json:"role"`
			} `json:"invite"`
			Team struct {
				ID   string `json:"id"`
				Name string `json:"name"`
				Role string `json:"role"`
			} `json:"team"`
		} `json:"invites"`
	}
	must.NoError(json.Unmarshal(body, &list))
	must.Len(list.Invites, 1)
	is.Equal(owner.teamID, list.Invites[0].Invite.TeamID)
	is.Equal(owner.teamID, list.Invites[0].Team.ID)
	is.Equal("editor", list.Invites[0].Team.Role)

	resp, body = h.do(t, invitee.client, http.MethodPost,
		"/v1/invites/"+list.Invites[0].Invite.ID+"/accept", nil, invitee.withCSRF())
	is.Equal(http.StatusOK, resp.StatusCode, "body: %s", body)

	resp, body = h.do(t, invitee.client, http.MethodGet, "/v1/invites/incoming", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode, "body: %s", body)
	must.NoError(json.Unmarshal(body, &list))
	is.Empty(list.Invites)

	resp, body = h.do(t, invitee.client, http.MethodGet, "/v1/me", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode, "body: %s", body)
	var me struct {
		Teams []struct {
			ID               string `json:"id"`
			Role             string `json:"role"`
			OwnerDisplayName string `json:"ownerDisplayName"`
		} `json:"teams"`
	}
	must.NoError(json.Unmarshal(body, &me))
	is.Len(me.Teams, 2)
	foundInvitedTeam := false
	for _, team := range me.Teams {
		if team.ID == owner.teamID {
			foundInvitedTeam = true
			is.Equal("editor", team.Role)
			is.Equal("owner-incoming@example.com", team.OwnerDisplayName)
		}
	}
	is.True(foundInvitedTeam)
}

func TestE2E_CancelInvite(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "owner-cancel@example.com")
	verifyEmail(t, h, "owner-cancel@example.com")

	resp, _ := h.do(t, owner.client, http.MethodPost,
		"/v1/teams/"+owner.teamID+"/members",
		map[string]any{"email": "cancelme@example.com", "role": "editor"}, owner.withCSRF())
	must.Equal(http.StatusAccepted, resp.StatusCode)

	inviteID, _, _ := fetchInviteRow(t, h, owner.teamID, "cancelme@example.com")
	resp, _ = h.do(t, owner.client, http.MethodDelete,
		"/v1/teams/"+owner.teamID+"/invites/"+inviteID, nil, owner.withCSRF())
	is.Equal(http.StatusNoContent, resp.StatusCode)

	_, status, _ := fetchInviteRow(t, h, owner.teamID, "cancelme@example.com")
	is.Equal("cancelled", status)

	// Cancelling again → 409 invite_not_pending.
	resp, body := h.do(t, owner.client, http.MethodDelete,
		"/v1/teams/"+owner.teamID+"/invites/"+inviteID, nil, owner.withCSRF())
	is.Equal(http.StatusConflict, resp.StatusCode, "body: %s", body)
	is.Contains(string(body), "invite_not_pending")
}

func TestE2E_DeclineInviteIsPublicByToken(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "owner-decline@example.com")
	verifyEmail(t, h, "owner-decline@example.com")

	// Issue invite, then snag the raw token by re-issuing through the
	// service via a direct DB read trick: we don't have the raw token
	// from the HTTP response, so we issue a token directly with a known
	// raw value bound to the same hash.
	rawToken, hash := "declineraw", hashOf(t, "declineraw")
	_, err := h.pool.Exec(context.Background(),
		`INSERT INTO team_invites (team_id, email, role, token_hash, invited_by, expires_at)
		 SELECT $1, 'decline@example.com', 'editor', $2, owner_user_id, now() + interval '1 hour'
		 FROM teams WHERE id = $1`,
		owner.teamID, hash)
	must.NoError(err)

	// Decline without a session at all — uses a brand-new client.
	c := h.client(t)
	resp, body := h.do(t, c, http.MethodPost, "/v1/invites/decline",
		map[string]any{"token": rawToken}, nil)
	is.Equal(http.StatusNoContent, resp.StatusCode, "body: %s", body)

	// Re-declining surfaces 409 invite_not_pending.
	resp, body = h.do(t, c, http.MethodPost, "/v1/invites/decline",
		map[string]any{"token": rawToken}, nil)
	is.Equal(http.StatusConflict, resp.StatusCode, "body: %s", body)
}

func TestE2E_AcceptInviteJoinsTeam(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "owner-accept@example.com")
	verifyEmail(t, h, "owner-accept@example.com")

	// Pre-create the invitee account so we can sign them in for accept.
	invitee := signupSession(t, h, "invitee-accept@example.com")
	verifyEmail(t, h, "invitee-accept@example.com")

	// Issue invite via direct INSERT so we know the raw token.
	rawToken, hash := "acceptraw", hashOf(t, "acceptraw")
	_, err := h.pool.Exec(context.Background(),
		`INSERT INTO team_invites (team_id, email, role, token_hash, invited_by, expires_at)
		 SELECT $1, 'invitee-accept@example.com', 'editor', $2, owner_user_id, now() + interval '1 hour'
		 FROM teams WHERE id = $1`,
		owner.teamID, hash)
	must.NoError(err)

	resp, body := h.do(t, invitee.client, http.MethodPost, "/v1/invites/accept",
		map[string]any{"token": rawToken}, invitee.withCSRF())
	is.Equal(http.StatusOK, resp.StatusCode, "body: %s", body)
	var team struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &team))
	is.Equal(owner.teamID, team.ID)

	// invitee's /me now lists two teams (personal + joined).
	resp, body = h.do(t, invitee.client, http.MethodGet, "/v1/me", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	var me struct {
		Teams []struct {
			ID   string `json:"id"`
			Role string `json:"role"`
		} `json:"teams"`
	}
	must.NoError(json.Unmarshal(body, &me))
	is.Len(me.Teams, 2)
}

func TestE2E_AcceptInviteEmailMismatch(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "owner-mismatch@example.com")
	verifyEmail(t, h, "owner-mismatch@example.com")

	otherUser := signupSession(t, h, "other-mismatch@example.com")
	verifyEmail(t, h, "other-mismatch@example.com")

	rawToken, hash := "mismatchraw", hashOf(t, "mismatchraw")
	_, err := h.pool.Exec(context.Background(),
		`INSERT INTO team_invites (team_id, email, role, token_hash, invited_by, expires_at)
		 SELECT $1, 'someone-else@example.com', 'editor', $2, owner_user_id, now() + interval '1 hour'
		 FROM teams WHERE id = $1`,
		owner.teamID, hash)
	must.NoError(err)

	resp, body := h.do(t, otherUser.client, http.MethodPost, "/v1/invites/accept",
		map[string]any{"token": rawToken}, otherUser.withCSRF())
	is.Equal(http.StatusBadRequest, resp.StatusCode, "body: %s", body)
	is.Contains(string(body), "invite_email_mismatch")
}

func TestE2E_UpdateMemberRoleAndRemoveMember(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "owner-role@example.com")
	verifyEmail(t, h, "owner-role@example.com")
	invitee := signupSession(t, h, "invitee-role@example.com")
	verifyEmail(t, h, "invitee-role@example.com")

	// Bring the invitee into owner's team via direct DB.
	_, err := h.pool.Exec(context.Background(),
		`INSERT INTO team_members (team_id, user_id, role)
		 SELECT $1, id, 'editor' FROM users WHERE email = $2`,
		owner.teamID, "invitee-role@example.com")
	must.NoError(err)

	// PATCH role editor → viewer.
	resp, body := h.do(t, owner.client, http.MethodPatch,
		"/v1/teams/"+owner.teamID+"/members/"+invitee.userID,
		map[string]any{"role": "viewer"}, owner.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode, "body: %s", body)
	is.Contains(string(body), `"role":"viewer"`)

	// Cannot demote owner.
	resp, body = h.do(t, owner.client, http.MethodPatch,
		"/v1/teams/"+owner.teamID+"/members/"+owner.userID,
		map[string]any{"role": "viewer"}, owner.withCSRF())
	is.Equal(http.StatusBadRequest, resp.StatusCode, "body: %s", body)

	// DELETE invitee.
	resp, _ = h.do(t, owner.client, http.MethodDelete,
		"/v1/teams/"+owner.teamID+"/members/"+invitee.userID, nil, owner.withCSRF())
	is.Equal(http.StatusNoContent, resp.StatusCode)

	// Owner cannot remove themselves through this endpoint.
	resp, _ = h.do(t, owner.client, http.MethodDelete,
		"/v1/teams/"+owner.teamID+"/members/"+owner.userID, nil, owner.withCSRF())
	is.Equal(http.StatusBadRequest, resp.StatusCode)
}

func TestE2E_SignupInviteTokenExpired(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "owner-expired@example.com")
	verifyEmail(t, h, "owner-expired@example.com")

	rawToken, hash := "expiredraw", hashOf(t, "expiredraw")
	_, err := h.pool.Exec(context.Background(),
		`INSERT INTO team_invites (team_id, email, role, token_hash, invited_by, expires_at)
		 SELECT $1, 'invitee-expired@example.com', 'editor', $2, owner_user_id, now() - interval '1 hour'
		 FROM teams WHERE id = $1`,
		owner.teamID, hash)
	must.NoError(err)

	resp, body := h.do(t, h.client(t), http.MethodPost, "/v1/auth/signup", map[string]any{
		"email":       "invitee-expired@example.com",
		"password":    "supersecret",
		"displayName": "Invitee",
		"inviteToken": rawToken,
	}, nil)
	// Per design L179: 400, not 410 (the accept-endpoint 410 contract).
	is.Equal(http.StatusBadRequest, resp.StatusCode, "body: %s", body)
	is.Contains(string(body), "invite_token_expired")
}

func TestE2E_SignupInviteNotPending(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "owner-cancelled@example.com")
	verifyEmail(t, h, "owner-cancelled@example.com")

	rawToken, hash := "cancelledraw", hashOf(t, "cancelledraw")
	_, err := h.pool.Exec(context.Background(),
		`INSERT INTO team_invites (team_id, email, role, token_hash, invited_by, expires_at, status, cancelled_at)
		 SELECT $1, 'invitee-cancelled@example.com', 'editor', $2, owner_user_id, now() + interval '1 hour', 'cancelled', now()
		 FROM teams WHERE id = $1`,
		owner.teamID, hash)
	must.NoError(err)

	resp, body := h.do(t, h.client(t), http.MethodPost, "/v1/auth/signup", map[string]any{
		"email":       "invitee-cancelled@example.com",
		"password":    "supersecret",
		"displayName": "Invitee",
		"inviteToken": rawToken,
	}, nil)
	// Per design L179: 400, not 409 (the accept-endpoint 409 contract).
	is.Equal(http.StatusBadRequest, resp.StatusCode, "body: %s", body)
	is.Contains(string(body), "invite_not_pending")
}

func TestE2E_SignupInviteClaimMismatch(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "owner-claim@example.com")
	verifyEmail(t, h, "owner-claim@example.com")

	rawToken, hash := "claimraw", hashOf(t, "claimraw")
	_, err := h.pool.Exec(context.Background(),
		`INSERT INTO team_invites (team_id, email, role, token_hash, invited_by, expires_at)
		 SELECT $1, 'expected@example.com', 'editor', $2, owner_user_id, now() + interval '1 hour'
		 FROM teams WHERE id = $1`,
		owner.teamID, hash)
	must.NoError(err)

	resp, body := h.do(t, h.client(t), http.MethodPost, "/v1/auth/signup", map[string]any{
		"email":       "different@example.com", // different from the invite email
		"password":    "supersecret",
		"displayName": "Different",
		"inviteToken": rawToken,
	}, nil)
	is.Equal(http.StatusBadRequest, resp.StatusCode, "body: %s", body)
	is.Contains(string(body), "invite_email_mismatch")

	// User row must NOT have been created.
	var n int
	must.NoError(h.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM users WHERE email = $1`, "different@example.com").Scan(&n))
	is.Equal(0, n)
}
