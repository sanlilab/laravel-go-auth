// Package passkeys lets users of a Laravel Go application log in with
// passkeys (WebAuthn): Face ID, Touch ID, Windows Hello, a password manager,
// or a security key, without a username or a password.
//
// A user registers a passkey from a settings page while logged in, and from
// then on logs in by choosing it in the browser's dialog or autofill. The
// server stores only public keys. Install the package for the user type that
// auth.Session logs in:
//
//	Packages: []laravel.Package{passkeys.New[models.User](models.Users{})},
package passkeys

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/sanlilab/laravel-go-auth/passkeys/migrations"
)

// ceremonyTimeout is how long the server waits for the browser's answer, the
// browser's default timeout.
const ceremonyTimeout = 5 * time.Minute

//go:embed public
var public embed.FS

// Config is the package's settings.
type Config struct {
	// RelyingPartyID is the domain passkeys are bound to. PASSKEYS_RP_ID
	// sets it, and it defaults to the origin's host.
	RelyingPartyID string
	// Origin is the one origin browsers may call from. PASSKEYS_ORIGIN sets
	// it, and it defaults to APP_URL.
	Origin string
	// RelyingPartyName is the name browsers show while asking for a passkey.
	// PASSKEYS_RP_NAME sets it, and it defaults to APP_NAME.
	RelyingPartyName string
	// AttemptsPerMinute is how many passkey logins each client may attempt
	// per minute. A successful login starts the count over.
	// PASSKEYS_ATTEMPTS_PER_MINUTE sets it, 10 by default.
	AttemptsPerMinute int
	// LoginOptionsPerMinute is how many passkey logins each client may start
	// per minute, by asking for login options.
	// PASSKEYS_LOGIN_OPTIONS_PER_MINUTE sets it, 30 by default.
	LoginOptionsPerMinute int
	// Routes turns the package's six routes on. PASSKEYS_ROUTES sets it, on
	// by default.
	Routes bool
	// ManagePath is where the routes that register, list, and delete the
	// logged-in user's passkeys live. PASSKEYS_MANAGE_PATH sets it,
	// "/user/passkeys" by default.
	ManagePath string
	// LoginPath is where the two login routes live. PASSKEYS_LOGIN_PATH sets
	// it, "/login/passkey" by default.
	LoginPath string
	// ManageMiddleware runs on the four routes that manage passkeys, after
	// auth.Authenticate, such as a password confirmation.
	ManageMiddleware []web.Middleware
}

// Passkeys is the passkeys package for users of type U. Install it with
// laravel.Options.Packages.
type Passkeys[U User] struct {
	users     Users[U]
	configure []func(cfg *Config)
	cfg       Config
	webauthn  *webauthn.WebAuthn
}

// New returns the package for users of type U. users finds the owner of the
// passkey a login presents: pass your application's own auth.Users, or
// auth.ModelUsers[U]{}. Each configure function changes the settings that the
// package read from the environment.
func New[U User](users Users[U], configure ...func(cfg *Config)) *Passkeys[U] {
	mustHaveUsers[U](users)

	return &Passkeys[U]{users: users, configure: configure}
}

// Register installs the package: its settings, the passkeys migration, the
// browser helper at /vendor/passkeys/passkeys.js, and its routes. The
// application refuses to start when the settings can't work, such as an
// origin that isn't a URL.
func (p *Passkeys[U]) Register(app *laravel.Registrar) error {
	env := app.Env()
	appCfg := app.Config()
	cfg := Config{
		RelyingPartyID:        env.String("PASSKEYS_RP_ID", ""),
		Origin:                env.String("PASSKEYS_ORIGIN", appCfg.App.URL),
		RelyingPartyName:      env.String("PASSKEYS_RP_NAME", appCfg.App.Name),
		AttemptsPerMinute:     env.Int("PASSKEYS_ATTEMPTS_PER_MINUTE", 10),
		LoginOptionsPerMinute: env.Int("PASSKEYS_LOGIN_OPTIONS_PER_MINUTE", 30),
		Routes:                env.Bool("PASSKEYS_ROUTES", true),
		ManagePath:            env.String("PASSKEYS_MANAGE_PATH", "/user/passkeys"),
		LoginPath:             env.String("PASSKEYS_LOGIN_PATH", "/login/passkey"),
	}
	for _, change := range p.configure {
		change(&cfg)
	}
	relyingParty, err := cfg.relyingParty()
	if err != nil {
		return err
	}
	p.cfg, p.webauthn = cfg, relyingParty

	assets, err := fs.Sub(public, "public")
	if err != nil {
		return err
	}

	app.Services(p)
	app.Migrations(migrations.All...)
	app.Assets("passkeys", assets)
	if cfg.Routes {
		app.Web(p.routes)
	}

	return nil
}

