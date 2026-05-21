//go:build integration

package server_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"

	"github.com/vietanhrs/flodraw/services/backend/internal/realtime"
)

// collabWSURL returns the ws:// URL for the page's collaboration endpoint.
func collabWSURL(h *harness, pageID string) string {
	return strings.Replace(h.srv.URL, "http://", "ws://", 1) + "/v1/pages/" + pageID + "/collaboration"
}

// sessionHeader builds a single RFC-6265-shaped Cookie header from a
// session client's cookie jar. websocket.Dial does not consult cookie
// jars on its own, so we copy cookies manually.
func sessionHeader(t *testing.T, h *harness, u *userSession, pageID string) http.Header {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, h.srv.URL+"/v1/pages/"+pageID+"/collaboration", nil)
	require.NoError(t, err)
	hdr := http.Header{}
	if cookies := u.client.Jar.Cookies(req.URL); len(cookies) > 0 {
		parts := make([]string, 0, len(cookies))
		for _, c := range cookies {
			parts = append(parts, c.Name+"="+c.Value)
		}
		hdr.Set("Cookie", strings.Join(parts, "; "))
	}
	return hdr
}

// dialCollab opens a websocket connection to the collaboration endpoint
// for pageID, carrying the session cookie from u.client's jar. The Origin
// header is left unset on purpose: coder/websocket does not require it on
// server side when missing, which mirrors how non-browser clients connect.
func dialCollab(t *testing.T, h *harness, u *userSession, pageID string) *websocket.Conn {
	t.Helper()
	hdr := sessionHeader(t, h, u, pageID)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, collabWSURL(h, pageID), &websocket.DialOptions{HTTPHeader: hdr})
	require.NoError(t, err, "ws dial; resp: %+v", resp)
	t.Cleanup(func() { _ = conn.Close(websocket.StatusNormalClosure, "test done") })
	return conn
}

// readServerMessage decodes the next ServerMessage envelope or fails the test.
func readServerMessage(t *testing.T, conn *websocket.Conn) realtime.ServerMessage {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	mt, raw, err := conn.Read(ctx)
	require.NoError(t, err)
	require.Equal(t, websocket.MessageText, mt)
	var msg realtime.ServerMessage
	require.NoError(t, json.Unmarshal(raw, &msg))
	return msg
}

// writeClientMessage sends a ClientMessage envelope.
func writeClientMessage(t *testing.T, conn *websocket.Conn, msg realtime.ClientMessage) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	raw, err := json.Marshal(msg)
	require.NoError(t, err)
	require.NoError(t, conn.Write(ctx, websocket.MessageText, raw))
}

// makePage creates a blank page in the user's personal team and returns its id.
func makePage(t *testing.T, h *harness, u *userSession) string {
	t.Helper()
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": u.teamID}, u.withCSRF())
	require.Equal(t, http.StatusCreated, resp.StatusCode, "body: %s", body)
	var page struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(body, &page))
	return page.ID
}

func TestE2E_Collaboration_RequiresSession(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	// Build a no-cookie client and try to upgrade.
	c := h.client(t)
	wsURL := strings.Replace(h.srv.URL, "http://", "ws://", 1) + "/v1/pages/" + "00000000-0000-0000-0000-000000000000" + "/collaboration"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, resp, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPClient: c})
	is.Error(err, "unauthenticated upgrade must fail")
	must.NotNil(resp, "dial without session should still produce an HTTP response")
	is.Equal(http.StatusUnauthorized, resp.StatusCode)
}

