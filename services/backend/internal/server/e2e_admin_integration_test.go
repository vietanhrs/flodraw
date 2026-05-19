//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
)

// signupAndPromote creates a fresh account and (optionally) flips it to
// admin by inserting into the admins table. Returns a client with the
// session cookie already in the jar plus the issued CSRF token.
func signupAndPromote(t *testing.T, h *harness, email string, admin bool) (*http.Client, string) {
	t.Helper()
	c := h.client(t)

	resp, body := h.do(t, c, http.MethodPost, "/v1/auth/signup", map[string]any{
		"email":       email,
		"password":    "supersecret",
		"displayName": email,
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, "signup body: %s", body)

	if admin {
		_, err := h.pool.Exec(context.Background(),
			`INSERT INTO admins (user_id) SELECT id FROM users WHERE email = $1`, email)
		require.NoError(t, err)
	}

	resp, body = h.do(t, c, http.MethodGet, "/v1/auth/csrf", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var csrfBody struct{ Token string }
	require.NoError(t, json.Unmarshal(body, &csrfBody))
	require.NotEmpty(t, csrfBody.Token)

	return c, csrfBody.Token
}

func TestE2E_AdminRequired_NonAdminGets403(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	c, _ := signupAndPromote(t, h, "user@example.com", false)
	resp, body := h.do(t, c, http.MethodGet, "/v1/admin/categories", nil, nil)
	is.Equal(http.StatusForbidden, resp.StatusCode)
	is.Contains(string(body), "admin_required")
}

func TestE2E_Categories_UserFacingFiltersInactive(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	adminClient, adminCSRF := signupAndPromote(t, h, "admin1@example.com", true)
	userClient, _ := signupAndPromote(t, h, "user1@example.com", false)

	mkHeaders := func() map[string]string { return map[string]string{auth.CSRFHeaderName: adminCSRF} }

	// Seed two categories: one active, one inactive.
	active := false
	resp, _ := h.do(t, adminClient, http.MethodPost, "/v1/admin/categories", map[string]any{
		"slug": "marketing", "name": "Marketing",
	}, mkHeaders())
	must.Equal(http.StatusCreated, resp.StatusCode)

	resp, body := h.do(t, adminClient, http.MethodPost, "/v1/admin/categories", map[string]any{
		"slug": "archive", "name": "Archive", "isActive": &active,
	}, mkHeaders())
	must.Equal(http.StatusCreated, resp.StatusCode)
	var archive struct {
		ID       string `json:"id"`
		IsActive bool   `json:"isActive"`
	}
	must.NoError(json.Unmarshal(body, &archive))
	is.False(archive.IsActive)

	// User-facing list: only active.
	resp, body = h.do(t, userClient, http.MethodGet, "/v1/categories", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	var userList struct {
		Categories []struct {
			Slug     string `json:"slug"`
			IsActive bool   `json:"isActive"`
		} `json:"categories"`
	}
	must.NoError(json.Unmarshal(body, &userList))
	must.Len(userList.Categories, 1)
	is.Equal("marketing", userList.Categories[0].Slug)

	// Admin list: both.
	resp, body = h.do(t, adminClient, http.MethodGet, "/v1/admin/categories", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	var adminList struct {
		Categories []struct {
			Slug string `json:"slug"`
		} `json:"categories"`
	}
	must.NoError(json.Unmarshal(body, &adminList))
	is.Len(adminList.Categories, 2)
}

func TestE2E_AdminCategory_LifeCycle(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	adminClient, adminCSRF := signupAndPromote(t, h, "admin2@example.com", true)
	headers := map[string]string{auth.CSRFHeaderName: adminCSRF}

	// Create
	resp, body := h.do(t, adminClient, http.MethodPost, "/v1/admin/categories", map[string]any{
		"slug": "newsletter", "name": "Newsletter", "sortOrder": 5,
	}, headers)
	must.Equal(http.StatusCreated, resp.StatusCode)
	var created struct {
		ID        string `json:"id"`
		Slug      string `json:"slug"`
		SortOrder int    `json:"sortOrder"`
	}
	must.NoError(json.Unmarshal(body, &created))
	is.Equal("newsletter", created.Slug)
	is.Equal(5, created.SortOrder)

	// Duplicate slug → 409
	resp, _ = h.do(t, adminClient, http.MethodPost, "/v1/admin/categories", map[string]any{
		"slug": "newsletter", "name": "Newsletter 2",
	}, headers)
	is.Equal(http.StatusConflict, resp.StatusCode)

	// Patch (rename, change sort_order)
	resp, body = h.do(t, adminClient, http.MethodPatch, "/v1/admin/categories/"+created.ID, map[string]any{
		"slug": "newsletter", "name": "Newsletter Renamed", "sortOrder": 10,
	}, headers)
	must.Equal(http.StatusOK, resp.StatusCode)
	var updated struct {
		Name      string `json:"name"`
		SortOrder int    `json:"sortOrder"`
	}
	must.NoError(json.Unmarshal(body, &updated))
	is.Equal("Newsletter Renamed", updated.Name)
	is.Equal(10, updated.SortOrder)

	// Deactivate
	resp, _ = h.do(t, adminClient, http.MethodDelete, "/v1/admin/categories/"+created.ID, nil, headers)
	is.Equal(http.StatusNoContent, resp.StatusCode)

	// Deactivated row hidden from user-facing list.
	resp, body = h.do(t, adminClient, http.MethodGet, "/v1/categories", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	is.NotContains(string(body), `"newsletter"`)
}

func TestE2E_AdminMutators_RequireCSRF(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	adminClient, _ := signupAndPromote(t, h, "admin3@example.com", true)

	resp, body := h.do(t, adminClient, http.MethodPost, "/v1/admin/categories", map[string]any{
		"slug": "no-csrf", "name": "No CSRF",
	}, nil) // intentionally omit X-CSRF-Token
	is.Equal(http.StatusForbidden, resp.StatusCode)
	is.Contains(string(body), "csrf_invalid")
}

func TestE2E_Templates_GetUserFacingAndFilterByCategory(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	adminClient, adminCSRF := signupAndPromote(t, h, "admin4@example.com", true)
	userClient, _ := signupAndPromote(t, h, "user4@example.com", false)
	headers := map[string]string{auth.CSRFHeaderName: adminCSRF}

	// Two categories.
	resp, body := h.do(t, adminClient, http.MethodPost, "/v1/admin/categories", map[string]any{
		"slug": "cat-a", "name": "A",
	}, headers)
	must.Equal(http.StatusCreated, resp.StatusCode)
	var catA struct{ ID string `json:"id"` }
	must.NoError(json.Unmarshal(body, &catA))

	resp, body = h.do(t, adminClient, http.MethodPost, "/v1/admin/categories", map[string]any{
		"slug": "cat-b", "name": "B",
	}, headers)
	must.Equal(http.StatusCreated, resp.StatusCode)
	var catB struct{ ID string `json:"id"` }
	must.NoError(json.Unmarshal(body, &catB))

	mkPageData := func() json.RawMessage {
		return json.RawMessage(`{"backgroundColor":"#fff","paddingX":0,"paddingY":0,"rows":[]}`)
	}

	// Three templates: 2 in cat-a (one inactive), 1 in cat-b.
	for _, tpl := range []map[string]any{
		{"categoryId": catA.ID, "slug": "tpl-a1", "name": "A1", "initialPageData": mkPageData(), "initialPageDataVersion": 1},
		{"categoryId": catA.ID, "slug": "tpl-a2", "name": "A2", "initialPageData": mkPageData(), "initialPageDataVersion": 1, "isActive": false},
		{"categoryId": catB.ID, "slug": "tpl-b1", "name": "B1", "initialPageData": mkPageData(), "initialPageDataVersion": 1},
	} {
		resp, body := h.do(t, adminClient, http.MethodPost, "/v1/admin/templates", tpl, headers)
		must.Equal(http.StatusCreated, resp.StatusCode, "create body: %s", body)
	}

	// User list: only active 2.
	resp, body = h.do(t, userClient, http.MethodGet, "/v1/templates", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	var userList struct {
		Templates []struct {
			Slug string `json:"slug"`
		} `json:"templates"`
	}
	must.NoError(json.Unmarshal(body, &userList))
	is.Len(userList.Templates, 2)
	slugs := []string{userList.Templates[0].Slug, userList.Templates[1].Slug}
	is.ElementsMatch([]string{"tpl-a1", "tpl-b1"}, slugs)

	// User list filtered by categoryId=cat-a: only tpl-a1.
	resp, body = h.do(t, userClient, http.MethodGet, "/v1/templates?categoryId="+catA.ID, nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	must.NoError(json.Unmarshal(body, &userList))
	must.Len(userList.Templates, 1)
	is.Equal("tpl-a1", userList.Templates[0].Slug)

	// Admin list: all 3 (including inactive).
	resp, body = h.do(t, adminClient, http.MethodGet, "/v1/admin/templates", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	var adminList struct {
		Templates []struct {
			Slug     string `json:"slug"`
			IsActive bool   `json:"isActive"`
		} `json:"templates"`
	}
	must.NoError(json.Unmarshal(body, &adminList))
	is.Len(adminList.Templates, 3)
}

func TestE2E_Templates_GetUnknownIs404(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	userClient, _ := signupAndPromote(t, h, "user5@example.com", false)
	id := uuid.New()
	resp, body := h.do(t, userClient, http.MethodGet, "/v1/templates/"+id.String(), nil, nil)
	is.Equal(http.StatusNotFound, resp.StatusCode)
	is.Contains(string(body), "not_found")
}

func TestE2E_Templates_PreviewHTMLSanitizedOnWrite(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	adminClient, adminCSRF := signupAndPromote(t, h, "admin5@example.com", true)
	headers := map[string]string{auth.CSRFHeaderName: adminCSRF}

	resp, body := h.do(t, adminClient, http.MethodPost, "/v1/admin/categories", map[string]any{
		"slug": "sani", "name": "Sani",
	}, headers)
	must.Equal(http.StatusCreated, resp.StatusCode)
	var cat struct{ ID string `json:"id"` }
	must.NoError(json.Unmarshal(body, &cat))

	dirty := `<p>safe</p><script>alert('xss')</script><img src=x onerror="bad()">`
	resp, body = h.do(t, adminClient, http.MethodPost, "/v1/admin/templates", map[string]any{
		"categoryId":             cat.ID,
		"slug":                   "sani-tpl",
		"name":                   "Sanitized",
		"initialPageData":        json.RawMessage(`{"backgroundColor":"#fff","paddingX":0,"paddingY":0,"rows":[]}`),
		"initialPageDataVersion": 1,
		"previewHtml":            dirty,
	}, headers)
	must.Equal(http.StatusCreated, resp.StatusCode, "body: %s", body)

	var t1 struct {
		ID          string  `json:"id"`
		PreviewHTML *string `json:"previewHtml"`
	}
	must.NoError(json.Unmarshal(body, &t1))
	must.NotNil(t1.PreviewHTML)
	stored := *t1.PreviewHTML
	is.NotContains(stored, "<script>", "<script> tag must be stripped")
	is.NotContains(stored, "alert(")
	is.NotContains(stored, "onerror", "event handler must be stripped")
	is.Contains(stored, "<p>safe</p>")

	// And the stored value persists after fetch.
	resp, body = h.do(t, adminClient, http.MethodGet, "/v1/templates/"+t1.ID, nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	var fetched struct {
		PreviewHTML *string `json:"previewHtml"`
	}
	must.NoError(json.Unmarshal(body, &fetched))
	is.Equal(stored, *fetched.PreviewHTML)
}

func TestE2E_AdminTemplate_LifeCycle(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	adminClient, adminCSRF := signupAndPromote(t, h, "admin6@example.com", true)
	headers := map[string]string{auth.CSRFHeaderName: adminCSRF}

	resp, body := h.do(t, adminClient, http.MethodPost, "/v1/admin/categories", map[string]any{
		"slug": "cycle", "name": "Cycle",
	}, headers)
	must.Equal(http.StatusCreated, resp.StatusCode)
	var cat struct{ ID string `json:"id"` }
	must.NoError(json.Unmarshal(body, &cat))

	// Invalid: empty initialPageData
	resp, body = h.do(t, adminClient, http.MethodPost, "/v1/admin/templates", map[string]any{
		"categoryId": cat.ID, "slug": "bad", "name": "Bad",
		"initialPageData": json.RawMessage(`""`), "initialPageDataVersion": 1,
	}, headers)
	is.Equal(http.StatusBadRequest, resp.StatusCode)
	is.Contains(string(body), "invalid_input")

	// Invalid: missing required initialPageDataVersion
	resp, body = h.do(t, adminClient, http.MethodPost, "/v1/admin/templates", map[string]any{
		"categoryId": cat.ID, "slug": "bad2", "name": "Bad2",
		"initialPageData": json.RawMessage(`{"backgroundColor":"#fff","paddingX":0,"paddingY":0,"rows":[]}`),
	}, headers)
	is.Equal(http.StatusBadRequest, resp.StatusCode)

	// Valid create
	resp, body = h.do(t, adminClient, http.MethodPost, "/v1/admin/templates", map[string]any{
		"categoryId":             cat.ID,
		"slug":                   "cycle-tpl",
		"name":                   "Cycle Tpl",
		"initialPageData":        json.RawMessage(`{"backgroundColor":"#fff","paddingX":0,"paddingY":0,"rows":[]}`),
		"initialPageDataVersion": 1,
	}, headers)
	must.Equal(http.StatusCreated, resp.StatusCode)
	var t1 struct {
		ID                     string `json:"id"`
		InitialPageDataVersion int    `json:"initialPageDataVersion"`
		IsActive               bool   `json:"isActive"`
	}
	must.NoError(json.Unmarshal(body, &t1))
	is.Equal(1, t1.InitialPageDataVersion)
	is.True(t1.IsActive)

	// PATCH bumps version + renames
	resp, body = h.do(t, adminClient, http.MethodPatch, "/v1/admin/templates/"+t1.ID, map[string]any{
		"categoryId":             cat.ID,
		"slug":                   "cycle-tpl",
		"name":                   "Renamed",
		"initialPageData":        json.RawMessage(`{"backgroundColor":"#000","paddingX":1,"paddingY":1,"rows":[]}`),
		"initialPageDataVersion": 2,
	}, headers)
	must.Equal(http.StatusOK, resp.StatusCode, "patch body: %s", body)
	var t2 struct {
		Name                   string `json:"name"`
		InitialPageDataVersion int    `json:"initialPageDataVersion"`
	}
	must.NoError(json.Unmarshal(body, &t2))
	is.Equal("Renamed", t2.Name)
	is.Equal(2, t2.InitialPageDataVersion)

	// Deactivate hides from user-facing list and user-facing detail.
	resp, _ = h.do(t, adminClient, http.MethodDelete, "/v1/admin/templates/"+t1.ID, nil, headers)
	is.Equal(http.StatusNoContent, resp.StatusCode)

	userClient, _ := signupAndPromote(t, h, "user6@example.com", false)
	resp, body = h.do(t, userClient, http.MethodGet, "/v1/templates", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	is.NotContains(string(body), "cycle-tpl")

	// User-facing detail must NOT leak a deactivated template.
	resp, body = h.do(t, userClient, http.MethodGet, fmt.Sprintf("/v1/templates/%s", t1.ID), nil, nil)
	is.Equal(http.StatusNotFound, resp.StatusCode)
	is.Contains(string(body), "not_found")

	// Admin detail route still returns the deactivated row so admins can
	// inspect / reactivate.
	resp, body = h.do(t, adminClient, http.MethodGet, fmt.Sprintf("/v1/admin/templates/%s", t1.ID), nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	var t3 struct {
		IsActive bool `json:"isActive"`
	}
	must.NoError(json.Unmarshal(body, &t3))
	is.False(t3.IsActive)

	// Non-admin hitting the admin detail route → 403.
	resp, _ = h.do(t, userClient, http.MethodGet, fmt.Sprintf("/v1/admin/templates/%s", t1.ID), nil, nil)
	is.Equal(http.StatusForbidden, resp.StatusCode)
}
