package twofactor

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"
)

// Required is a middleware that lets only users with two-factor
// authentication on through, such as on an admin area. Put it after
// auth.Authenticate:
//
//	route.Middleware(auth.Authenticate{}, twofactor.Required[models.User]{RedirectTo: "/settings/security"}).
//		Get("/admin", admin.Show)
//
// Other users get a 403 with [ErrRequired], or a redirect to RedirectTo when
// it's set and the request doesn't expect JSON. Guests get ErrRequired too.
type Required[U User] struct {
	// RedirectTo is the page where users turn two-factor authentication on.
	// Browsers go there instead of getting the 403.
	RedirectTo string
}

func (m Required[U]) Handle(r *web.Request, next web.Next) *web.Response {
	if user := auth.User[U](r); user != nil {
		enabled, err := IsEnabled(r, user)
		if err != nil {
			return web.Fail(err)
		}
		if enabled {
			return next(r)
		}
	}

	if m.RedirectTo != "" && !r.ExpectsJSON() {
		return web.Redirect(m.RedirectTo)
	}

	return web.Fail(ErrRequired)
}