func TestE2E_Collaboration_JoinAndDocUpdateBroadcast(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "owner-collab@example.com")
	pageID := makePage(t, h, owner)

	// First connection: owner joins.
	c1 := dialCollab(t, h, owner, pageID)
	writeClientMessage(t, c1, realtime.ClientMessage{Type: realtime.MsgTypeJoin, DisplayName: "Owner"})

	joined := readServerMessage(t, c1)
	is.Equal(realtime.MsgTypeJoined, joined.Type)
	is.NotEmpty(joined.ConnectionID)
	is.Equal("owner", joined.Role)

	// Followed by presence-list (empty — no other peers yet).
	presence := readServerMessage(t, c1)
	is.Equal(realtime.MsgTypePresenceList, presence.Type)
	is.Empty(presence.Presences, "no other peers expected at this point")

	// Second connection: same user opens another tab. Server must broadcast
	// the new presence as an awareness frame to the first connection.
	c2 := dialCollab(t, h, owner, pageID)
	writeClientMessage(t, c2, realtime.ClientMessage{Type: realtime.MsgTypeJoin, DisplayName: "OwnerTab2"})

	// c2 receives its own joined + presence-list (with c1 already in).
	j2 := readServerMessage(t, c2)
	must.Equal(realtime.MsgTypeJoined, j2.Type)
	pl2 := readServerMessage(t, c2)
	must.Equal(realtime.MsgTypePresenceList, pl2.Type)
	is.Len(pl2.Presences, 1)
	is.Equal(joined.ConnectionID, pl2.Presences[0].ConnectionID)

	// c1 receives an awareness frame about c2 joining.
	aw := readServerMessage(t, c1)
	is.Equal(realtime.MsgTypeAwareness, aw.Type)
	is.Equal(j2.ConnectionID, aw.ConnectionID)

	// c1 sends a doc-update; c2 must receive it.
	updateBytes := []byte{0x01, 0x02, 0x03, 0x04}
	writeClientMessage(t, c1, realtime.ClientMessage{
		Type:           realtime.MsgTypeDocUpdate,
		Update:         base64.StdEncoding.EncodeToString(updateBytes),
		ClientUpdateID: "update-1",
	})
	ack := readServerMessage(t, c1)
	is.Equal(realtime.MsgTypeDocAck, ack.Type)
	is.Equal("update-1", ack.ClientUpdateID)
	must.NotNil(ack.UpdateID)

	docMsg := readServerMessage(t, c2)
	is.Equal(realtime.MsgTypeDocUpdate, docMsg.Type)
	is.Equal(owner.userID, docMsg.UserID)
	got, err := base64.StdEncoding.DecodeString(docMsg.Update)
	must.NoError(err)
	is.Equal(updateBytes, got)
	must.NotNil(docMsg.UpdateID)
	is.Positive(*docMsg.UpdateID)

	// Peers are told when a collaborator leaves so presence can be removed.
	must.NoError(c2.Close(websocket.StatusNormalClosure, "leaving"))
	leave := readServerMessage(t, c1)
	is.Equal(realtime.MsgTypeAwareness, leave.Type)
	is.Equal(j2.ConnectionID, leave.ConnectionID)
	is.Equal(json.RawMessage("null"), leave.Awareness)

	// Update is persisted in page_collaboration_updates.
	var count int
	row := h.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM page_collaboration_updates WHERE page_id = $1`, pageID)
	must.NoError(row.Scan(&count))
	is.Equal(1, count)
}

func TestE2E_Collaboration_ProjectsSnapshotForPublishedPage(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "project-published@example.com")
	pageID := makePage(t, h, owner)

	resp, body := h.do(t, owner.client, http.MethodPost, "/v1/pages/"+pageID+"/publish",
		map[string]any{"slug": "projected-published"}, owner.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode, "body: %s", body)

	c1 := dialCollab(t, h, owner, pageID)
	writeClientMessage(t, c1, realtime.ClientMessage{Type: realtime.MsgTypeJoin})
	_ = readServerMessage(t, c1) // joined
	_ = readServerMessage(t, c1) // presence-list

	snapshot := json.RawMessage("{\"backgroundColor\":\"#123456\",\"paddingX\":24,\"paddingY\":32,\"rows\":[{\"id\":\"projected-row\"}]}")
	preview := "<!doctype html><html><body>projected realtime snapshot</body></html>"
	writeClientMessage(t, c1, realtime.ClientMessage{
		Type:           realtime.MsgTypeDocUpdate,
		Update:         base64.StdEncoding.EncodeToString([]byte{0x10, 0x20, 0x30}),
		ClientUpdateID: "project-published",
		PageData:       snapshot,
		PreviewHTML:    &preview,
	})
	ack := readServerMessage(t, c1)
	must.Equal(realtime.MsgTypeDocAck, ack.Type)
	is.Equal("project-published", ack.ClientUpdateID)

	must.Eventually(func() bool {
		var data string
		_ = h.pool.QueryRow(context.Background(),
			"SELECT page_data::text FROM pages WHERE id = $1", pageID).Scan(&data)
		return strings.Contains(data, "projected-row")
	}, 2*time.Second, 25*time.Millisecond)

	resp, body = h.do(t, h.client(t), http.MethodGet, "/v1/public/pages/projected-published", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode, "body: %s", body)
	var got struct {
		PageData        json.RawMessage `json:"pageData"`
		PageDataVersion int             `json:"pageDataVersion"`
		PreviewHTML     *string         `json:"previewHtml"`
	}
	must.NoError(json.Unmarshal(body, &got))
	is.Contains(string(got.PageData), "projected-row")
	is.Greater(got.PageDataVersion, 1)
	if is.NotNil(got.PreviewHTML) {
		is.Contains(*got.PreviewHTML, "projected realtime snapshot")
	}
}

func TestE2E_Collaboration_ReplaysHistoryOnJoin(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "replay@example.com")
	pageID := makePage(t, h, owner)

	// Seed two updates by joining once and sending them.
	c1 := dialCollab(t, h, owner, pageID)
	writeClientMessage(t, c1, realtime.ClientMessage{Type: realtime.MsgTypeJoin})
	_ = readServerMessage(t, c1) // joined
	_ = readServerMessage(t, c1) // presence-list

	writeClientMessage(t, c1, realtime.ClientMessage{
		Type: realtime.MsgTypeDocUpdate, Update: base64.StdEncoding.EncodeToString([]byte{0xAA}),
	})
	writeClientMessage(t, c1, realtime.ClientMessage{
		Type: realtime.MsgTypeDocUpdate, Update: base64.StdEncoding.EncodeToString([]byte{0xBB}),
	})
	// Wait until persistence committed (poll DB instead of sleeping blindly).
	must.Eventually(func() bool {
		var n int
		_ = h.pool.QueryRow(context.Background(),
			`SELECT count(*) FROM page_collaboration_updates WHERE page_id = $1`, pageID).Scan(&n)
		return n == 2
	}, 2*time.Second, 25*time.Millisecond)

	// Close c1 and open c2 from a different tab — it must replay the
	// two persisted updates after the joined envelope.
	_ = c1.Close(websocket.StatusNormalClosure, "")

	c2 := dialCollab(t, h, owner, pageID)
	writeClientMessage(t, c2, realtime.ClientMessage{Type: realtime.MsgTypeJoin})
	joined := readServerMessage(t, c2)
	must.Equal(realtime.MsgTypeJoined, joined.Type)

	// Next two messages must be the replayed updates, in order.
	m1 := readServerMessage(t, c2)
	m2 := readServerMessage(t, c2)
	is.Equal(realtime.MsgTypeDocUpdate, m1.Type)
	is.Equal(realtime.MsgTypeDocUpdate, m2.Type)
	got1, _ := base64.StdEncoding.DecodeString(m1.Update)
	got2, _ := base64.StdEncoding.DecodeString(m2.Update)
	is.Equal([]byte{0xAA}, got1)
	is.Equal([]byte{0xBB}, got2)
}

func TestE2E_Collaboration_RejectsViewer(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "owner-viewer@example.com")
	viewer := signupSession(t, h, "viewer-rejected@example.com")
	// Owner must be verified to invite; viewer must be verified to accept.
	verifyEmail(t, h, "owner-viewer@example.com")
	verifyEmail(t, h, "viewer-rejected@example.com")

	// Invite viewer into owner's team as 'viewer'.
	resp, _ := h.do(t, owner.client, http.MethodPost, "/v1/teams/"+owner.teamID+"/members",
		map[string]any{"email": "viewer-rejected@example.com", "role": "viewer"}, owner.withCSRF())
	must.Equal(http.StatusAccepted, resp.StatusCode)
	// Pull the invite id and replace its hash with a known plaintext so
	// the test can drive the accept endpoint without intercepting an
	// email-sent token.
	var inviteID string
	must.NoError(h.pool.QueryRow(context.Background(),
		`SELECT id::text FROM team_invites WHERE team_id = $1 AND email = $2`,
		owner.teamID, "viewer-rejected@example.com").Scan(&inviteID))

	known := "raw-viewer-token-value-with-enough-entropy-XYZ"
	_, err := h.pool.Exec(context.Background(),
		`UPDATE team_invites SET token_hash = $1 WHERE id = $2`, hashOf(t, known), inviteID)
	must.NoError(err)

	resp, _ = h.do(t, viewer.client, http.MethodPost, "/v1/invites/accept",
		map[string]any{"token": known}, viewer.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode)

	// Owner creates a page in the shared team.
	pageID := makePage(t, h, owner)

	// Viewer attempts to upgrade — server must return 403 before upgrading.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, dresp, err := websocket.Dial(ctx, collabWSURL(h, pageID), &websocket.DialOptions{
		HTTPHeader: sessionHeader(t, h, viewer, pageID),
	})
	is.Error(err, "viewer upgrade must fail")
	must.NotNil(dresp)
	is.Equal(http.StatusForbidden, dresp.StatusCode)
}

func TestE2E_PatchPage_DataReturns409WhenCRDTStateExists(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "patch-409@example.com")
	pageID := makePage(t, h, owner)

	// Make the page have persisted CRDT data via a websocket update so the
	// HasAnyData branch trips.
	c1 := dialCollab(t, h, owner, pageID)
	writeClientMessage(t, c1, realtime.ClientMessage{Type: realtime.MsgTypeJoin})
	_ = readServerMessage(t, c1) // joined
	_ = readServerMessage(t, c1) // presence-list
	writeClientMessage(t, c1, realtime.ClientMessage{
		Type: realtime.MsgTypeDocUpdate, Update: base64.StdEncoding.EncodeToString([]byte{0x42}),
	})
	must.Eventually(func() bool {
		var n int
		_ = h.pool.QueryRow(context.Background(),
			`SELECT count(*) FROM page_collaboration_updates WHERE page_id = $1`, pageID).Scan(&n)
		return n == 1
	}, 2*time.Second, 25*time.Millisecond)
	_ = c1.Close(websocket.StatusNormalClosure, "")

	// Title-only patch is still allowed.
	resp, body := h.do(t, owner.client, http.MethodPatch, "/v1/pages/"+pageID, map[string]any{
		"title": "After Collab",
	}, owner.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode, "body: %s", body)

	// pageData patch must return 409 page_has_crdt_state.
	resp, body = h.do(t, owner.client, http.MethodPatch, "/v1/pages/"+pageID, map[string]any{
		"pageData":        json.RawMessage(`{"backgroundColor":"#000","paddingX":0,"paddingY":0,"rows":[]}`),
		"pageDataVersion": 9,
	}, owner.withCSRF())
	is.Equal(http.StatusConflict, resp.StatusCode)
	is.Contains(string(body), "page_has_crdt_state")
}

func TestE2E_PatchPage_DataReturns409WhenRoomActive(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "patch-active-room-409@example.com")
	pageID := makePage(t, h, owner)

	// A joined socket makes the room active even before any CRDT update has
	// been persisted. pageData writes must still go through collaboration.
	c1 := dialCollab(t, h, owner, pageID)
	writeClientMessage(t, c1, realtime.ClientMessage{Type: realtime.MsgTypeJoin})
	_ = readServerMessage(t, c1) // joined
	_ = readServerMessage(t, c1) // presence-list

	var n int
	row := h.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM page_collaboration_updates WHERE page_id = $1`, pageID)
	must.NoError(row.Scan(&n))
	must.Equal(0, n)

	// Title-only patch remains allowed while a room is active.
	resp, body := h.do(t, owner.client, http.MethodPatch, "/v1/pages/"+pageID, map[string]any{
		"title": "Active Room Title",
	}, owner.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode, "body: %s", body)

	resp, body = h.do(t, owner.client, http.MethodPatch, "/v1/pages/"+pageID, map[string]any{
		"pageData":        json.RawMessage(`{"backgroundColor":"#111","paddingX":0,"paddingY":0,"rows":[]}`),
		"pageDataVersion": 7,
	}, owner.withCSRF())
	is.Equal(http.StatusConflict, resp.StatusCode)
	is.Contains(string(body), "page_has_crdt_state")
}

