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

// userSession bundles everything tests need about a signed-in user.
type userSession struct {
	client *http.Client
	csrf   string
	userID string
	teamID string
}

// signupSession creates a fresh account, fetches /me to grab the personal
// team id, and returns the client + CSRF token. Hits the public surface so
// it exercises the same paths real clients do.
func signupSession(t *testing.T, h *harness, email string) *userSession {
	t.Helper()
	c := h.client(t)

	resp, body := h.do(t, c, http.MethodPost, "/v1/auth/signup", map[string]any{
		"email":       email,
		"password":    "supersecret",
		"displayName": email,
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, "signup body: %s", body)

	var me struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		Teams []struct {
			ID   string `json:"id"`
			Role string `json:"role"`
		} `json:"teams"`
	}
	resp, body = h.do(t, c, http.MethodGet, "/v1/me", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.NoError(t, json.Unmarshal(body, &me))
	require.NotEmpty(t, me.Teams, "user must have a personal team after signup")

	resp, body = h.do(t, c, http.MethodGet, "/v1/auth/csrf", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var csrfBody struct{ Token string }
	require.NoError(t, json.Unmarshal(body, &csrfBody))

	return &userSession{client: c, csrf: csrfBody.Token, userID: me.User.ID, teamID: me.Teams[0].ID}
}

// withCSRF returns a header map carrying the user's CSRF token.
func (u *userSession) withCSRF() map[string]string {
	return map[string]string{auth.CSRFHeaderName: u.csrf}
}

func mkSkeletonPageData() json.RawMessage {
	return json.RawMessage(`{"backgroundColor":"#fff","paddingX":0,"paddingY":0,"rows":[]}`)
}

func TestE2E_CreatePage_BlankUsesDefaults(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	u := signupSession(t, h, "blank@example.com")
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": u.teamID}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode, "body: %s", body)

	var page struct {
		ID              string `json:"id"`
		Title           string `json:"title"`
		PageDataVersion int    `json:"pageDataVersion"`
		PageData        struct {
			BackgroundColor string `json:"backgroundColor"`
		} `json:"pageData"`
	}
	must.NoError(json.Unmarshal(body, &page))
	is.Equal("Untitled page", page.Title)
	is.Equal(1, page.PageDataVersion)
	is.Equal("#ffffff", page.PageData.BackgroundColor)
}

func TestE2E_CreatePage_FromTemplateInheritsVersion(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	admin, adminCSRF := signupAndPromote(t, h, "admintpl@example.com", true)
	adminHeaders := map[string]string{auth.CSRFHeaderName: adminCSRF}

	// Admin seeds a category + template at version 7.
	resp, body := h.do(t, admin, http.MethodPost, "/v1/admin/categories",
		map[string]any{"slug": "tplcat", "name": "TC"}, adminHeaders)
	must.Equal(http.StatusCreated, resp.StatusCode)
	var cat struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &cat))

	resp, body = h.do(t, admin, http.MethodPost, "/v1/admin/templates", map[string]any{
		"categoryId":             cat.ID,
		"slug":                   "from-tpl",
		"name":                   "Tpl",
		"initialPageData":        json.RawMessage(`{"backgroundColor":"#fff","paddingX":0,"paddingY":0,"rows":[{"id":"template-row"}]}`),
		"initialPageDataVersion": 7,
	}, adminHeaders)
	must.Equal(http.StatusCreated, resp.StatusCode, body)
	var tpl struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &tpl))

	u := signupSession(t, h, "fromtpl@example.com")
	resp, body = h.do(t, u.client, http.MethodPost, "/v1/pages", map[string]any{
		"teamId": u.teamID, "templateId": tpl.ID, "title": "From Template",
	}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode, body)

	var page struct {
		PageDataVersion int    `json:"pageDataVersion"`
		Title           string `json:"title"`
		PageData        struct {
			Rows []json.RawMessage `json:"rows"`
		} `json:"pageData"`
	}
	must.NoError(json.Unmarshal(body, &page))
	is.Equal(7, page.PageDataVersion, "template's initialPageDataVersion must carry to the new page")
	is.Equal("From Template", page.Title)
	is.NotEmpty(page.PageData.Rows, "templates must create editable page rows, not only preview HTML")
}

func TestE2E_CreatePage_FromDataRequiresVersion(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	u := signupSession(t, h, "fromdata@example.com")
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages", map[string]any{
		"teamId":   u.teamID,
		"pageData": mkSkeletonPageData(),
	}, u.withCSRF())
	is.Equal(http.StatusBadRequest, resp.StatusCode, "missing pageDataVersion must reject")
	is.Contains(string(body), "invalid_input")
}

