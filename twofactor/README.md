# twofactor

<a href="https://sanlilab.dev">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/sanlilab/assets/main/logo/made-by-sanlilab-dark.svg">
    <img alt="Made by SanliLab" src="https://raw.githubusercontent.com/sanlilab/assets/main/logo/made-by-sanlilab-light.svg" height="32">
  </picture>
</a>

TOTP two-factor authentication with recovery codes for [Laravel Go](https://laravel.com/go), built on [`pquerna/otp`](https://github.com/pquerna/otp), like Laravel Fortify's two-factor authentication.

Users scan a QR code with an authenticator app and confirm it with their first code. From then on, logging in takes their password and a six-digit code, or one of their single-use recovery codes. Secrets are encrypted with the application's `APP_KEY`, recovery codes are stored only as SHA-256 hashes, each code works once, and wrong answers are rate limited per user.

## Installation

```shell
go get github.com/sanlilab/laravel-go-auth/twofactor
```

Give your user model two methods, and list the package in `bootstrap/app.go` for that user type:

```go
// models/user.go
func (User) TwoFactorType() string      { return "user" }
func (u User) TwoFactorAccount() string { return u.Email }
```

```go
// bootstrap/app.go
Packages: []laravel.Package{twofactor.New[models.User](models.Users{})},
```

`twofactor.New` takes the `auth.Users` that finds the user whose login waits for a code: the same value you give `laravel.Options.Users`, or `auth.ModelUsers[models.User]{}`. Then run `laravel migrate` to create the `two_factor_credentials` and `two_factor_recovery_codes` tables.

## Example

A settings page turns it on with `Enable` and `Confirm`. Your login handler checks the password and, for a user with two-factor authentication, starts a challenge instead of logging them in. The package's challenge route, `POST /two-factor-challenge`, takes the code and logs the user in:

```go
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Login]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := auth.Validate[models.User](r, form.Email, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.Invalid("email", "These credentials do not match our records.")
	}

	if enabled, err := twofactor.IsEnabled(r, user); err != nil {
		return web.Fail(err)
	} else if enabled {
		if err := twofactor.Challenge(r, user, form.Remember); err != nil {
			return web.Fail(err)
		}

		return web.Redirect("/two-factor-challenge")
	}

	if err := auth.Login(r, user, form.Remember); err != nil {
		return web.Fail(err)
	}

	return auth.RedirectIntendedRoute("dashboard")
}
```

Your challenge page posts `code` or `recovery_code` to `{{route "twofactor.login"}}`.

## Library choice

The package builds on [`github.com/pquerna/otp`](https://github.com/pquerna/otp) v1.5.0, the most used TOTP library for Go, maintained since 2014 and pinned at a release from December 2024. It generates the secret from `crypto/rand`, builds the `otpauth://` URL, and computes the RFC 6238 codes. The package adds what the library leaves to its callers: the time step a code matched, so no code works twice, constant-time comparison across the whole window, and rate limiting.

The QR code is drawn as SVG from [`github.com/boombuler/barcode`](https://github.com/boombuler/barcode), the QR encoder that `pquerna/otp` itself depends on, so it adds no module the library didn't already bring. It's pinned at v1.1.1 because `pquerna/otp` asks for a 2019 commit.

## Documentation

The guides cover every option, error, and limit. They ship inside the module, in its `docs/` directory, so the copy in your module cache matches the version in your `go.mod`.

- [Installation](docs/installation.md): your user type, the package, the tables, the encryption key, and the cache store.
- [Configuration and Limits](docs/configuration.md): the `TWO_FACTOR_*` variables, startup checks, the time window, and the rate limits.
- [Enabling and Confirming](docs/enabling.md): the settings page, what is stored, turning it off, the `Required` middleware, and errors.
- [The Login Challenge](docs/challenge.md): starting a challenge, the challenge page and route, failed answers, and a handler of your own.
- [Recovery Codes](docs/recovery-codes.md): what they are, how they're stored, using, counting, and regenerating them.
- [Testing](docs/testing.md): generating codes in tests, the challenge, recovery codes, and throttling.

## Agent skill

The module also ships an [Agent Skill](https://agentskills.io) that points coding agents at the guides for your installed version and lists the rules they most often get wrong. Install it into your application with:

```shell
npx skills add sanlilab/laravel-go-auth --skill twofactor
```

## License

MIT