// joinSucceeds drains the joined + presence-list frames after a Join
// message. The first awareness frame about other peers (if any) follows.
func joinSucceeds(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	writeClientMessage(t, conn, realtime.ClientMessage{Type: realtime.MsgTypeJoin})
	joined := readServerMessage(t, conn)
	require.Equal(t, realtime.MsgTypeJoined, joined.Type)
	pl := readServerMessage(t, conn)
	require.Equal(t, realtime.MsgTypePresenceList, pl.Type)
}

func TestE2E_Collaboration_AwarenessRebroadcast(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	owner := signupSession(t, h, "aware-owner@example.com")
	pageID := makePage(t, h, owner)

	c1 := dialCollab(t, h, owner, pageID)
	c2 := dialCollab(t, h, owner, pageID)
	joinSucceeds(t, c1)
	joinSucceeds(t, c2)
	// c1 received c2's join-awareness — drain.
	_ = readServerMessage(t, c1)

	payload := json.RawMessage(`{"cursor":{"x":10,"y":20}}`)
	writeClientMessage(t, c1, realtime.ClientMessage{
		Type:      realtime.MsgTypeAwareness,
		Awareness: payload,
	})

	got := readServerMessage(t, c2)
	is.Equal(realtime.MsgTypeAwareness, got.Type)
	is.Equal(payload, got.Awareness)
}

