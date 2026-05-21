//go:build integration

package server_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vietanhrs/flodraw/services/backend/internal/realtime"
)

func TestE2E_PublicPage_UnpublishedReturns404(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	resp, body := h.do(t, h.client(t), http.MethodGet, "/v1/public/pages/nothing", nil, nil)
	is.Equal(http.StatusNotFound, resp.StatusCode)
	is.Contains(string(body), "not_found")
}

func TestE2E_PublicPage_PublishedReturnsContent(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	u := signupSession(t, h, "public@example.com")

	// Create a page with rich content + custom version, then publish.
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages", map[string]any{
		"teamId": u.teamID, "title": "Public Demo",
		"pageData":        json.RawMessage(`{"backgroundColor":"#0ff","paddingX":12,"paddingY":12,"rows":[{"id":"r1"}]}`),
		"pageDataVersion": 3,
	}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode, body)
	var created struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &created))

	resp, body = h.do(t, u.client, http.MethodPost, "/v1/pages/"+created.ID+"/publish",
		map[string]any{"slug": "public-demo"}, u.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode, body)

	// Unauthenticated client — fresh cookie jar with no session.
	pub := h.client(t)
	resp, body = h.do(t, pub, http.MethodGet, "/v1/public/pages/public-demo", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode, body)

	var got struct {
		Slug            string          `json:"slug"`
		Title           string          `json:"title"`
		PageData        json.RawMessage `json:"pageData"`
		PageDataVersion int             `json:"pageDataVersion"`
	}
	must.NoError(json.Unmarshal(body, &got))
	is.Equal("public-demo", got.Slug)
	is.Equal("Public Demo", got.Title)
	is.Equal(3, got.PageDataVersion)
	is.Contains(string(got.PageData), `"backgroundColor":"#0ff"`)
}

func TestE2E_PublishPage_UsesRequestSnapshotImmediately(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	u := signupSession(t, h, "publish-snapshot@example.com")
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": u.teamID, "title": "Immediate Publish"}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode, body)
	var created struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &created))

	snapshot := json.RawMessage(`{"backgroundColor":"#221144","paddingX":18,"paddingY":20,"rows":[{"id":"latest-publish-row"}]}`)
	preview := "<!doctype html><html><body>latest publish preview</body></html>"
	encodedCRDTUpdate := "AQHZze3YAQAoAQZlZGl0b3IEcGFnZQF2BQV0aXRsZXcRSW1tZWRpYXRlIFB1Ymxpc2gPYmFja2dyb3VuZENvbG9ydwcjMjIxMTQ0CHBhZGRpbmdYfRIIcGFkZGluZ1l9FARyb3dzdQF2AQJpZHcSbGF0ZXN0LXB1Ymxpc2gtcm93AA=="
	crdtUpdate, err := base64.StdEncoding.DecodeString(encodedCRDTUpdate)
	must.NoError(err)
	resp, body = h.do(t, u.client, http.MethodPost, "/v1/pages/"+created.ID+"/publish", map[string]any{
		"slug":                "immediate-publish",
		"pageData":            snapshot,
		"previewHtml":         preview,
		"collaborationUpdate": encodedCRDTUpdate,
	}, u.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode, body)

	resp, body = h.do(t, h.client(t), http.MethodGet, "/v1/public/pages/immediate-publish", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode, body)
	var got struct {
		PageData        json.RawMessage `json:"pageData"`
		PageDataVersion int             `json:"pageDataVersion"`
		PreviewHTML     *string         `json:"previewHtml"`
	}
	must.NoError(json.Unmarshal(body, &got))
	is.Contains(string(got.PageData), "latest-publish-row")
	is.Greater(got.PageDataVersion, 1)
	if is.NotNil(got.PreviewHTML) {
		is.Contains(*got.PreviewHTML, "latest publish preview")
	}

	var versionData string
	row := h.pool.QueryRow(context.Background(),
		`SELECT page_data::text FROM page_versions WHERE page_id = $1 ORDER BY version_number DESC LIMIT 1`,
		created.ID)
	must.NoError(row.Scan(&versionData))
	is.Contains(versionData, "latest-publish-row")

	var storedUpdate []byte
	row = h.pool.QueryRow(context.Background(),
		`SELECT update_data FROM page_collaboration_updates WHERE page_id = $1 ORDER BY id DESC LIMIT 1`,
		created.ID)
	must.NoError(row.Scan(&storedUpdate))
	is.Equal(crdtUpdate, storedUpdate)

	conn := dialCollab(t, h, u, created.ID)
	writeClientMessage(t, conn, realtime.ClientMessage{Type: realtime.MsgTypeJoin})
	joined := readServerMessage(t, conn)
	must.Equal(realtime.MsgTypeJoined, joined.Type)
	replay := readServerMessage(t, conn)
	must.Equal(realtime.MsgTypeDocUpdate, replay.Type)
	replayedUpdate, err := base64.StdEncoding.DecodeString(replay.Update)
	must.NoError(err)
	is.Equal(crdtUpdate, replayedUpdate)
}