func TestE2E_CreatePage_BothTemplateAndDataIsInvalid(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	u := signupSession(t, h, "both@example.com")
	bogus := uuid.New()
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages", map[string]any{
		"teamId": u.teamID, "templateId": bogus.String(),
		"pageData": mkSkeletonPageData(), "pageDataVersion": 1,
	}, u.withCSRF())
	is.Equal(http.StatusBadRequest, resp.StatusCode)
	is.Contains(string(body), "invalid_input")
}

func TestE2E_CreatePage_RequiresTeamMembership(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)

	owner := signupSession(t, h, "owner@example.com")
	intruder := signupSession(t, h, "intruder@example.com")

	resp, body := h.do(t, intruder.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": owner.teamID}, intruder.withCSRF())
	is.Equal(http.StatusForbidden, resp.StatusCode)
	is.Contains(string(body), "forbidden")
}

func TestE2E_ListPages_OnlyShowsUserTeams(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	alice := signupSession(t, h, "alice-list@example.com")
	bob := signupSession(t, h, "bob-list@example.com")

	resp, _ := h.do(t, alice.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": alice.teamID, "title": "Alice page"}, alice.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode)

	resp, body := h.do(t, bob.client, http.MethodGet, "/v1/pages", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	var list struct {
		Pages []struct {
			Title string `json:"title"`
		} `json:"pages"`
	}
	must.NoError(json.Unmarshal(body, &list))
	for _, p := range list.Pages {
		is.NotEqual("Alice page", p.Title)
	}
}

func TestE2E_GetPage_RequiresMembership(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	alice := signupSession(t, h, "alice-get@example.com")
	bob := signupSession(t, h, "bob-get@example.com")

	resp, body := h.do(t, alice.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": alice.teamID}, alice.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode)
	var p struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &p))

	resp, _ = h.do(t, bob.client, http.MethodGet, "/v1/pages/"+p.ID, nil, nil)
	is.Equal(http.StatusForbidden, resp.StatusCode)
}

func TestE2E_PatchPage_TitleOnly(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	u := signupSession(t, h, "patch-title@example.com")
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": u.teamID}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode)
	var created struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &created))

	resp, body = h.do(t, u.client, http.MethodPatch, "/v1/pages/"+created.ID,
		map[string]any{"title": "Renamed"}, u.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode)
	var got struct {
		Title           string `json:"title"`
		PageDataVersion int    `json:"pageDataVersion"`
	}
	must.NoError(json.Unmarshal(body, &got))
	is.Equal("Renamed", got.Title)
	is.Equal(1, got.PageDataVersion, "title-only patch must not bump page_data_version")

	// No page_versions snapshot was written for a title-only patch.
	var snapshots int
	row := h.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM page_versions WHERE page_id = $1`, created.ID)
	must.NoError(row.Scan(&snapshots))
	is.Equal(0, snapshots)
}

func TestE2E_PatchPage_DataPathSnapshotsAndAdvancesVersion(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	u := signupSession(t, h, "patch-data@example.com")
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": u.teamID}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode)
	var created struct {
		ID              string `json:"id"`
		PageDataVersion int    `json:"pageDataVersion"`
	}
	must.NoError(json.Unmarshal(body, &created))

	newData := json.RawMessage(`{"backgroundColor":"#000","paddingX":4,"paddingY":4,"rows":[]}`)
	resp, body = h.do(t, u.client, http.MethodPatch, "/v1/pages/"+created.ID, map[string]any{
		"pageData": newData, "pageDataVersion": 2,
	}, u.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode, body)
	var updated struct {
		PageDataVersion int             `json:"pageDataVersion"`
		PageData        json.RawMessage `json:"pageData"`
	}
	must.NoError(json.Unmarshal(body, &updated))
	is.Equal(2, updated.PageDataVersion)

	// One snapshot row recorded.
	var snapshots int
	row := h.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM page_versions WHERE page_id = $1`, created.ID)
	must.NoError(row.Scan(&snapshots))
	is.Equal(1, snapshots)
}

