// Package twofactor adds TOTP two-factor authentication with recovery codes
// to a Laravel Go application, like Laravel Fortify's.
//
// Users scan a QR code with an authenticator app and confirm it with their
// first code. From then on, logging in takes their password and a six-digit
// code, or one of their single-use recovery codes. Secrets are encrypted with
// the application's APP_KEY, recovery codes are stored only as SHA-256
// hashes, each code works once, and wrong answers are rate limited per user.
//
// Install the package for the user type that auth.Session logs in:
//
//	Packages: []laravel.Package{twofactor.New[models.User](models.Users{})},
package twofactor

import (
	"context"
	"fmt"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"github.com/sanlilab/laravel-go-auth/twofactor/migrations"
)

// Config is the package's settings.
type Config struct {
	// Issuer is the name authenticator apps show above the account.
	// TWO_FACTOR_ISSUER sets it, and it defaults to APP_NAME. It can't
	// contain ":".
	Issuer string
	// RecoveryCodes is how many recovery codes a user gets.
	// TWO_FACTOR_RECOVERY_CODES sets it, 8 by default.
	RecoveryCodes int
	// Window is how many 30-second steps a code may be early or late.
	// TWO_FACTOR_WINDOW sets it, 1 by default.
	Window int
	// AttemptsPerMinute is how many answers one user may submit per minute,
	// at the challenge and when confirming. A correct answer starts the count
	// over. TWO_FACTOR_ATTEMPTS_PER_MINUTE sets it, 5 by default.
	AttemptsPerMinute int
	// Redirect is where the challenge route sends a browser after the user
	// passes, unless Authenticate saved the page they asked for.
	// TWO_FACTOR_REDIRECT sets it, "/" by default.
	Redirect string
	// Routes turns the challenge route on. TWO_FACTOR_ROUTES sets it, on by
	// default.
	Routes bool
	// Path is where the challenge route listens for POST requests.
	// TWO_FACTOR_PATH sets it, "/two-factor-challenge" by default.
	Path string
}

// TwoFactor is the two-factor package for users of type U. Install it with
// laravel.Options.Packages.
type TwoFactor[U User] struct {
	users     Users[U]
	configure []func(cfg *Config)
	cfg       Config
}

// New returns the package for users of type U. users finds the user whose
// login waits for a code: pass your application's own auth.Users, or
// auth.ModelUsers[U]{}. Each configure function changes the settings that the
// package read from the environment.
func New[U User](users Users[U], configure ...func(cfg *Config)) *TwoFactor[U] {
	mustHaveUsers[U](users, "twofactor.New")

	return &TwoFactor[U]{users: users, configure: configure}
}

// Register installs the package: its settings, the two_factor_credentials
// and two_factor_recovery_codes migrations, and the challenge route named
// twofactor.login. The application refuses to start when a setting can't
// work, such as an issuer that contains ":".
func (t *TwoFactor[U]) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Issuer:            env.String("TWO_FACTOR_ISSUER", app.Config().App.Name),
		RecoveryCodes:     env.Int("TWO_FACTOR_RECOVERY_CODES", 8),
		Window:            env.Int("TWO_FACTOR_WINDOW", 1),
		AttemptsPerMinute: env.Int("TWO_FACTOR_ATTEMPTS_PER_MINUTE", 5),
		Redirect:          env.String("TWO_FACTOR_REDIRECT", "/"),
		Routes:            env.Bool("TWO_FACTOR_ROUTES", true),
		Path:              env.String("TWO_FACTOR_PATH", "/two-factor-challenge"),
	}
	for _, change := range t.configure {
		change(&cfg)
	}
	if err := cfg.check(); err != nil {
		return err
	}
	t.cfg = cfg

	app.Services(t)
	app.Migrations(migrations.All...)
	if cfg.Routes {
		app.Web(func(route *routing.Router, _ *config.Config) {
			route.Post(cfg.Path, t.Login).
				Middleware(middleware.ThrottlePerMinute(10).WithBucket("twofactor.login")).
				Name("twofactor.login")
		})
	}

	return nil
}

// maxRecoveryCodes keeps a typo in TWO_FACTOR_RECOVERY_CODES from writing a
// million rows on every setup.
const maxRecoveryCodes = 100

func (cfg Config) check() error {
	switch {
	case cfg.AttemptsPerMinute < 1:
		return fmt.Errorf("TWO_FACTOR_ATTEMPTS_PER_MINUTE is %d, so no code could ever be checked: allow at least 1", cfg.AttemptsPerMinute)
	case cfg.Issuer == "":
		return fmt.Errorf("the issuer is empty: set TWO_FACTOR_ISSUER or APP_NAME")
	case strings.Contains(cfg.Issuer, ":"):
		return fmt.Errorf("the issuer %q contains \":\", which the otpauth:// URL can't hold: set TWO_FACTOR_ISSUER to a name without it", cfg.Issuer)
	case cfg.RecoveryCodes < 0 || cfg.RecoveryCodes > maxRecoveryCodes:
		return fmt.Errorf("TWO_FACTOR_RECOVERY_CODES is %d: set it between 0 and %d", cfg.RecoveryCodes, maxRecoveryCodes)
	case cfg.Window < 0 || cfg.Window > maxWindow:
		return fmt.Errorf("TWO_FACTOR_WINDOW is %d: set it between 0 and %d", cfg.Window, maxWindow)
	case cfg.Routes && !strings.HasPrefix(cfg.Path, "/"):
		return fmt.Errorf("TWO_FACTOR_PATH is %q: start it with /", cfg.Path)
	}

	return nil
}

// Config returns the settings the package registered with.
func (t *TwoFactor[U]) Config() Config {
	return t.cfg
}

// From returns the TwoFactor that ctx's application installed for users of
// type U. It panics when the application didn't list twofactor.New[U] in
// laravel.Options.Packages.
func From[U User](ctx context.Context) *TwoFactor[U] {
	return laravel.ServicesOf[*TwoFactor[U]](ctx)
}