func TestE2E_PublishPage_PageDataWithoutPreviewClearsOldHTML(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	u := signupSession(t, h, "publish-clear-preview@example.com")
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": u.teamID, "title": "Clear Preview"}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode, body)
	var created struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &created))

	firstSnapshot := json.RawMessage(`{"backgroundColor":"#ffffff","paddingX":12,"paddingY":12,"rows":[{"id":"old-row"}]}`)
	firstPreview := "<!doctype html><html><body>old preview html</body></html>"
	resp, body = h.do(t, u.client, http.MethodPost, "/v1/pages/"+created.ID+"/publish", map[string]any{
		"slug":                "clear-preview",
		"pageData":            firstSnapshot,
		"previewHtml":         firstPreview,
		"collaborationUpdate": base64.StdEncoding.EncodeToString([]byte{0x01}),
	}, u.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode, body)

	nextSnapshot := json.RawMessage(`{"backgroundColor":"#ffffff","paddingX":12,"paddingY":12,"rows":[{"id":"new-row"}]}`)
	resp, body = h.do(t, u.client, http.MethodPost, "/v1/pages/"+created.ID+"/publish", map[string]any{
		"pageData":            nextSnapshot,
		"collaborationUpdate": base64.StdEncoding.EncodeToString([]byte{0x02}),
	}, u.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode, body)

	resp, body = h.do(t, h.client(t), http.MethodGet, "/v1/public/pages/clear-preview", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode, body)
	var got struct {
		PageData    json.RawMessage `json:"pageData"`
		PreviewHTML *string         `json:"previewHtml"`
	}
	must.NoError(json.Unmarshal(body, &got))
	is.Contains(string(got.PageData), "new-row")
	is.NotContains(string(got.PageData), "old-row")
	is.Nil(got.PreviewHTML)
}

func TestE2E_PublishPage_DecodesUnknownLengthBody(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	u := signupSession(t, h, "publish-chunked@example.com")
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": u.teamID, "title": "Chunked Publish"}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode, body)
	var created struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &created))

	req, err := http.NewRequest(
		http.MethodPost,
		h.srv.URL+"/v1/pages/"+created.ID+"/publish",
		bytes.NewBufferString(`{"slug":"chunked-publish"}`),
	)
	must.NoError(err)
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/json")
	for k, v := range u.withCSRF() {
		req.Header.Set(k, v)
	}
	resp, err = u.client.Do(req)
	must.NoError(err)
	defer func() { _ = resp.Body.Close() }()
	body, err = io.ReadAll(resp.Body)
	must.NoError(err)
	is.Equal(http.StatusOK, resp.StatusCode, "body: %s", body)

	resp, body = h.do(t, h.client(t), http.MethodGet, "/v1/public/pages/chunked-publish", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode, body)
}

func TestE2E_PublicPage_DeletedHiddenEvenIfStillFlaggedPublished(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	u := signupSession(t, h, "deleted-pub@example.com")
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": u.teamID, "title": "Doomed"}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode)
	var created struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &created))

	resp, _ = h.do(t, u.client, http.MethodPost, "/v1/pages/"+created.ID+"/publish",
		map[string]any{"slug": "doomed-page"}, u.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode)

	// Force the page into the "soft-deleted but still published" state
	// directly. The DELETE handler clears published_at, but the OpenAPI
	// also lets a soft-delete happen while the row is published; the
	// public query must guard with deleted_at IS NULL regardless.
	_, err := h.pool.Exec(context.Background(),
		`UPDATE pages SET deleted_at = now() WHERE id = $1`, created.ID)
	must.NoError(err)

	pub := h.client(t)
	resp, _ = h.do(t, pub, http.MethodGet, "/v1/public/pages/doomed-page", nil, nil)
	is.Equal(http.StatusNotFound, resp.StatusCode)
}
