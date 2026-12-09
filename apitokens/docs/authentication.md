# Authenticating Requests

- [Introduction](#introduction)
- [Protecting routes](#protecting-routes)
- [When a token authenticates](#when-a-token-authenticates)
- [Several user types](#several-user-types)
- [Keeping users out](#keeping-users-out)
- [Throttling](#throttling)
- [Why not auth.Via directly](#why-not-auth-via-directly)

<a name="introduction"></a>
## Introduction

`apitokens.Authenticate[U](users)` is a middleware that authenticates a request by the token in its `Authorization: Bearer` header, and finds the user of type `U` the token belongs to. It runs the framework's `auth.Via` with a request guard of its own, so your handlers get the user from `r.User[models.User]()`, `auth.User`, and `auth.Can`, as they would with the session.

`users` finds a token's owner by the owner's `AuthIdentifier`. It's any value with the `Find` method of `auth.Users`:

- `auth.ModelUsers[models.User]{}` finds every user in the model's table.
- Your own `auth.Users`, such as the `models.Users` that you pass to `laravel.Options.Users`, applies the same rules as your logins, such as keeping suspended accounts out.

The package can't read `laravel.Options.Users` itself, because Laravel doesn't expose it to packages, so you pass the value here. There's no default, so you can't forget your own rules by accident.

<a name="protecting-routes"></a>
## Protecting routes

Put the routes that clients call with a token in `routes/api.go`, behind `Authenticate`:

```go
package routes

import (
	"github.com/sanlilab/laravel-go-auth/apitokens"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/models"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Middleware(apitokens.Authenticate[models.User](models.Users{})).Group(func(route *routing.Router) {
		route.Get("/me", me)
	})
}

func me(r *web.Request) *web.Response {
	return web.JSON(r.User[models.User]())
}
```

Laravel adds `/api` to every route in that group, so a client calls `GET /api/me` with `Authorization: Bearer <token>`. A request without a token, or with one `Authenticate` doesn't accept, gets what `auth.Authenticate` gives a guest: a `401` for a request that expects JSON, which every API route does.

The `api` group fits token routes because it has no session and no CSRF protection. A client such as a CLI or a server sends no session cookie and no CSRF token, so the `web` group would refuse its `POST` requests before the guard ran. The guard itself reads only the header, so it works in any group.

<a name="when-a-token-authenticates"></a>
## When a token authenticates

`Authenticate` accepts a token when all of these hold:

1. The header holds a token in the `{prefix}{id}|{secret}` form. The prefix is optional.
2. A row with that `id` exists, so the token hasn't been revoked.
3. The SHA-256 hash of the secret matches the stored hash, compared in constant time.
4. The token's `tokenable_type` is `U`'s `TokenableType()`.
5. Its `expires_at` is empty or still in the future.
6. `users.Find` returns a user for its `tokenable_id`.

When any of them fails, the request gets the unauthenticated response, which doesn't say which check failed. A database error while checking fails the request with a server error instead.

When the token passes, `Authenticate`:

- Writes the current time to the token's `last_used_at`, leaving `updated_at` alone. That's one database write on every authenticated request.
- Remembers the token for the rest of the request, so [`apitokens.Current`](abilities.md#checking-abilities-in-a-handler) returns it and [`All` and `Any`](abilities.md#checking-abilities-with-middleware) can check it.

<a name="several-user-types"></a>
## Several user types

Each user type that owns tokens has its own `TokenableType` and its own `Authenticate`. Every type shares the `personal_access_tokens` table, and the `tokenable_type` column tells the owners apart. An `Admin` type next to `User` looks like this:

```go
func (Admin) TokenableType() string {
	return "admin"
}
```

```go
func API(route *routing.Router, cfg *config.Config) {
	route.Middleware(apitokens.Authenticate[models.Admin](auth.ModelUsers[models.Admin]{})).Group(func(route *routing.Router) {
		route.Get("/admin/me", admins.Me)
	})

	route.Middleware(apitokens.Authenticate[models.User](models.Users{})).Group(func(route *routing.Router) {
		route.Get("/me", users.Me)
	})
}
```

A user's token gets a `401` from `/api/admin/me`, and an admin's token gets a `401` from the routes behind `Authenticate[models.User]`, even when a user and an admin have the same key. That holds only while the two names differ. Never reuse one `TokenableType` for two types, and never change one after tokens exist: the stored tokens keep the old name, and `Authenticate` stops accepting them.

<a name="keeping-users-out"></a>
## Keeping users out

`Authenticate` asks `users.Find` for the owner on every request, so it's where you decide who may use tokens. Return `nil, nil` for a suspended or deleted account, and every token of that user gets a `401` from the next request on. The `models.Users` type from the framework's authentication guide does this already:

```go
type Users struct {
	auth.ModelUsers[User]
}

func (Users) Find(ctx context.Context, id string) (*User, error) {
	user, err := model.Query[User]().WhereNull("suspended_at").Find(ctx, id)

	return auth.Found(&user, err)
}
```

The tokens stay in the table, so they work again when `Find` returns the user again. To end them for good, [revoke them](tokens.md#revoking-tokens) with `apitokens.RevokeTokens`.

<a name="throttling"></a>
## Throttling

The package doesn't rate limit requests that present a token. A wrong token costs an attacker one request each, and the 40-character random secret leaves nothing to guess. Your API still needs a limit to protect itself from a client that sends too many requests. Add the framework's throttle after `Authenticate`, so it counts each user's requests rather than their IP address's:

```go
route.Middleware(
	apitokens.Authenticate[models.User](models.Users{}),
	middleware.ThrottlePerMinute(60),
).Group(func(route *routing.Router) {
	route.Get("/servers", servers.Index)
})
```

The framework's `rate-limiting.md` guide covers buckets, several limits, and the cache store the counters need.

<a name="why-not-auth-via-directly"></a>
## Why not auth.Via directly

`auth.Via` hands its guard the request, but the handler receives a context that the guard can't add to. The token has to reach the handler for `Current` and the ability middleware, so `Authenticate` puts a holder for the token on the context, runs `auth.Via` with a guard that fills the holder, and leaves the rest to `auth.Via`. Everything `auth.Via` does still happens: `r.User`, `auth.Check`, `auth.Authorize`, and a test's `ActingAs` all work as they do with it.
