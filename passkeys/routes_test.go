package passkeys_test

import (
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/sanlilab/laravel-go-auth/passkeys"
)

func TestTheRoutesAreNamed(t *testing.T) {
	client := newApp(t)

	for name, path := range map[string]string{
		"passkeys.options":       "/user/passkeys/options",
		"passkeys.store":         "/user/passkeys",
		"passkeys.index":         "/user/passkeys",
		"passkeys.login.options": "/login/passkey/options",
		"passkeys.login":         "/login/passkey",
	} {
		if got := client.Route(name); !strings.HasSuffix(got, path) {
			t.Errorf("%s is %q, want %s", name, got, path)
		}
	}
	if got := client.Route("passkeys.destroy", "passkey", 7); !strings.HasSuffix(got, "/user/passkeys/7") {
		t.Errorf("passkeys.destroy is %q, want /user/passkeys/7", got)
	}
}

func TestTheRoutesMayMove(t *testing.T) {
	client := newApp(t, laraveltest.Env(testEnv(map[string]string{
		"PASSKEYS_MANAGE_PATH": "/hesap/anahtarlar",
		"PASSKEYS_LOGIN_PATH":  "/giris/anahtar",
	})))
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.registerPath, browser.loginPath = "/hesap/anahtarlar", "/giris/anahtar"

	browser.register(&user, "MacBook").AssertCreated()
	browser.logIn().AssertOK().AssertAuthenticatedAs(&user)
	client.WithHeader("Accept", "application/json").Post("/login/passkey/options", nil).AssertNotFound()
}

func TestTheManagementRoutesRunTheApplicationsMiddleware(t *testing.T) {
	locked := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		return web.Abort(http.StatusLocked)
	})
	client := newAppWith(t, options(passkeys.New[User](activeUsers{}, func(cfg *passkeys.Config) {
		cfg.ManageMiddleware = []web.Middleware{locked}
	})))
	user := createUser(t, client, "taylor@laravel.com")

	client.ActingAs(&user).Post("/user/passkeys/options", nil).AssertStatus(http.StatusLocked)
	client.WithHeader("Accept", "application/json").Post("/login/passkey/options", nil).AssertOK()
}

// ownLogin is an application's own login handler around VerifyLogin, which
// asks some users for a second factor instead of logging them in.
func ownLogin(r *web.Request) *web.Response {
	body, err := r.Bind[struct {
		Credential passkeys.LoginCredential `json:"credential"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	user, err := passkeys.VerifyLogin[User](r, body.Credential)
	if err != nil {
		return web.Fail(err)
	}
	if user.Name == "Second factor" {
		return web.JSON(passkeys.LoginResponse{TwoFactor: true})
	}
	if err := auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}

	return web.JSON(passkeys.LoginResponse{})
}

func withOwnLogin(t testing.TB) *laraveltest.Client {
	t.Helper()

	pk := passkeys.New[User](activeUsers{}, func(cfg *passkeys.Config) { cfg.Routes = false })
	opts := options(pk)
	opts.Routes.Web = func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Post("/user/passkeys/options", pk.Options)
			route.Post("/user/passkeys", pk.Store)
		})
		route.Post("/login/passkey/options", pk.LoginOptions)
		route.Post("/login/passkey", ownLogin)
	}

	return newAppWith(t, opts)
}

func TestAnApplicationsOwnLoginHandlerDecidesWhatFollows(t *testing.T) {
	client := withOwnLogin(t)
	user := createUser(t, client, "taylor@laravel.com")
	browser := newBrowser(t, client)
	browser.register(&user, "MacBook").AssertCreated()

	browser.logIn().AssertOK().AssertExactJSON(map[string]any{"two_factor": false}).AssertAuthenticatedAs(&user)
	client.WithHeader("Accept", "application/json").Get("/user/passkeys").AssertMethodNotAllowed()
}

func TestVerifyingALoginNamesTheOwnerWithoutLoggingThemIn(t *testing.T) {
	client := withOwnLogin(t)
	user := User{Name: "Second factor", Email: "taylor@laravel.com", Password: "password"}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}
	browser := newBrowser(t, client)
	browser.register(&user, "MacBook").AssertCreated()

	browser.logIn().AssertOK().AssertExactJSON(map[string]any{"two_factor": true}).AssertGuest()
}

func TestTheBrowserHelperIsServed(t *testing.T) {
	client := newApp(t)

	client.Get("/vendor/passkeys/passkeys.js").AssertOK().AssertSee("export async function loginWithPasskey")
	client.Get("/vendor/passkeys/passkeys.d.ts").AssertOK().AssertSee("registerPasskey")
}