func (p *Passkeys[U]) routes(route *routing.Router, _ *config.Config) {
	manage := append([]web.Middleware{auth.Authenticate{}}, p.cfg.ManageMiddleware...)
	route.Middleware(manage...).Group(func(route *routing.Router) {
		route.Post(p.cfg.ManagePath+"/options", p.Options).Name("passkeys.options")
		route.Post(p.cfg.ManagePath, p.Store).Name("passkeys.store")
		route.Get(p.cfg.ManagePath, p.Index).Name("passkeys.index")
		route.Delete(p.cfg.ManagePath+"/{passkey}", p.Destroy).Name("passkeys.destroy")
	})
	route.Post(p.cfg.LoginPath+"/options", p.LoginOptions).Name("passkeys.login.options")
	route.Post(p.cfg.LoginPath, p.Login).Name("passkeys.login")
}

// relyingParty checks the settings and builds the server side of WebAuthn.
func (cfg Config) relyingParty() (*webauthn.WebAuthn, error) {
	switch {
	case cfg.AttemptsPerMinute < 1:
		return nil, fmt.Errorf("PASSKEYS_ATTEMPTS_PER_MINUTE is %d, so no passkey could ever log in: allow at least 1", cfg.AttemptsPerMinute)
	case cfg.LoginOptionsPerMinute < 1:
		return nil, fmt.Errorf("PASSKEYS_LOGIN_OPTIONS_PER_MINUTE is %d, so no passkey could ever log in: allow at least 1", cfg.LoginOptionsPerMinute)
	case cfg.Routes && (!strings.HasPrefix(cfg.ManagePath, "/") || !strings.HasPrefix(cfg.LoginPath, "/")):
		return nil, fmt.Errorf("PASSKEYS_MANAGE_PATH %q and PASSKEYS_LOGIN_PATH %q must start with /", cfg.ManagePath, cfg.LoginPath)
	}

	origin, err := url.Parse(cfg.Origin)
	if err != nil || (origin.Scheme != "https" && origin.Scheme != "http") || origin.Hostname() == "" {
		return nil, fmt.Errorf("the origin %q isn't an http or https URL with a host: set PASSKEYS_ORIGIN or APP_URL", cfg.Origin)
	}
	host := origin.Hostname()
	if net.ParseIP(host) != nil {
		return nil, fmt.Errorf("the origin %q's host is an IP address, which can't be a relying party ID: use http://localhost in development", cfg.Origin)
	}
	id := cfg.RelyingPartyID
	if id == "" {
		id = host
	}
	if host != id && !strings.HasSuffix(host, "."+id) {
		return nil, fmt.Errorf("the relying party ID %q isn't the origin %q's host or a domain it belongs to: set PASSKEYS_RP_ID", id, cfg.Origin)
	}

	relyingParty, err := webauthn.New(&webauthn.Config{
		RPID:          id,
		RPDisplayName: cfg.RelyingPartyName,
		RPOrigins:     []string{origin.Scheme + "://" + origin.Host},
		Timeouts: webauthn.TimeoutsConfig{
			Login:        webauthn.TimeoutConfig{Enforce: true, Timeout: ceremonyTimeout, TimeoutUVD: ceremonyTimeout},
			Registration: webauthn.TimeoutConfig{Enforce: true, Timeout: ceremonyTimeout, TimeoutUVD: ceremonyTimeout},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("the relying party %q at %q: %w", id, cfg.Origin, err)
	}

	return relyingParty, nil
}

// Config returns the settings the package registered with.
func (p *Passkeys[U]) Config() Config {
	return p.cfg
}

// From returns the Passkeys that ctx's application installed for users of
// type U. It panics when the application didn't list passkeys.New[U] in
// laravel.Options.Packages.
func From[U User](ctx context.Context) *Passkeys[U] {
	return laravel.ServicesOf[*Passkeys[U]](ctx)
}
