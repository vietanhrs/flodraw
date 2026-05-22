package server

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
	"github.com/vietanhrs/flodraw/services/backend/internal/service"
)

// ----- request bodies -----

type inviteTeamMemberRequest struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

type updateMemberRoleRequest struct {
	Role string `json:"role"`
}

type inviteTokenRequest struct {
	Token string `json:"token"`
}

// ----- response bodies -----

type teamMemberBody struct {
	User      userBody  `json:"user"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type teamInviteBody struct {
	ID          uuid.UUID  `json:"id"`
	TeamID      uuid.UUID  `json:"teamId"`
	Email       string     `json:"email"`
	Role        string     `json:"role"`
	Status      string     `json:"status"`
	ExpiresAt   time.Time  `json:"expiresAt"`
	AcceptedAt  *time.Time `json:"acceptedAt"`
	DeclinedAt  *time.Time `json:"declinedAt"`
	CancelledAt *time.Time `json:"cancelledAt"`
	LastSentAt  time.Time  `json:"lastSentAt"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

type incomingTeamInviteBody struct {
	Invite teamInviteBody `json:"invite"`
	Team   teamBody       `json:"team"`
}

func toTeamMember(m repository.TeamMember) teamMemberBody {
	return teamMemberBody{
		User:      toUserBody(m.User),
		Role:      m.Role,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}
}

func toTeamMembers(ms []repository.TeamMember) []teamMemberBody {
	out := make([]teamMemberBody, 0, len(ms))
	for _, m := range ms {
		out = append(out, toTeamMember(m))
	}
	return out
}

func toTeamInvite(i repository.TeamInvite) teamInviteBody {
	return teamInviteBody{
		ID:          i.ID,
		TeamID:      i.TeamID,
		Email:       i.Email,
		Role:        i.Role,
		Status:      i.Status,
		ExpiresAt:   i.ExpiresAt,
		AcceptedAt:  i.AcceptedAt,
		DeclinedAt:  i.DeclinedAt,
		CancelledAt: i.CancelledAt,
		LastSentAt:  i.LastSentAt,
		CreatedAt:   i.CreatedAt,
		UpdatedAt:   i.UpdatedAt,
	}
}

func toTeamInvites(is []repository.TeamInvite) []teamInviteBody {
	out := make([]teamInviteBody, 0, len(is))
	for _, i := range is {
		out = append(out, toTeamInvite(i))
	}
	return out
}

func toIncomingTeamInvite(i repository.IncomingTeamInvite) incomingTeamInviteBody {
	return incomingTeamInviteBody{
		Invite: toTeamInvite(i.Invite),
		Team: teamBody{
			ID:          i.Team.ID,
			Name:        i.Team.Name,
			OwnerUserID: i.Team.OwnerUserID,
			Role:        i.Invite.Role,
		},
	}
}

func toIncomingTeamInvites(is []repository.IncomingTeamInvite) []incomingTeamInviteBody {
	out := make([]incomingTeamInviteBody, 0, len(is))
	for _, i := range is {
		out = append(out, toIncomingTeamInvite(i))
	}
	return out
}

func toTeamBody(t repository.Team) map[string]any {
	return map[string]any{
		"id":          t.ID,
		"name":        t.Name,
		"ownerUserId": t.OwnerUserID,
	}
}

// ----- handlers -----

func (s *Server) handleListTeamMembers(w http.ResponseWriter, r *http.Request) {
	teamID, ok := parseUUIDParam(w, r, "teamID")
	if !ok {
		return
	}
	actor, _ := userFromContext(r.Context())
	members, err := s.teamService.ListMembers(r.Context(), teamID, actor.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": toTeamMembers(members)})
}

func (s *Server) handleInviteTeamMember(w http.ResponseWriter, r *http.Request) {
	teamID, ok := parseUUIDParam(w, r, "teamID")
	if !ok {
		return
	}
	var req inviteTeamMemberRequest
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	actor, _ := userFromContext(r.Context())
	outcome, err := s.teamService.Invite(r.Context(), teamID, service.InviteInput{
		Email: req.Email, Role: req.Role,
	}, actor.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	// Per OpenAPI: 202 Accepted, no response body required. The raw token
	// is intentionally kept out of the response — production sends it by
	// email. Tests can read it from the service-level outcome via a test
	// hook (not exposed here).
	_ = outcome
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) handleListTeamInvites(w http.ResponseWriter, r *http.Request) {
	teamID, ok := parseUUIDParam(w, r, "teamID")
	if !ok {
		return
	}
	actor, _ := userFromContext(r.Context())
	invites, err := s.teamService.ListInvites(r.Context(), teamID, actor.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invites": toTeamInvites(invites)})
}

func (s *Server) handleListIncomingInvites(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	invites, err := s.teamService.ListIncomingInvites(r.Context(), actor.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invites": toIncomingTeamInvites(invites)})
}

func (s *Server) handleCancelTeamInvite(w http.ResponseWriter, r *http.Request) {
	teamID, ok := parseUUIDParam(w, r, "teamID")
	if !ok {
		return
	}
	inviteID, ok := parseUUIDParam(w, r, "inviteID")
	if !ok {
		return
	}
	actor, _ := userFromContext(r.Context())
	if err := s.teamService.CancelInvite(r.Context(), teamID, inviteID, actor.ID); err != nil {
		writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleResendTeamInvite(w http.ResponseWriter, r *http.Request) {
	teamID, ok := parseUUIDParam(w, r, "teamID")
	if !ok {
		return
	}
	inviteID, ok := parseUUIDParam(w, r, "inviteID")
	if !ok {
		return
	}
	actor, _ := userFromContext(r.Context())
	outcome, err := s.teamService.ResendInvite(r.Context(), teamID, inviteID, actor.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, toTeamInvite(*outcome.Invite))
}

func (s *Server) handleUpdateTeamMemberRole(w http.ResponseWriter, r *http.Request) {
	teamID, ok := parseUUIDParam(w, r, "teamID")
	if !ok {
		return
	}
	userID, ok := parseUUIDParam(w, r, "userID")
	if !ok {
		return
	}
	var req updateMemberRoleRequest
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	actor, _ := userFromContext(r.Context())
	member, err := s.teamService.UpdateMemberRole(r.Context(), teamID, userID, req.Role, actor.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toTeamMember(*member))
}

func (s *Server) handleRemoveTeamMember(w http.ResponseWriter, r *http.Request) {
	teamID, ok := parseUUIDParam(w, r, "teamID")
	if !ok {
		return
	}
	userID, ok := parseUUIDParam(w, r, "userID")
	if !ok {
		return
	}
	actor, _ := userFromContext(r.Context())
	if err := s.teamService.RemoveMember(r.Context(), teamID, userID, actor.ID); err != nil {
		writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAcceptInvite(w http.ResponseWriter, r *http.Request) {
	var req inviteTokenRequest
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if req.Token == "" {
		writeError(w, http.StatusBadRequest, "invalid_input", "token is required")
		return
	}
	actor, _ := userFromContext(r.Context())
	team, err := s.teamService.AcceptInvite(r.Context(), req.Token, actor.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toTeamBody(*team))
}

func (s *Server) handleAcceptIncomingInvite(w http.ResponseWriter, r *http.Request) {
	inviteID, ok := parseUUIDParam(w, r, "inviteID")
	if !ok {
		return
	}
	actor, _ := userFromContext(r.Context())
	team, err := s.teamService.AcceptIncomingInvite(r.Context(), inviteID, actor.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toTeamBody(*team))
}

func (s *Server) handleDeclineInvite(w http.ResponseWriter, r *http.Request) {
	var req inviteTokenRequest
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if req.Token == "" {
		writeError(w, http.StatusBadRequest, "invalid_input", "token is required")
		return
	}
	if err := s.teamService.DeclineInvite(r.Context(), req.Token); err != nil {
		writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
