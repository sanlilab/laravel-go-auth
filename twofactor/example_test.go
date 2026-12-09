package twofactor_test

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	laravel "go.laravel.com"

	"github.com/sanlilab/laravel-go-auth/twofactor"
)

// These examples compile the guides' main snippets, so an API change that
// breaks them fails the build.

func ExampleNew() {
	_ = laravel.Options{
		Packages: []laravel.Package{
			twofactor.New[User](auth.ModelUsers[User]{}, func(cfg *twofactor.Config) {
				cfg.Issuer = "Acme"
				cfg.RecoveryCodes = 10
			}),
		},
	}
}

func ExampleEnable() {
	enable := func(r *web.Request) *web.Response {
		setup, err := twofactor.Enable(r, auth.User[User](r))
		if err != nil {
			return web.Fail(err)
		}

		codes := []string{}
		for _, code := range setup.RecoveryCodes() {
			codes = append(codes, code.Reveal())
		}

		return web.JSON(map[string]any{
			"qr_code_svg":    setup.QRCodeSVG(),
			"setup_key":      setup.SetupKey().Reveal(),
			"recovery_codes": codes,
		})
	}
	_ = enable
}

func ExamplePassChallenge() {
	answer := func(r *web.Request) *web.Response {
		answer, err := twofactor.ReadAnswer(r)
		if err != nil {
			return web.Fail(err)
		}
		if _, err := twofactor.PassChallenge[User](r, answer); err != nil {
			return web.Fail(err)
		}

		return auth.RedirectIntendedRoute("dashboard")
	}
	_ = answer
}

func ExampleRequired() {
	_ = func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}, twofactor.Required[User]{RedirectTo: "/settings/security"}).
			Get("/admin", text("admin"))
	}
}

func ExampleHasPendingChallenge() {
	show := func(r *web.Request) *web.Response {
		if !twofactor.HasPendingChallenge(r) {
			return web.RedirectRoute("login")
		}

		return web.View("auth/two-factor-challenge", nil)
	}
	_ = show
}
