package apitokens

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"
)

// AccessToken is the API token the current request authenticated with, from
// [Current].
type AccessToken struct {
	// ID is the token's key.
	ID int64
	// Name is the token's name.
	Name string
	// Abilities lists what the token may do.
	Abilities []string
	// ExpiresAt is when the token stops working, or nil for never.
	ExpiresAt *time.Time
}

// Can reports whether the token may perform ability. "*" allows everything.
func (t AccessToken) Can(ability string) bool {
	return allows(t.Abilities, ability)
}

// Cant reports whether the token may not perform ability.
func (t AccessToken) Cant(ability string) bool {
	return !t.Can(ability)
}

type currentKey struct{}

// current holds the token that [Authenticate]'s guard accepted. auth.Via
// passes the guard the request but not the context its handler receives, so
// the middleware puts this holder on the context first and the guard fills
// it in.
type current struct {
	token *AccessToken
}

// Current returns the token that the current request authenticated with, or
// false when it didn't authenticate with one, such as a request the session
// authenticated or one sent with ActingAs in a test.
func Current(ctx context.Context) (AccessToken, bool) {
	holder, ok := ctx.Value(currentKey{}).(*current)
	if !ok || holder.token == nil {
		return AccessToken{}, false
	}
	token := *holder.token
	token.Abilities = slices.Clone(token.Abilities)

	return token, true
}

// Authenticate returns a middleware that authenticates each request by the
// token in its Authorization: Bearer header, as a request guard for auth.Via.
// users finds the token's owner: pass your application's own auth.Users, or
// auth.ModelUsers[U]{}.
//
//	route.Middleware(apitokens.Authenticate[models.User](models.Users{})).Group(func(route *routing.Router) {
//		route.Get("/me", users.Me)
//	})
//
// A request without an acceptable token gets what auth.Authenticate gives a
// guest: a 401 on an API route. A token is acceptable when its secret
// matches, it belongs to a user of type U, it hasn't expired, and users finds
// its owner. Each use records the token's last_used_at and makes the token
// available to [Current] and the [All] and [Any] middleware.
func Authenticate[U Tokenable](users Users[U]) web.Middleware {
	if users == nil || reflect.ValueOf(users).Kind() == reflect.Pointer && reflect.ValueOf(users).IsNil() {
		panic(fmt.Sprintf("apitokens.Authenticate needs users that find a token's owner: pass auth.ModelUsers[%[1]s]{} or your own auth.Users[%[1]s]", reflect.TypeFor[U]()))
	}

	return authenticate[U]{users: users}
}

type authenticate[U Tokenable] struct {
	users Users[U]
}

func (m authenticate[U]) Handle(r *web.Request, next web.Next) *web.Response {
	holder := &current{}
	r = r.WithContext(context.WithValue(r.Context(), currentKey{}, holder))

	guard := func(r *web.Request) (*U, error) {
		user, token, err := m.owner(r)
		if user != nil {
			holder.token = token
		}

		return user, err
	}

	return auth.Via(guard).Handle(r, next)
}

// owner returns the user that the request's token belongs to, with the token,
// or nil when the request has no acceptable token.
func (m authenticate[U]) owner(r *web.Request) (*U, *AccessToken, error) {
	text := r.BearerToken()
	if text == "" {
		return nil, nil, nil
	}
	token, err := FindByPlainText(r, text)
	if err != nil || token == nil {
		return nil, nil, err
	}

	var zero U
	if token.TokenableType != zero.TokenableType() || token.IsExpired(r) {
		return nil, nil, nil
	}
	user, err := m.users.Find(r, token.TokenableID)
	if err != nil || user == nil {
		return nil, nil, err
	}

	// Using a token isn't an edit, so updated_at keeps its value.
	_, err = model.Query[PersonalAccessToken]().WhereEq("id", token.ID).Update(r, db.Values{
		"last_used_at": date.Now(r),
		"updated_at":   db.Raw("updated_at"),
	})
	if err != nil {
		return nil, nil, err
	}

	return user, &AccessToken{
		ID:        token.ID,
		Name:      token.Name,
		Abilities: token.Abilities.V,
		ExpiresAt: token.ExpiresAt,
	}, nil
}
