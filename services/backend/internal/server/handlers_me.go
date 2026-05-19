package server

import "net/http"

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user, _ := userFromContext(r.Context())
	me, err := s.userService.GetMe(r.Context(), user.ID)
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, meResponse{
		authResponse: authResponse{
			User:  toUserBody(me.User),
			Teams: toTeamBodies(me.Teams),
		},
		IsAdmin: me.IsAdmin,
	})
}
