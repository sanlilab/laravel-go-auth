package passkeys_test

import (
	"net/http"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/sanlilab/laravel-go-auth/passkeys"
)

// These examples compile the guides' main snippets, so an API change that
// breaks them fails the build.

func passwordConfirmed(r *web.Request, next web.Next) *web.Response {
	confirmedAt, ok := r.Session().Value[int64]("auth.password_confirmed_at")
	if !ok || date.Now(r).Unix()-confirmedAt > 15*60 {
		return web.Abort(http.StatusLocked)
	}

	return next(r)
}

func ExampleNew() {
	_ = laravel.Options{
		Packages: []laravel.Package{
			passkeys.New[User](auth.ModelUsers[User]{}, func(cfg *passkeys.Config) {
				cfg.RelyingPartyID = "example.com"
				cfg.RelyingPartyName = "Acme"
				cfg.ManageMiddleware = []web.Middleware{
					web.MiddlewareFunc(passwordConfirmed),
					middleware.ThrottlePerMinute(30).WithBucket("passkeys"),
				}
			}),
		},
	}
}

func ExampleRegister() {
	type newPasskey struct {
		Name       string                          `json:"name"`
		Credential passkeys.RegistrationCredential `json:"credential"`
	}
	store := func(r *web.Request) *web.Response {
		form, err := r.Bind[newPasskey]()
		if err != nil {
			return web.Fail(err)
		}
		passkey, err := passkeys.Register(r, auth.User[User](r), form.Name, form.Credential)
		if err != nil {
			return web.Fail(err)
		}

		return web.Created(passkey)
	}
	_ = store
}

func ExampleVerifyLogin() {
	type passkeyLogin struct {
		Credential passkeys.LoginCredential `json:"credential"`
		Remember   bool                     `json:"remember"`
	}
	login := func(r *web.Request) *web.Response {
		form, err := r.Bind[passkeyLogin]()
		if err != nil {
			return web.Fail(err)
		}
		user, err := passkeys.VerifyLogin[User](r, form.Credential)
		if err != nil {
			return web.Fail(err)
		}
		if err := auth.Login(r, user, form.Remember); err != nil {
			return web.Fail(err)
		}

		return web.JSON(passkeys.LoginResponse{})
	}

	pk := passkeys.New[User](auth.ModelUsers[User]{}, func(cfg *passkeys.Config) { cfg.Routes = false })
	_ = func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Post("/user/passkeys/options", pk.Options)
			route.Post("/user/passkeys", pk.Store)
			route.Get("/user/passkeys", pk.Index)
			route.Delete("/user/passkeys/{passkey}", pk.Destroy)
		})
		route.Middleware(middleware.ThrottlePerMinute(600).WithBucket("passkey-login").Globally()).Group(func(route *routing.Router) {
			route.Post("/login/passkey/options", pk.LoginOptions)
			route.Post("/login/passkey", login)
		})
	}
}

func ExampleList() {
	forget := func(r *web.Request) *web.Response {
		id, err := r.PathInt("passkey")
		if err != nil {
			return web.Fail(err)
		}
		if err := passkeys.Delete(r, auth.User[User](r), id); err != nil {
			return web.Fail(err)
		}

		return web.Back()
	}
	_ = forget
}
