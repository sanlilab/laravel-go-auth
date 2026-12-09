// Package apitokens gives a Laravel Go application hashed, scoped, expiring
// personal access tokens, like Laravel Sanctum's.
//
// Users create one token per device or integration. The plain-text token is
// shown once, and the database keeps only the SHA-256 hash of its secret,
// compared in constant time. Each token carries a list of abilities, an
// optional expiry, and the time it was last used, and can be revoked at any
// time.
//
// Install the package in bootstrap/app.go, give your user type a
// TokenableType method, and protect API routes with [Authenticate]:
//
//	Packages: []laravel.Package{apitokens.New()},
//
//	route.Middleware(apitokens.Authenticate[models.User](auth.ModelUsers[models.User]{})).
//		Get("/me", users.Me)
package apitokens

import (
	"context"
	"fmt"
	"math"
	"time"

	laravel "go.laravel.com"

	"github.com/sanlilab/laravel-go-auth/apitokens/migrations"
)

// Config is the package's settings.
type Config struct {
	// Expiration is how long a new token lasts unless it sets its own
	// expiry. API_TOKENS_EXPIRATION sets it in minutes. Zero, the default,
	// means new tokens never expire.
	Expiration time.Duration
	// Prefix is put before every new token, such as "acme_", so secret
	// scanners can recognize a leaked token. API_TOKENS_PREFIX sets it.
	Prefix string
}

// Tokens is the API tokens package. Install it with laravel.Options.Packages.
type Tokens struct {
	configure []func(cfg *Config)
	cfg       Config
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment.
func New(configure ...func(cfg *Config)) *Tokens {
	return &Tokens{configure: configure}
}

// maxExpirationMinutes is the largest number of minutes a time.Duration holds.
const maxExpirationMinutes = math.MaxInt64 / int64(time.Minute)

// Register installs the package: its settings, the personal_access_tokens
// migration, and the apitokens:prune-expired command. The application
// refuses to start when API_TOKENS_EXPIRATION can't give a token an expiry.
func (t *Tokens) Register(app *laravel.Registrar) error {
	env := app.Env()
	minutes := int64(env.Int("API_TOKENS_EXPIRATION", 0))
	if minutes < 0 || minutes > maxExpirationMinutes {
		return fmt.Errorf("API_TOKENS_EXPIRATION is %d minutes, which no expiry can be: set it between 0 and %d", minutes, maxExpirationMinutes)
	}

	cfg := Config{
		Expiration: time.Duration(minutes) * time.Minute,
		Prefix:     env.String("API_TOKENS_PREFIX", ""),
	}
	for _, change := range t.configure {
		change(&cfg)
	}
	if cfg.Expiration < 0 {
		return fmt.Errorf("apitokens: Config.Expiration is %s, which no expiry can be: use 0 for tokens that never expire", cfg.Expiration)
	}
	t.cfg = cfg

	app.Services(t)
	app.Migrations(migrations.All...)
	app.Commands(&PruneExpired{})

	return nil
}

// Config returns the settings the package registered with.
func (t *Tokens) Config() Config {
	return t.cfg
}

// From returns the Tokens that ctx's application installed. It panics when the
// application didn't list the package in laravel.Options.Packages.
func From(ctx context.Context) *Tokens {
	return laravel.ServicesOf[*Tokens](ctx)
}