func TestE2E_Collaboration_LeaveBroadcastsNullAwareness(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	owner := signupSession(t, h, "leave-owner@example.com")
	pageID := makePage(t, h, owner)

	c1 := dialCollab(t, h, owner, pageID)
	c2 := dialCollab(t, h, owner, pageID)
	joinSucceeds(t, c1)
	joinSucceeds(t, c2)
	leaverConnID := readServerMessage(t, c1).ConnectionID // c2's awareness arrival

	// c2 closes cleanly. c1 must see a null-awareness frame about c2.
	_ = c2.Close(websocket.StatusNormalClosure, "leave")

	gone := readServerMessage(t, c1)
	is.Equal(realtime.MsgTypeAwareness, gone.Type)
	is.Equal(leaverConnID, gone.ConnectionID)
	is.Equal(json.RawMessage("null"), gone.Awareness)
}

func TestE2E_Collaboration_DocUpdateBeforeJoinReturnsError(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	owner := signupSession(t, h, "early-update@example.com")
	pageID := makePage(t, h, owner)
	c := dialCollab(t, h, owner, pageID)

	writeClientMessage(t, c, realtime.ClientMessage{
		Type:   realtime.MsgTypeDocUpdate,
		Update: base64.StdEncoding.EncodeToString([]byte{0x01}),
	})
	got := readServerMessage(t, c)
	is.Equal(realtime.MsgTypeError, got.Type)
	is.Equal(realtime.ErrCodeNotJoined, got.Code)
}

