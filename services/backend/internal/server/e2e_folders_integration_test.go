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
