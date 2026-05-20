//go:build integration

package server_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestE2E_FolderLifeCycle(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	u := signupSession(t, h, "folders@example.com")

	// Create
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/folders",
		map[string]any{"teamId": u.teamID, "name": "Inbox"}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode, body)
	var created struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	must.NoError(json.Unmarshal(body, &created))
	is.Equal("Inbox", created.Name)

	// List shows it
	resp, body = h.do(t, u.client, http.MethodGet, "/v1/folders", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	is.Contains(string(body), created.ID)

	// Rename
	resp, body = h.do(t, u.client, http.MethodPatch, "/v1/folders/"+created.ID,
		map[string]any{"name": "Renamed"}, u.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode, body)
	var renamed struct{ Name string `json:"name"` }
	must.NoError(json.Unmarshal(body, &renamed))
	is.Equal("Renamed", renamed.Name)

	// Add a page and confirm GET /v1/folders/{id} returns it
	resp, body = h.do(t, u.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": u.teamID, "title": "P1"}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode)
	var p struct{ ID string `json:"id"` }
	must.NoError(json.Unmarshal(body, &p))

	resp, _ = h.do(t, u.client, http.MethodPut,
		"/v1/pages/"+p.ID+"/folders/"+created.ID, nil, u.withCSRF())
	must.Equal(http.StatusNoContent, resp.StatusCode)

	resp, body = h.do(t, u.client, http.MethodGet, "/v1/folders/"+created.ID, nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	var detail struct {
		ID    string `json:"id"`
		Pages []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"pages"`
	}
	must.NoError(json.Unmarshal(body, &detail))
	must.Len(detail.Pages, 1)
	is.Equal(p.ID, detail.Pages[0].ID)

	// Delete
	resp, _ = h.do(t, u.client, http.MethodDelete, "/v1/folders/"+created.ID, nil, u.withCSRF())
	is.Equal(http.StatusNoContent, resp.StatusCode)

	resp, _ = h.do(t, u.client, http.MethodGet, "/v1/folders/"+created.ID, nil, nil)
	is.Equal(http.StatusNotFound, resp.StatusCode)
}

// TestE2E_SoftDeletedFolderDoesNotLeakThroughPageAPIs locks in a fix for a
// review finding: DELETE /v1/folders/{id} kept folder_pages rows, so page
// listings still surfaced the deleted folder via folderIds and
// GET /v1/pages?folderId=<deleted> still returned its members. Repo
// queries now filter folders.deleted_at IS NULL.
func TestE2E_SoftDeletedFolderDoesNotLeakThroughPageAPIs(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	u := signupSession(t, h, "leak@example.com")

	// Folder + page + link
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/folders",
		map[string]any{"teamId": u.teamID, "name": "Doomed"}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode)
	var folder struct{ ID string `json:"id"` }
	must.NoError(json.Unmarshal(body, &folder))

	resp, body = h.do(t, u.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": u.teamID, "title": "P"}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode)
	var page struct{ ID string `json:"id"` }
	must.NoError(json.Unmarshal(body, &page))

	resp, _ = h.do(t, u.client, http.MethodPut,
		"/v1/pages/"+page.ID+"/folders/"+folder.ID, nil, u.withCSRF())
	must.Equal(http.StatusNoContent, resp.StatusCode)

	// Sanity: page lists the folder before deletion.
	resp, body = h.do(t, u.client, http.MethodGet, "/v1/pages/"+page.ID, nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	is.Contains(string(body), folder.ID)

	// And ?folderId returns the page before deletion.
	resp, body = h.do(t, u.client, http.MethodGet,
		"/v1/pages?folderId="+folder.ID, nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	is.Contains(string(body), page.ID)

	// Soft-delete the folder. folder_pages rows are intentionally retained
	// to preserve history per docs/technical-design.md L341.
	resp, _ = h.do(t, u.client, http.MethodDelete,
		"/v1/folders/"+folder.ID, nil, u.withCSRF())
	must.Equal(http.StatusNoContent, resp.StatusCode)

	// Page response must NOT list the deleted folder.
	resp, body = h.do(t, u.client, http.MethodGet, "/v1/pages/"+page.ID, nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	is.NotContains(string(body), folder.ID, "deleted folder must not appear in folderIds")

	// And the bulk list path (which uses FolderIDsByPage) must agree.
	resp, body = h.do(t, u.client, http.MethodGet, "/v1/pages", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	is.NotContains(string(body), folder.ID)

	// ?folderId=<deleted> must return an empty page set.
	resp, body = h.do(t, u.client, http.MethodGet,
		"/v1/pages?folderId="+folder.ID, nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	var list struct {
		Pages []any `json:"pages"`
	}
	must.NoError(json.Unmarshal(body, &list))
	is.Empty(list.Pages, "filtering by a deleted folder must return empty")
}

func TestE2E_Folder_RequiresTeamMembership(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	alice := signupSession(t, h, "alice-fld@example.com")
	bob := signupSession(t, h, "bob-fld@example.com")

	// bob tries to create a folder inside alice's team.
	resp, body := h.do(t, bob.client, http.MethodPost, "/v1/folders",
		map[string]any{"teamId": alice.teamID, "name": "Bad"}, bob.withCSRF())
	is.Equal(http.StatusForbidden, resp.StatusCode)
	is.Contains(string(body), "forbidden")
}
