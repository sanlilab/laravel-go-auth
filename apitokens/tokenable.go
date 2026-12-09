package apitokens

import (
	"context"
	"net/http"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"
)

// Tokenable is a user type that can own API tokens. Implement it on your
// user model with value receivers, next to auth.Authenticatable:
//
//	func (User) TokenableType() string { return "user" }
type Tokenable interface {
	auth.Authenticatable
	// TokenableType names the user type in each token it owns, such as
	// "user". Give every user type its own name, and never change it once
	// tokens exist: [Authenticate] accepts only tokens stored with its
	// type's name.
	TokenableType() string
}

// Users finds the owner of a token by its AuthIdentifier. auth.ModelUsers
// and every auth.Users implement it, so pass the same value as your
// application's laravel.Options.Users, or auth.ModelUsers[U]{}. Return nil,
// nil for a user who may not use tokens, such as a suspended account.
type Users[U any] interface {
	Find(ctx context.Context, id string) (*U, error)
}

// ErrTokenNotFound is the 404 that [RevokeToken] returns for a key that isn't
// one of the user's tokens.
var ErrTokenNotFound error = &web.Error{Status: http.StatusNotFound}

// Option changes how [Create] makes a token.
type Option func(e *expiry)

type expiryKind int

const (
	byConfig expiryKind = iota
	atTime
	afterSpan
	noExpiry
)

type expiry struct {
	kind expiryKind
	at   time.Time
	in   time.Duration
}

// ExpiresIn makes the token expire d from now, instead of after
// API_TOKENS_EXPIRATION.
func ExpiresIn(d time.Duration) Option {
	return func(e *expiry) { *e = expiry{kind: afterSpan, in: d} }
}

// ExpiresAt makes the token expire at t, instead of after
// API_TOKENS_EXPIRATION.
func ExpiresAt(t time.Time) Option {
	return func(e *expiry) { *e = expiry{kind: atTime, at: t} }
}

// NeverExpires makes the token never expire, even when API_TOKENS_EXPIRATION
// is set.
func NeverExpires() Option {
	return func(e *expiry) { *e = expiry{kind: noExpiry} }
}

// Create stores a new token for user with a name and the abilities it may
// perform, and returns it with its plain text. Show the plain text to the
// user now: it can't be read again.
//
//	token, err := apitokens.Create(r, user, "deploy-bot", []string{"servers:deploy"},
//		apitokens.ExpiresIn(30*24*time.Hour))
func Create[U Tokenable](ctx context.Context, user *U, name string, abilities []string, options ...Option) (*NewToken, error) {
	var e expiry
	for _, option := range options {
		option(&e)
	}

	return issue(ctx, (*user).TokenableType(), (*user).AuthIdentifier(), name, abilities, e.expiresAt(ctx))
}

func (e expiry) expiresAt(ctx context.Context) *time.Time {
	switch e.kind {
	case atTime:
		return &e.at
	case afterSpan:
		t := date.Now(ctx).Add(e.in)
		return &t
	case noExpiry:
		return nil
	}

	lifetime := From(ctx).cfg.Expiration
	if lifetime == 0 {
		return nil
	}
	t := date.Now(ctx).Add(lifetime)

	return &t
}

// TokensOf returns user's tokens, newest first.
func TokensOf[U Tokenable](ctx context.Context, user *U) ([]PersonalAccessToken, error) {
	return ownedBy(user).OrderByDesc("id").Get(ctx)
}

// RevokeToken revokes one of user's tokens by its key, such as one from a
// route. A key that isn't one of user's tokens returns [ErrTokenNotFound], a
// 404, so one user can't revoke another's token.
func RevokeToken[U Tokenable](ctx context.Context, user *U, id int64) error {
	revoked, err := ownedBy(user).WhereEq("id", id).Delete(ctx)
	if err != nil {
		return err
	}
	if revoked == 0 {
		return ErrTokenNotFound
	}

	return nil
}

// RevokeTokens revokes every token user owns, and returns how many there
// were.
func RevokeTokens[U Tokenable](ctx context.Context, user *U) (int64, error) {
	return ownedBy(user).Delete(ctx)
}

func ownedBy[U Tokenable](user *U) *model.Builder[PersonalAccessToken] {
	return model.Query[PersonalAccessToken]().
		WhereEq("tokenable_type", (*user).TokenableType()).
		WhereEq("tokenable_id", (*user).AuthIdentifier())
}