func TestE2E_PatchPage_VersionDowngradeRejected(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	u := signupSession(t, h, "downgrade@example.com")
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": u.teamID, "pageData": mkSkeletonPageData(), "pageDataVersion": 5},
		u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode)
	var created struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &created))

	resp, body = h.do(t, u.client, http.MethodPatch, "/v1/pages/"+created.ID, map[string]any{
		"pageData": mkSkeletonPageData(), "pageDataVersion": 4,
	}, u.withCSRF())
	is.Equal(http.StatusBadRequest, resp.StatusCode)
	is.Contains(string(body), "page_data_version_downgrade")
}

func TestE2E_PatchPage_EmptyBodyRejected(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	u := signupSession(t, h, "emptypatch@example.com")
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": u.teamID}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode)
	var created struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &created))

	resp, body = h.do(t, u.client, http.MethodPatch, "/v1/pages/"+created.ID, map[string]any{},
		u.withCSRF())
	is.Equal(http.StatusBadRequest, resp.StatusCode)
	is.Contains(string(body), "invalid_input")
}

func TestE2E_DeletePage_SoftDeleteHidesFromReads(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	u := signupSession(t, h, "delete@example.com")
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": u.teamID}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode)
	var created struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &created))

	resp, _ = h.do(t, u.client, http.MethodDelete, "/v1/pages/"+created.ID, nil, u.withCSRF())
	is.Equal(http.StatusNoContent, resp.StatusCode)

	resp, _ = h.do(t, u.client, http.MethodGet, "/v1/pages/"+created.ID, nil, nil)
	is.Equal(http.StatusNotFound, resp.StatusCode)

	resp, body = h.do(t, u.client, http.MethodGet, "/v1/pages", nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	is.NotContains(string(body), created.ID)
}

func TestE2E_DuplicatePage_CopiesContentAndAppendsSuffix(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	u := signupSession(t, h, "dup@example.com")
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages", map[string]any{
		"teamId": u.teamID, "title": "Source",
		"pageData":        json.RawMessage(`{"backgroundColor":"#abc","paddingX":1,"paddingY":1,"rows":[]}`),
		"pageDataVersion": 1,
	}, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode)
	var src struct {
		ID              string          `json:"id"`
		PageDataVersion int             `json:"pageDataVersion"`
		PageData        json.RawMessage `json:"pageData"`
	}
	must.NoError(json.Unmarshal(body, &src))

	resp, body = h.do(t, u.client, http.MethodPost, "/v1/pages/"+src.ID+"/duplicate", nil, u.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode, body)
	var dup struct {
		ID              string          `json:"id"`
		Title           string          `json:"title"`
		PageDataVersion int             `json:"pageDataVersion"`
		PageData        json.RawMessage `json:"pageData"`
		PublishedSlug   *string         `json:"publishedSlug"`
	}
	must.NoError(json.Unmarshal(body, &dup))
	is.NotEqual(src.ID, dup.ID)
	is.Equal("Source (copy)", dup.Title)
	is.Equal(src.PageDataVersion, dup.PageDataVersion)
	is.JSONEq(string(src.PageData), string(dup.PageData))
	is.Nil(dup.PublishedSlug, "duplicate must not inherit publication state")
}