func TestE2E_Collaboration_DoubleJoinReturnsError(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	owner := signupSession(t, h, "double-join@example.com")
	pageID := makePage(t, h, owner)
	c := dialCollab(t, h, owner, pageID)
	joinSucceeds(t, c)

	writeClientMessage(t, c, realtime.ClientMessage{Type: realtime.MsgTypeJoin})
	got := readServerMessage(t, c)
	is.Equal(realtime.MsgTypeError, got.Type)
	is.Equal(realtime.ErrCodeAlreadyJoined, got.Code)
}

func TestE2E_Collaboration_UnknownMessageTypeReturnsError(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	owner := signupSession(t, h, "unknown-type@example.com")
	pageID := makePage(t, h, owner)
	c := dialCollab(t, h, owner, pageID)
	joinSucceeds(t, c)

	writeClientMessage(t, c, realtime.ClientMessage{Type: "garbage-type"})
	got := readServerMessage(t, c)
	is.Equal(realtime.MsgTypeError, got.Type)
	is.Equal(realtime.ErrCodeInvalidMessage, got.Code)
}

func TestE2E_Collaboration_InvalidBase64DocUpdateReturnsError(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	owner := signupSession(t, h, "bad-b64@example.com")
	pageID := makePage(t, h, owner)
	c := dialCollab(t, h, owner, pageID)
	joinSucceeds(t, c)

	writeClientMessage(t, c, realtime.ClientMessage{
		Type:   realtime.MsgTypeDocUpdate,
		Update: "not base64!",
	})
	got := readServerMessage(t, c)
	is.Equal(realtime.MsgTypeError, got.Type)
	is.Equal(realtime.ErrCodeInvalidMessage, got.Code)
}

