package apitokens

import (
	"net/http"
	"slices"

	"go.laravel.com/web"
)

// ErrNoToken is the 401 that the [All] and [Any] middleware return to a
// request that didn't authenticate with an API token, including one the
// session authenticated.
var ErrNoToken error = &web.Error{Status: http.StatusUnauthorized, Message: "This request has no API token."}

// MissingAbilityError is the 403 that the [All] and [Any] middleware return
// to a token without an ability the route needs.
type MissingAbilityError struct {
	// Ability names the missing ability: for All, the first one the token
	// lacks, and for Any, the first one listed.
	Ability string
}

func (e *MissingAbilityError) Error() string {
	return "This token is missing the " + e.Ability + " ability."
}

// StatusCode returns 403.
func (*MissingAbilityError) StatusCode() int {
	return http.StatusForbidden
}

// All returns a middleware that lets a request through only when its API
// token has every one of the abilities. Put it after [Authenticate]:
//
//	route.Middleware(apitokens.All("servers:read", "servers:deploy")).Post("/deploys", deploys.Store)
func All(ability string, more ...string) web.Middleware {
	return abilities{list: append([]string{ability}, more...), every: true}
}

// Any returns a middleware that lets a request through only when its API
// token has at least one of the abilities. Put it after [Authenticate]:
//
//	route.Middleware(apitokens.Any("servers:delete", "servers:admin")).Delete("/servers/{server}", servers.Destroy)
func Any(ability string, more ...string) web.Middleware {
	return abilities{list: append([]string{ability}, more...)}
}

type abilities struct {
	list  []string
	every bool
}

func (m abilities) Handle(r *web.Request, next web.Next) *web.Response {
	token, ok := Current(r)
	if !ok {
		return web.Fail(ErrNoToken)
	}
	if missing, ok := m.missing(token); ok {
		return web.Fail(&MissingAbilityError{Ability: missing})
	}

	return next(r)
}

// missing returns the ability to name in the 403, or false when the token may
// pass.
func (m abilities) missing(token AccessToken) (string, bool) {
	if m.every {
		i := slices.IndexFunc(m.list, token.Cant)
		if i < 0 {
			return "", false
		}

		return m.list[i], true
	}
	if slices.ContainsFunc(m.list, token.Can) {
		return "", false
	}

	return m.list[0], true
}
