package server

import (
	"context"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// ctxKey is an unexported type so middlewares in other packages cannot
// silently collide with our context keys.
type ctxKey int

const (
	ctxKeySession ctxKey = iota
	ctxKeyUser
)

// withSession returns a derived context carrying the session.
func withSession(ctx context.Context, s repository.Session) context.Context {
	return context.WithValue(ctx, ctxKeySession, s)
}

// withUser returns a derived context carrying the user.
func withUser(ctx context.Context, u repository.User) context.Context {
	return context.WithValue(ctx, ctxKeyUser, u)
}

// sessionFromContext reports the session and whether one was attached.
func sessionFromContext(ctx context.Context) (repository.Session, bool) {
	v, ok := ctx.Value(ctxKeySession).(repository.Session)
	return v, ok
}

// userFromContext reports the user and whether one was attached.
func userFromContext(ctx context.Context) (repository.User, bool) {
	v, ok := ctx.Value(ctxKeyUser).(repository.User)
	return v, ok
}
