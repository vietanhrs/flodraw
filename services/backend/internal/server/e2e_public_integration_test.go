//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	resp, body = h.do(t, u.client, http.MethodPost, "/v1/pages/"+created.ID+"/publish", map[string]any{
		"slug":        "immediate-publish",
		"pageData":    snapshot,
		"previewHtml": preview,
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
