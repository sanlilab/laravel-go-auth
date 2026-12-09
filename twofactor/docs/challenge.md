# The Login Challenge

- [Introduction](#introduction)
- [Starting a challenge](#starting-a-challenge)
- [The challenge page](#the-challenge-page)
- [The challenge route](#the-challenge-route)
    - [Reading the answer](#reading-the-answer)
    - [Passing the challenge](#passing-the-challenge)
    - [When an answer fails](#when-an-answer-fails)
- [A challenge handler of your own](#a-challenge-handler-of-your-own)
- [Throttling the login and the challenge](#throttling-the-login-and-the-challenge)
- [How long a pending login lasts](#how-long-a-pending-login-lasts)

<a name="introduction"></a>
## Introduction

A login with two-factor authentication takes two requests:

1. Your login form posts the email and password to your login handler. When they're right and the user has two-factor authentication on, the handler starts a challenge instead of logging the user in, and sends the browser to your challenge page.
2. The challenge page posts a code from the authenticator app, or a recovery code, to the package's challenge route. When it's right, the route logs the user in.

The login handler and the challenge page are yours. The challenge route is the package's, at `POST /two-factor-challenge`, the path Fortify uses.

Between the two requests, the user is a guest. The session holds only a pending login: who passed the password check, and whether to remember them.

<a name="starting-a-challenge"></a>
## Starting a challenge

In your login handler, check the password with `auth.Validate`, which doesn't log anyone in. Then start a challenge for a user with two-factor authentication, and log the others in as usual:

```go
package sessions

import (
	"github.com/sanlilab/laravel-go-auth/twofactor"
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/models"
)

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

	enabled, err := twofactor.IsEnabled(r, user)
	if err != nil {
		return web.Fail(err)
	}
	if enabled {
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

Here `Login` is the form from the framework's `authentication.md` guide. Never call `auth.Attempt` or `auth.Login` for a user with two-factor authentication on: either logs them in with the password alone.

`Challenge` gives the session a new ID before it stores the pending login, so a session ID that an attacker planted in the browser before the password was checked can't answer the challenge. Its last argument gives the user a "remember me" cookie once they pass the challenge. It returns an error on a route without a session, so serve your login route in the `web` group.

<a name="the-challenge-page"></a>
## The challenge page

The page with the challenge form is yours. It has a field for the six-digit `code`, and a way to switch to a `recovery_code` field for a user who has lost their app. These are the field names Laravel Fortify's form uses. The form posts one of them to the challenge route, `{{route "twofactor.login"}}` in a view.

`twofactor.HasPendingChallenge(r)` tells the page whether a login is waiting, so it can send everyone else back to the login page:

```go
func Show(r *web.Request) *web.Response {
	if !twofactor.HasPendingChallenge(r) {
		return web.RedirectRoute("login")
	}

	return web.View("auth/two-factor-challenge", nil)
}
```

```go
route.Get("/two-factor-challenge", sessions.Show)
```

The page's `GET` route doesn't collide with the package's `POST` route at the same path.

<a name="the-challenge-route"></a>
## The challenge route

The package registers `POST /two-factor-challenge` in the `web` group, named `twofactor.login`, with a throttle of 10 requests per minute for each client, in its own `twofactor.login` bucket. Its handler reads the answer and passes the challenge, then redirects a browser to the page `auth.Authenticate` saved before it sent the user to log in, or else to `TWO_FACTOR_REDIRECT`, `/` by default. A request that expects JSON gets `204 No Content`.

`TWO_FACTOR_PATH` moves the route, and `TWO_FACTOR_ROUTES=false` leaves it out, as [Configuration](configuration.md#configuration) shows.

<a name="reading-the-answer"></a>
### Reading the answer

The route reads exactly one of these fields from the body, as a form or as JSON:

| Field | Holds |
| --- | --- |
| `code` | The code from the authenticator app. Spaces are ignored |
| `recovery_code` | One of the user's [recovery codes](recovery-codes.md). Surrounding spaces are ignored |

A body with both fields, or with neither, fails validation before any code is checked, so it takes none of the user's [attempts](configuration.md#rate-limits). A field with only spaces counts as missing.

<a name="passing-the-challenge"></a>
### Passing the challenge

When the answer is right, the route:

1. Records the code's time step as used, or marks the recovery code used, so the same code can't log in again.
2. Clears the user's failed attempts.
3. Removes the pending login from the session, and logs the user in with `auth.Login`, with a "remember me" cookie when the challenge asked for one. Logging in gives the session a new ID again.

<a name="when-an-answer-fails"></a>
### When an answer fails

| Answer | Response |
| --- | --- |
| A wrong, expired, or used code | A validation error on `code`: "The provided two-factor authentication code was invalid." The browser goes back with the message, and a JSON client gets a `422` |
| A wrong or used recovery code | A validation error on `recovery_code`: "The provided two-factor recovery code was invalid." |
| Both fields | A validation error on `code`: "The code field is prohibited when recovery code is present." |
| Neither field | Validation errors on `code` and `recovery_code` |
| Any answer once the user's attempts are used up | `429 Too Many Requests` with `Retry-After`, and a `*rate.TooManyAttemptsError`. The code isn't checked |
| Any answer without a pending login | `401` with `twofactor.ErrNoPendingLogin` |
| Any answer after the user's two-factor authentication was turned off | `409` with `twofactor.ErrNotEnabled` |

A failed answer leaves the pending login in place, so the user can try again on the same page. A `401` also answers a pending login whose user `twofactor.New`'s users no longer find, such as an account suspended meanwhile.

<a name="a-challenge-handler-of-your-own"></a>
## A challenge handler of your own

When the route should do something of its own, such as redirecting by role, set `TWO_FACTOR_ROUTES=false` and serve your own handler at the path. `twofactor.ReadAnswer` reads the answer as above, and `twofactor.PassChallenge` checks it against the session's pending login, logs the user in, and returns them. Both fail the same ways as the package's route:

```go
func Answer(r *web.Request) *web.Response {
	answer, err := twofactor.ReadAnswer(r)
	if err != nil {
		return web.Fail(err)
	}

	user, err := twofactor.PassChallenge[models.User](r, answer)
	if err != nil {
		return web.Fail(err)
	}

	if user.Admin {
		return web.Redirect("/admin")
	}

	return auth.RedirectIntendedRoute("dashboard")
}
```

```go
route.Post("/two-factor-challenge", sessions.Answer).
	Middleware(middleware.ThrottlePerMinute(10).WithBucket("two-factor-challenge"))
```

To build an answer from input of your own shape, use `twofactor.CodeAnswer(code)` or `twofactor.RecoveryCodeAnswer(code)`. Formatting an `Answer` hides its code.

<a name="throttling-the-login-and-the-challenge"></a>
## Throttling the login and the challenge

The package limits wrong answers per user, as [Rate limits](configuration.md#rate-limits) describes, and its route limits each client. One more limit is yours: throttle failed passwords in your login handler, as the framework's `authentication.md` guide shows in Throttling login attempts. A second factor doesn't make a weak password check safe: an attacker who gets past it can spend the user's challenge attempts, and the user's own answers stay throttled for as long as the attacker keeps sending wrong ones.

<a name="how-long-a-pending-login-lasts"></a>
## How long a pending login lasts

A pending login lasts until the user passes the challenge or the session ends, after `SESSION_LIFETIME` minutes of inactivity. A new challenge in the same session replaces it. It never logs anyone in by itself: every way out of it needs a correct code or recovery code.
