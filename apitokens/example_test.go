package apitokens_test

import (
	"context"
	"net/http"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"
	"go.laravel.com/web"

	"github.com/sanlilab/laravel-go-auth/apitokens"
)

// These examples compile the guides' main snippets, so an API change that
// breaks them fails the build.

func ExampleNew() {
	_ = laravel.Options{
		Packages: []laravel.Package{
			apitokens.New(func(cfg *apitokens.Config) {
				cfg.Prefix = "acme_"
				cfg.Expiration = 90 * 24 * time.Hour
			}),
		},
	}
}

func ExampleCreate() {
	store := func(r *web.Request) *web.Response {
		token, err := apitokens.Create(r, auth.User[User](r), "deploy-bot",
			[]string{"servers:read", "servers:deploy"},
			apitokens.ExpiresIn(30*24*time.Hour))
		if err != nil {
			return web.Fail(err)
		}

		return web.JSON(map[string]any{"id": token.Token.ID, "token": token.PlainText.Reveal()})
	}
	_ = store
}

func ExampleAuthenticate() {
	_ = func(route *routing.Router, _ *config.Config) {
		route.Middleware(
			apitokens.Authenticate[User](auth.ModelUsers[User]{}),
			middleware.ThrottlePerMinute(60),
		).Group(func(route *routing.Router) {
			route.Middleware(apitokens.All("servers:read")).Get("/servers", text("servers"))
			route.Middleware(apitokens.Any("servers:delete", "servers:admin")).Delete("/servers/{server}", text("deleted"))
		})
	}
}

func ExampleCurrent() {
	destroy := func(r *web.Request) *web.Response {
		token, ok := apitokens.Current(r)
		if !ok {
			return web.Fail(apitokens.ErrNoToken)
		}
		if token.Cant("servers:delete") && token.Cant("servers:admin") {
			return web.Abort(http.StatusForbidden)
		}

		return web.NoContent()
	}
	_ = destroy
}

func ExampleRevokeToken() {
	destroy := func(r *web.Request) *web.Response {
		id, err := r.PathInt("token")
		if err != nil {
			return web.Fail(err)
		}
		if err := apitokens.RevokeToken(r, auth.User[User](r), id); err != nil {
			return web.Fail(err)
		}

		return web.Back()
	}
	_ = destroy
}

func ExamplePruneExpired() {
	_ = func(_ context.Context, s *schedule.Schedule) {
		s.Command("apitokens:prune-expired --hours=24").Daily()
	}
}
