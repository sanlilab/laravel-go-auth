package twofactor_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/sanlilab/laravel-go-auth/twofactor"
)

func TestTheChallengeRouteIsNamed(t *testing.T) {
	client := newApp(t)

	if got := client.Route("twofactor.login"); !strings.HasSuffix(got, "/two-factor-challenge") {
		t.Fatalf("twofactor.login is %q, want /two-factor-challenge", got)
	}
}

func TestTheChallengeRouteMayMove(t *testing.T) {
	client := newApp(t, laraveltest.Env(testEnv(map[string]string{"TWO_FACTOR_PATH": "/giris/dogrulama"})))
	client.Freeze()
	user, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	client.Travel(30 * time.Second)

	logIn(client, "taylor@laravel.com")
	client.Post("/giris/dogrulama", url.Values{"code": {codeAt(t, setup, client.Now())}}).
		AssertRedirect("/").
		AssertAuthenticatedAs(&user)
}

func TestTheChallengeRedirectsToTheConfiguredPage(t *testing.T) {
	client := newApp(t, laraveltest.Env(testEnv(map[string]string{"TWO_FACTOR_REDIRECT": "/dashboard"})))
	client.Freeze()
	_, setup := userWithTwoFactor(t, client, "taylor@laravel.com")
	client.Travel(30 * time.Second)

	logIn(client, "taylor@laravel.com")
	client.WithoutRedirects().Post("/two-factor-challenge", url.Values{"code": {codeAt(t, setup, client.Now())}}).
		AssertRedirect("/dashboard")
}

// ownChallenge is an application's own challenge handler around ReadAnswer
// and PassChallenge.
func ownChallenge(r *web.Request) *web.Response {
	answer, err := twofactor.ReadAnswer(r)
	if err != nil {
		return web.Fail(err)
	}
	user, err := twofactor.PassChallenge[User](r, answer)
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(fmt.Sprintf("/panel/%d", user.ID))
}

func withoutPackageRoutes(t testing.TB) *laraveltest.Client {
	t.Helper()

	opts := options()
	web := opts.Routes.Web
	opts.Routes.Web = func(route *routing.Router, cfg *config.Config) {
		web(route, cfg)
		route.Post("/two-factor-challenge", ownChallenge)
	}

	return newAppWith(t, opts, laraveltest.Env(testEnv(map[string]string{"TWO_FACTOR_ROUTES": "false"})))
}

func TestTurningTheRoutesOffLeavesThePathToTheApplication(t *testing.T) {
	client := withoutPackageRoutes(t)
	client.Freeze()
	user, setup := userWithTwoFactor(t, client, "taylor@laravel.com")

	logIn(client, "taylor@laravel.com")
	client.Post("/two-factor-challenge", url.Values{"recovery_code": {setup.RecoveryCodes()[0].Reveal()}}).
		AssertRedirect(fmt.Sprintf("/panel/%d", user.ID)).
		AssertAuthenticatedAs(&user)
}

func TestTheApplicationsOwnHandlerNeedsAPendingLogin(t *testing.T) {
	client := withoutPackageRoutes(t)

	answer(client, "code", "123456").AssertUnauthorized().AssertError(twofactor.ErrNoPendingLogin)
}

func TestHasPendingChallenge(t *testing.T) {
	opts := options()
	web0 := opts.Routes.Web
	opts.Routes.Web = func(route *routing.Router, cfg *config.Config) {
		web0(route, cfg)
		route.Get("/two-factor-challenge", func(r *web.Request) *web.Response {
			if !twofactor.HasPendingChallenge(r) {
				return web.Redirect("/login")
			}
			return web.Text("Enter the code from your authenticator app.")
		})
	}
	client := newAppWith(t, opts)
	client.Freeze()
	userWithTwoFactor(t, client, "taylor@laravel.com")

	client.WithoutRedirects().Get("/two-factor-challenge").AssertRedirect("/login")
	logIn(client, "taylor@laravel.com")
	client.Get("/two-factor-challenge").AssertOK().AssertSee("authenticator app")
}

var _ laravel.Package = twofactor.New[User](activeUsers{})