func TestE2E_Collaboration_LeaveMessageClosesConnection(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	owner := signupSession(t, h, "leave-msg@example.com")
	pageID := makePage(t, h, owner)
	c := dialCollab(t, h, owner, pageID)
	joinSucceeds(t, c)

	writeClientMessage(t, c, realtime.ClientMessage{Type: realtime.MsgTypeLeave})

	// After the server processes the leave, the next Read should fail with
	// a normal close status (or similar). Use a short deadline.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, _, err := c.Read(ctx)
	is.Error(err, "server should close the connection after leave")
}

func TestE2E_Collaboration_RejectsNonTeamMember(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	owner := signupSession(t, h, "owner-cross@example.com")
	stranger := signupSession(t, h, "stranger@example.com")
	pageID := makePage(t, h, owner)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, resp, err := websocket.Dial(ctx, collabWSURL(h, pageID), &websocket.DialOptions{
		HTTPHeader: sessionHeader(t, h, stranger, pageID),
	})
	is.Error(err, "non-team-member upgrade must fail")
	must.NotNil(resp)
	// stranger isn't a team member → ResolvePageAccess returns
	// ErrForbidden → 403.
	is.Equal(http.StatusForbidden, resp.StatusCode)
}

func TestE2E_Collaboration_RoomFullReturnsKickedFrame(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	// Cap the room at 1 so the second join trips the room-full path.
	h.hub.SetMaxConnsPerRoom(1)

	owner := signupSession(t, h, "room-full@example.com")
	pageID := makePage(t, h, owner)

	c1 := dialCollab(t, h, owner, pageID)
	joinSucceeds(t, c1)

	// Dial a second connection. The server accepts the WS upgrade then
	// immediately sends a kicked frame with room_full and closes. So Dial
	// itself succeeds; the first Read returns the kicked frame.
	c2hdr := sessionHeader(t, h, owner, pageID)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c2, _, err := websocket.Dial(ctx, collabWSURL(h, pageID), &websocket.DialOptions{HTTPHeader: c2hdr})
	must.NoError(err)
	t.Cleanup(func() { _ = c2.Close(websocket.StatusNormalClosure, "test done") })

	got := readServerMessage(t, c2)
	is.Equal(realtime.MsgTypeKicked, got.Type)
	is.Equal(realtime.ErrCodeRoomFull, got.Code)
}

// TestE2E_Collaboration_RateLimitCoversAllMessageTypes verifies the fix
// for the bug where the limiter only ran inside handleAwareness/
// handleDocUpdate. With the limiter at the top of runReadLoop, a client
// spamming unknown-type / repeated-join / malformed frames must also
// trip rate_limited after the burst is exhausted.
func TestE2E_Collaboration_RateLimitCoversAllMessageTypes(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	// Tight bucket: burst=2 so the third frame in a short window is
	// throttled. Steady-state rate is irrelevant in this test because
	// we send a small burst.
	h.hub.SetMessageRate(rate.Limit(2), 2)

	owner := signupSession(t, h, "ratelimit-owner@example.com")
	pageID := makePage(t, h, owner)

	c := dialCollab(t, h, owner, pageID)

	// 1) Send a join — consumes 1 token, succeeds.
	writeClientMessage(t, c, realtime.ClientMessage{Type: realtime.MsgTypeJoin})
	joined := readServerMessage(t, c)
	is.Equal(realtime.MsgTypeJoined, joined.Type)
	pl := readServerMessage(t, c)
	is.Equal(realtime.MsgTypePresenceList, pl.Type)

	// 2) Spam unknown-type frames. With burst=2 only one more passes
	// the limiter (returning invalid_message); the next ones should
	// trip rate_limited.
	for i := 0; i < 5; i++ {
		writeClientMessage(t, c, realtime.ClientMessage{Type: "garbage-type"})
	}

	// We expect one invalid_message envelope (the one that consumed the
	// remaining token) followed by rate_limited envelopes for the rest.
	sawInvalid := false
	sawRateLimited := false
	for i := 0; i < 5; i++ {
		got := readServerMessage(t, c)
		if got.Type != realtime.MsgTypeError {
			continue
		}
		switch got.Code {
		case realtime.ErrCodeInvalidMessage:
			sawInvalid = true
		case realtime.ErrCodeRateLimited:
			sawRateLimited = true
		}
	}
	is.True(sawInvalid, "first or second spam frame should still surface as invalid_message")
	is.True(sawRateLimited, "rate limiter must apply to unknown-type frames — this was the bug")
}

