# Enabling and Confirming

- [Introduction](#introduction)
- [Starting the setup](#starting-the-setup)
    - [What the setup holds](#what-the-setup-holds)
    - [What is stored](#what-is-stored)
- [Confirming the app](#confirming-the-app)
- [Turning it off](#turning-it-off)
- [Requiring two-factor authentication](#requiring-two-factor-authentication)
- [Errors](#errors)

<a name="introduction"></a>
## Introduction

A user turns on two-factor authentication in two steps, from a settings page where they're logged in:

1. `twofactor.Enable(ctx, user)` creates a secret and recovery codes, and returns the QR code for the user to scan.
2. `twofactor.Confirm(ctx, user, code)` checks the first code from the app. Only then is two-factor authentication on, so a user who scanned nothing, or scanned it wrong, isn't locked out.

`twofactor.IsEnabled(ctx, user)` tells you whether the user has confirmed, and `twofactor.Disable(ctx, user)` turns it off again.

The examples on this page are handlers for that settings page, under `/user/two-factor`. They use a `models.User` that implements `twofactor.User`, as [Installation](installation.md#your-user-type) shows.

<a name="starting-the-setup"></a>
## Starting the setup

Ask for the user's password, then call `Enable` and show what it returns:

```go
package security

import (
	"github.com/sanlilab/laravel-go-auth/twofactor"
	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type PasswordCheck struct {
	Password string `json:"password"`
}

func (PasswordCheck) Authorize(r *web.Request) error {
	return auth.Authenticated(r)
}

func (f *PasswordCheck) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Password, rule.Required, auth.CurrentPassword))
}

func Enable(r *web.Request) *web.Response {
	if _, err := r.Validate[PasswordCheck](); err != nil {
		return web.Fail(err)
	}

	setup, err := twofactor.Enable(r, models.CurrentUser(r))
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
```

Render `qr_code_svg` as markup (in a view, pass it through `template.HTML`), show `setup_key` for users who type the secret into their app instead of scanning, and ask the user to save the recovery codes. The next request can't read any of them again.

Calling `Enable` again before the user confirms starts over: it replaces the unconfirmed secret and its recovery codes with new ones, and the old QR code stops working. Once the user has confirmed, `Enable` returns `twofactor.ErrAlreadyEnabled` (`409`) and changes nothing, even when a confirmation lands at the same moment. To start over with a new app, [turn it off](#turning-it-off) first.

`Enable` returns `twofactor.ErrInvalidAccountName` (`422`) when the user's `TwoFactorAccount` contains `:`, and stores nothing.

<a name="what-the-setup-holds"></a>
### What the setup holds

`Enable` returns a `*twofactor.Setup`:

| Method | Returns |
| --- | --- |
| `QRCodeSVG()` | An SVG QR code, 192 by 192 pixels, black on white, with a quiet zone. It encodes the `otpauth://totp/...` URL with the secret, the issuer, and the user's account name |
| `SetupKey()` | The secret in base32, 32 characters, as a `twofactor.SetupKey`. `Reveal()` reads it |
| `RecoveryCodes()` | The new [recovery codes](recovery-codes.md), as `twofactor.RecoveryCode` values. `Reveal()` reads each one |

Both the QR code and the setup key hold the secret, so anyone who sees them can generate the user's codes. Show them only to the user, in the response to the request that called `Enable`. Never log them, put them in the session, or send them by email.

The package keeps them from leaking where it can. Formatting a `SetupKey` or a `RecoveryCode` with any `fmt` verb, or logging it with `slog`, prints `SetupKey([redacted])` or `RecoveryCode([redacted])`, and neither marshals to JSON: put `Reveal()` in the response, as above. Formatting a `Setup` prints how many recovery codes it holds and nothing secret.

<a name="what-is-stored"></a>
### What is stored

`Enable` writes one row to `two_factor_credentials` and the recovery codes to `two_factor_recovery_codes`, in one transaction:

- The secret is 160 random bits from `crypto/rand`, encrypted with your `APP_KEY` by the framework's `crypt.Encrypted`. A copy of the database alone doesn't reveal it.
- Each recovery code is stored as its SHA-256 hash, never as text.
- `confirmed_at` stays empty until the user confirms.

<a name="confirming-the-app"></a>
## Confirming the app

Once the user has scanned the QR code, they type the code their app shows, and you pass it to `Confirm`:

```go
type ConfirmApp struct {
	Code string `json:"code"`
}

func (ConfirmApp) Authorize(r *web.Request) error {
	return auth.Authenticated(r)
}

func (f *ConfirmApp) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Code, rule.Required))
}

func Confirm(r *web.Request) *web.Response {
	form, err := r.Validate[ConfirmApp]()
	if err != nil {
		return web.Fail(err)
	}

	if err := twofactor.Confirm(r, models.CurrentUser(r), form.Code); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
```

`Confirm` checks the code as the [login challenge](challenge.md) does, with the same [time window](configuration.md#codes-and-time), and records its time step as used. It fails:

- With a `*web.InputError` on the `code` field, "The provided two-factor authentication code was invalid.", for a wrong, expired, or already used code. A browser goes back to the form with the message next to the field, and a JSON client gets a `422`.
- With a `*rate.TooManyAttemptsError`, a `429`, when the user has used up their [attempts](configuration.md#rate-limits).
- With `twofactor.ErrNotEnabled` (`409`) when the user never called `Enable`, or when a newer `Enable` replaced the secret meanwhile. Show the setup again.
- With `twofactor.ErrAlreadyEnabled` (`409`) when the user has already confirmed.

<a name="turning-it-off"></a>
## Turning it off

`Disable` deletes the user's secret and recovery codes, so their next login asks only for the password. Ask for the password first, so someone at an unlocked computer can't turn it off:

```go
func Disable(r *web.Request) *web.Response {
	if _, err := r.Validate[PasswordCheck](); err != nil {
		return web.Fail(err)
	}

	if err := twofactor.Disable(r, models.CurrentUser(r)); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
```

```go
route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
	route.Post("/user/two-factor", security.Enable)
	route.Post("/user/two-factor/confirm", security.Confirm)
	route.Delete("/user/two-factor", security.Disable)
})
```

`Disable` succeeds when there's nothing to turn off, so a repeated request is harmless. It doesn't touch the user's sessions: devices that are logged in stay logged in.

To show the right buttons on the settings page, call `twofactor.IsEnabled(r, user)`. It's true only once the user has confirmed.

<a name="requiring-two-factor-authentication"></a>
## Requiring two-factor authentication

The `twofactor.Required` middleware lets only users who have confirmed two-factor authentication through, such as on an admin area. Put it after `auth.Authenticate`:

```go
route.Middleware(auth.Authenticate{}, twofactor.Required[models.User]{}).Group(func(route *routing.Router) {
	route.Get("/admin", admin.Show)
})
```

Other users get a `403` with `twofactor.ErrRequired`. With `RedirectTo`, a browser goes to your setup page instead, and a request that expects JSON still gets the `403`:

```go
twofactor.Required[models.User]{RedirectTo: "/settings/security"}
```

`Required` checks that the user has two-factor authentication turned on. It doesn't check how the current session logged in: a session that a passkey started, through a login that skips the challenge, passes too.

<a name="errors"></a>
## Errors

Wrong codes aren't errors of this package: they fail validation on the `code` or `recovery_code` field. Everything else is one of these:

| Error | Status | When |
| --- | --- | --- |
| `ErrAlreadyEnabled` | `409` | `Enable` or `Confirm` for a user who has already confirmed |
| `ErrNotEnabled` | `409` | `Confirm` without an unconfirmed secret, `RegenerateRecoveryCodes` without any secret, or a challenge for a user whose two-factor authentication was turned off after the challenge started |
| `ErrRequired` | `403` | `Required` refused a user without two-factor authentication |
| `ErrNoPendingLogin` | `401` | An answer to the challenge without a [pending login](challenge.md#starting-a-challenge) in the session, or for a user that `twofactor.New`'s users no longer find |
| `ErrInvalidAccountName` | `422` | `Enable` for a user whose account name contains `:` |

Each is a `*web.Error`, so the framework renders it as JSON for a request that expects JSON, and as an error page for a browser. Match one with `errors.Is(err, twofactor.ErrNotEnabled)`. A setting that can't work isn't an error at runtime: the application [refuses to start](configuration.md#checks-at-startup).
