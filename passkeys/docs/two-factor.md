# Passkeys and Two-Factor Authentication

- [Introduction](#introduction)
- [Asking for the code after a passkey](#asking-for-the-code-after-a-passkey)
- [What the user sees](#what-the-user-sees)

<a name="introduction"></a>
## Introduction

A passkey is already two factors: something the user has, the device that holds the private key, and something they are or know, the biometric or PIN that the authenticator checks. The server requires that check through WebAuthn's user verification. So the package's login route skips the [`twofactor`](https://github.com/sanlilab/laravel-go-auth/tree/main/twofactor) challenge, even for users who turned on an authenticator app for their password logins.

An application that wants the code after every login asks for it after a passkey too, in its own login handler. `passkeys.VerifyLogin` returns the passkey's owner without logging them in, so the handler composes the two packages: verify the passkey, then start a challenge or log the user in. Neither package depends on the other.

<a name="asking-for-the-code-after-a-passkey"></a>
## Asking for the code after a passkey

Your user type implements `twofactor.User` as well as `passkeys.User`, and you install both packages as their guides describe. Then turn the passkey routes off, and serve the passkey login with a handler of your own:

```go
type PasskeyLogin struct {
	Credential passkeys.LoginCredential `json:"credential"`
	Remember   bool                     `json:"remember"`
}

func PasskeyLoginHandler(r *web.Request) *web.Response {
	form, err := r.Bind[PasskeyLogin]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := passkeys.VerifyLogin[models.User](r, form.Credential)
	if err != nil {
		return web.Fail(err)
	}

	enabled, err := twofactor.IsEnabled(r, user)
	if err != nil {
		return web.Fail(err)
	}
	if enabled {
		if err := twofactor.Challenge(r, user, form.Remember); err != nil {
			return web.Fail(err)
		}

		return web.JSON(passkeys.LoginResponse{TwoFactor: true})
	}
	if err := auth.Login(r, user, form.Remember); err != nil {
		return web.Fail(err)
	}

	return web.JSON(passkeys.LoginResponse{})
}
```

```go
pk := passkeys.New[models.User](models.Users{}, func(cfg *passkeys.Config) {
	cfg.Routes = false
})

// bootstrap/app.go
Packages: []laravel.Package{pk, twofactor.New[models.User](models.Users{})},

// routes/web.go
route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
	route.Post("/user/passkeys/options", pk.Options)
	route.Post("/user/passkeys", pk.Store)
	route.Get("/user/passkeys", pk.Index)
	route.Delete("/user/passkeys/{passkey}", pk.Destroy)
})
route.Post("/login/passkey/options", pk.LoginOptions)
route.Post("/login/passkey", sessions.PasskeyLoginHandler)
```

Turn the package's routes off, rather than adding a route of your own next to them: while `POST /login/passkey` from the package exists, a client can log in through it without the code. The handler takes the body the package's own login route takes, and answers the same `LoginResponse`, so the browser side doesn't change.

<a name="what-the-user-sees"></a>
## What the user sees

The passkey is verified exactly as for any login. Then, for a user who has confirmed two-factor authentication, the handler starts the challenge instead of logging them in, and answers:

```json
{ "two_factor": true }
```

The user is still a guest. The session holds the pending login, with the passkey login's `remember` choice, and `twofactor`'s challenge route logs the user in once they enter a code or a recovery code, under that package's limits. Starting the challenge gives the session a new ID. The browser code sends the user to your challenge page when `two_factor` is `true`, and on to your application otherwise:

```ts
window.location.assign(two_factor ? "/two-factor-challenge" : "/dashboard");
```

A user without two-factor authentication logs straight in, and the answer is `{ "two_factor": false }`.