func TestE2E_Collaboration_RateLimitCoversRepeatedJoin(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	// burst=1: only one frame in the immediate window. The legitimate
	// join consumes it; subsequent join spam must be rate_limited
	// (NOT already_joined, which would mean rate limit was bypassed).
	h.hub.SetMessageRate(rate.Limit(1), 1)

	owner := signupSession(t, h, "ratelimit-join@example.com")
	pageID := makePage(t, h, owner)

	c := dialCollab(t, h, owner, pageID)
	writeClientMessage(t, c, realtime.ClientMessage{Type: realtime.MsgTypeJoin})
	is.Equal(realtime.MsgTypeJoined, readServerMessage(t, c).Type)
	is.Equal(realtime.MsgTypePresenceList, readServerMessage(t, c).Type)

	// Immediately send 4 more joins — bucket is empty, all must be
	// rejected with rate_limited (not already_joined).
	for i := 0; i < 4; i++ {
		writeClientMessage(t, c, realtime.ClientMessage{Type: realtime.MsgTypeJoin})
	}
	sawRateLimited := false
	for i := 0; i < 4; i++ {
		got := readServerMessage(t, c)
		if got.Type == realtime.MsgTypeError && got.Code == realtime.ErrCodeRateLimited {
			sawRateLimited = true
			break
		}
	}
	is.True(sawRateLimited, "repeated join frames must be rate-limited before reaching handleJoin")
}

func TestE2E_Collaboration_ReauthKicksOnRoleChange(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	// Speed up reauth so the kick fires within the test timeout.
	h.hub.SetReauthInterval(50 * time.Millisecond)

	owner := signupSession(t, h, "owner-reauth@example.com")
	member := signupSession(t, h, "member-reauth@example.com")
	verifyEmail(t, h, "owner-reauth@example.com")
	verifyEmail(t, h, "member-reauth@example.com")

	// Add member as editor via the standard invite + DB-known-hash trick.
	resp, _ := h.do(t, owner.client, http.MethodPost, "/v1/teams/"+owner.teamID+"/members",
		map[string]any{"email": "member-reauth@example.com", "role": "editor"}, owner.withCSRF())
	must.Equal(http.StatusAccepted, resp.StatusCode)
	var inviteID string
	must.NoError(h.pool.QueryRow(context.Background(),
		`SELECT id::text FROM team_invites WHERE team_id = $1 AND email = $2`,
		owner.teamID, "member-reauth@example.com").Scan(&inviteID))
	known := "raw-reauth-token-value-with-enough-entropy-XYZ"
	_, err := h.pool.Exec(context.Background(),
		`UPDATE team_invites SET token_hash = $1 WHERE id = $2`, hashOf(t, known), inviteID)
	must.NoError(err)
	resp, _ = h.do(t, member.client, http.MethodPost, "/v1/invites/accept",
		map[string]any{"token": known}, member.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode)

	pageID := makePage(t, h, owner)
	c := dialCollab(t, h, member, pageID)
	joinSucceeds(t, c)

	// Demote member to viewer directly in the DB. The next reauth tick
	// must observe the new role and kick the connection.
	_, err = h.pool.Exec(context.Background(),
		`UPDATE team_members SET role = 'viewer', updated_at = now()
		 WHERE team_id = $1 AND user_id = $2`, owner.teamID, member.userID)
	must.NoError(err)

	// Within a few ticks, the server should deliver a kicked frame.
	deadline := time.Now().Add(2 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Until(deadline)+time.Second)
		_, raw, readErr := c.Read(ctx)
		cancel()
		if readErr != nil {
			t.Fatalf("expected kicked frame before connection closed: %v", readErr)
		}
		var got realtime.ServerMessage
		must.NoError(json.Unmarshal(raw, &got))
		if got.Type == realtime.MsgTypeKicked {
			is.Equal(realtime.ErrCodeRoleChanged, got.Code)
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("kicked frame did not arrive; last type=%s", got.Type)
		}
	}
}