func TestE2E_PublishUnpublishAndRepublishConflict(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	u := signupSession(t, h, "publish@example.com")
	mk := func(title string) string {
		resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages",
			map[string]any{"teamId": u.teamID, "title": title}, u.withCSRF())
		must.Equal(http.StatusCreated, resp.StatusCode, body)
		var p struct {
			ID string `json:"id"`
		}
		must.NoError(json.Unmarshal(body, &p))
		return p.ID
	}
	pageA := mk("Hello World")
	pageB := mk("Hello World")

	// Publish A — server derives slug "hello-world".
	resp, body := h.do(t, u.client, http.MethodPost, "/v1/pages/"+pageA+"/publish", nil, u.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode, body)
	var pub struct {
		PublishedSlug *string `json:"publishedSlug"`
		PublishedURL  *string `json:"publishedUrl"`
	}
	must.NoError(json.Unmarshal(body, &pub))
	must.NotNil(pub.PublishedSlug)
	is.Equal("hello-world", *pub.PublishedSlug)
	must.NotNil(pub.PublishedURL)
	is.Equal("http://localhost:5173/p/hello-world", *pub.PublishedURL)

	// Publishing B with same explicit slug must conflict (partial unique index).
	resp, body = h.do(t, u.client, http.MethodPost, "/v1/pages/"+pageB+"/publish",
		map[string]any{"slug": "hello-world"}, u.withCSRF())
	is.Equal(http.StatusConflict, resp.StatusCode)
	is.Contains(string(body), "slug_in_use")

	// Unpublish A; its slug becomes free.
	resp, body = h.do(t, u.client, http.MethodDelete, "/v1/pages/"+pageA+"/publish", nil, u.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode, body)
	var unpub struct {
		PublishedAt   *string `json:"publishedAt"`
		PublishedSlug *string `json:"publishedSlug"`
	}
	must.NoError(json.Unmarshal(body, &unpub))
	is.Nil(unpub.PublishedAt)
	must.NotNil(unpub.PublishedSlug)
	is.Equal("hello-world", *unpub.PublishedSlug, "slug retained as preferred republish slug per technical-design L235")

	// B can now claim the slug.
	resp, body = h.do(t, u.client, http.MethodPost, "/v1/pages/"+pageB+"/publish",
		map[string]any{"slug": "hello-world"}, u.withCSRF())
	must.Equal(http.StatusOK, resp.StatusCode, body)

	// Republishing A on its retained slug now conflicts with B.
	resp, body = h.do(t, u.client, http.MethodPost, "/v1/pages/"+pageA+"/publish", nil, u.withCSRF())
	is.Equal(http.StatusConflict, resp.StatusCode)
	is.Contains(string(body), "slug_in_use")

	// page_publish_events records 3 publish + 1 unpublish.
	var publishes, unpublishes int
	must.NoError(h.pool.QueryRow(context.Background(),
		`SELECT count(*) FILTER (WHERE event_type='publish'),
		        count(*) FILTER (WHERE event_type='unpublish')
		 FROM page_publish_events`).Scan(&publishes, &unpublishes))
	is.Equal(2, publishes, "two successful publishes (A then B)")
	is.Equal(1, unpublishes)
	_ = fmt.Sprintf
}

func TestE2E_AddRemoveFolderLink_RejectsCrossTeam(t *testing.T) {
	h := newHarness(t)
	is := assert.New(t)
	must := require.New(t)

	alice := signupSession(t, h, "alice-link@example.com")

	// Folder in alice's team.
	resp, body := h.do(t, alice.client, http.MethodPost, "/v1/folders",
		map[string]any{"teamId": alice.teamID, "name": "F"}, alice.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode, body)
	var f struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &f))

	// Page in alice's team — happy path.
	resp, body = h.do(t, alice.client, http.MethodPost, "/v1/pages",
		map[string]any{"teamId": alice.teamID}, alice.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode)
	var p struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &p))

	resp, _ = h.do(t, alice.client, http.MethodPut,
		"/v1/pages/"+p.ID+"/folders/"+f.ID, nil, alice.withCSRF())
	is.Equal(http.StatusNoContent, resp.StatusCode)

	// Page summary now lists the folder id.
	resp, body = h.do(t, alice.client, http.MethodGet, "/v1/pages/"+p.ID, nil, nil)
	must.Equal(http.StatusOK, resp.StatusCode)
	is.Contains(string(body), f.ID)

	// Cross-team: bob's page cannot be added to alice's folder (and alice
	// can't even reach bob's page — but try alice's own page in another
	// team — alice owns one team so we forge by trying a fake folder id).
	bob := signupSession(t, h, "bob-link@example.com")
	resp, body = h.do(t, bob.client, http.MethodPost, "/v1/folders",
		map[string]any{"teamId": bob.teamID, "name": "BFolder"}, bob.withCSRF())
	must.Equal(http.StatusCreated, resp.StatusCode)
	var bobFolder struct {
		ID string `json:"id"`
	}
	must.NoError(json.Unmarshal(body, &bobFolder))

	// Alice tries to link her page into bob's folder — service must reject
	// before hitting the DB trigger.
	resp, body = h.do(t, alice.client, http.MethodPut,
		"/v1/pages/"+p.ID+"/folders/"+bobFolder.ID, nil, alice.withCSRF())
	is.Equal(http.StatusBadRequest, resp.StatusCode)
	is.Contains(string(body), "invalid_input")

	// Remove is idempotent — calling again returns 204.
	resp, _ = h.do(t, alice.client, http.MethodDelete,
		"/v1/pages/"+p.ID+"/folders/"+f.ID, nil, alice.withCSRF())
	is.Equal(http.StatusNoContent, resp.StatusCode)
	resp, _ = h.do(t, alice.client, http.MethodDelete,
		"/v1/pages/"+p.ID+"/folders/"+f.ID, nil, alice.withCSRF())
	is.Equal(http.StatusNoContent, resp.StatusCode)
}
