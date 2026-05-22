package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// requireTeamRole is the shared "is this user a member of this team,
// and (optionally) not a viewer" check used by every service entry
// point that operates on team-scoped resources. Previously this was
// duplicated as identical methods on PageService and FolderService;
// extracting it into a package-level function keeps both call sites
// honest about the contract:
//
//   - ErrForbidden if the user is not a member of the team.
//   - ErrForbidden if requireEdit is true AND the role is "viewer"
//     (viewers can only read).
//   - nil on success.
//
// The teams repo is passed in rather than read off a service-bound
// field so a future caller from outside *PageService / *FolderService
// can use the helper without adding a circular service-service
// dependency.
func requireTeamRole(
	ctx context.Context,
	teams *repository.TeamRepo,
	q repository.Querier,
	teamID, userID uuid.UUID,
	requireEdit bool,
) error {
	role, err := teams.GetMembership(ctx, q, teamID, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrForbidden
		}
		return fmt.Errorf("check team membership: %w", err)
	}
	if requireEdit && role == "viewer" {
		return ErrForbidden
	}
	return nil
}
