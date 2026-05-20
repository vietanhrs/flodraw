package service

import "errors"

// ErrForbidden is returned by service methods when the caller is not
// authorized for the resource. HTTP layer maps to 403.
var ErrForbidden = errors.New("forbidden")

// ErrPageNotFound is returned when a page id has no matching active row.
var ErrPageNotFound = errors.New("page not found")

// ErrFolderNotFound is returned when a folder id has no matching active row.
var ErrFolderNotFound = errors.New("folder not found")

// ErrTeamNotFound is returned when a team id does not exist.
var ErrTeamNotFound = errors.New("team not found")

// ErrPageDataVersionDowngrade is returned by PATCH /v1/pages/{id} when the
// incoming pageDataVersion is less than the currently persisted version.
// Maps to 400 page_data_version_downgrade per OpenAPI.
var ErrPageDataVersionDowngrade = errors.New("page data version downgrade")

// ErrPublishSlugInUse is returned when the requested publish slug is held
// by another currently published page. Maps to 409.
var ErrPublishSlugInUse = errors.New("publish slug in use")

// ErrCrossTeamFolderLink is returned when adding a page to a folder whose
// team_id differs from the page's. Defense in depth on top of the DB
// trigger; surfaces a clean domain error to the HTTP layer.
var ErrCrossTeamFolderLink = errors.New("folder and page must be in the same team")

// ErrPageHasCRDTState is returned by PATCH /v1/pages/{id} when the page
// has an active CRDT room or persisted CRDT data. Per
// docs/technical-design.md L140, once realtime collaboration is engaged
// the REST snapshot path must not race the CRDT compactor — writes must
// enter through collaboration updates. Maps to 409.
var ErrPageHasCRDTState = errors.New("page has active or persisted CRDT state")
