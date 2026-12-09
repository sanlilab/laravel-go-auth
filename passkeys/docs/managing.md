# Managing Passkeys

- [Introduction](#introduction)
- [Listing passkeys](#listing-passkeys)
- [Deleting a passkey](#deleting-a-passkey)
- [A settings page of your own](#a-settings-page-of-your-own)
- [Middleware for the routes](#middleware-for-the-routes)

<a name="introduction"></a>
## Introduction

A settings page lists the user's passkeys, with when each was registered and last used, and lets the user delete the ones they no longer have. The package's routes `GET /user/passkeys` and `DELETE /user/passkeys/{passkey}` answer in JSON, and two functions do the work for pages of your own: `passkeys.List(ctx, user)` and `passkeys.Delete(ctx, user, id)`.

<a name="listing-passkeys"></a>
## Listing passkeys

`GET /user/passkeys` answers `200` with the logged-in user's passkeys, oldest first:

```json
[
  { "id": 7, "name": "MacBook", "created_at": "2026-11-02T10:15:00Z", "last_used_at": "2026-12-01T08:30:00Z" },
  { "id": 9, "name": "iPhone", "created_at": "2026-11-20T18:02:00Z", "last_used_at": null }
]
```

`passkeys.List(ctx, user)` returns the same list as `[]passkeys.RegisteredPasskey`, with the fields `ID`, `Name`, `CreatedAt`, and `LastUsedAt`. Nothing in it is secret, and nothing in it identifies the passkey to an authenticator.

<a name="deleting-a-passkey"></a>
## Deleting a passkey

`DELETE /user/passkeys/{passkey}` deletes the logged-in user's passkey with that ID, and answers `204 No Content`. `passkeys.Delete(ctx, user, id)` does the same. An ID that isn't one of the user's passkeys gets `passkeys.ErrPasskeyNotFound`, a `404`, so one user can't delete another's.

Deleting the row stops the passkey from logging in, at once. It doesn't remove the passkey from the user's device or password manager, which keeps offering it, and a login with it then fails with a `*passkeys.RejectedError`. Tell the user to remove it there too.

The package has no function to rename a passkey.

<a name="a-settings-page-of-your-own"></a>
## A settings page of your own

A page that renders on the server, or an Inertia page, calls the functions from its own handlers:

```go
func Security(r *web.Request) *web.Response {
	list, err := passkeys.List(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Settings/Security", inertia.Props{"passkeys": list})
}

func ForgetPasskey(r *web.Request) *web.Response {
	id, err := r.PathInt("passkey")
	if err != nil {
		return web.Fail(err)
	}
	if err := passkeys.Delete(r, models.CurrentUser(r), id); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
```

The package's routes stay where they are, so the page's browser code can still register passkeys through them.

<a name="middleware-for-the-routes"></a>
## Middleware for the routes

The four routes that manage passkeys run `auth.Authenticate`, then the middleware in `Config.ManageMiddleware`, such as a [password confirmation](registering.md#asking-for-the-password-first) or a limit per user:

```go
passkeys.New[models.User](models.Users{}, func(cfg *passkeys.Config) {
	cfg.ManageMiddleware = []web.Middleware{
		web.MiddlewareFunc(PasswordConfirmed),
		middleware.ThrottlePerMinute(30).WithBucket("passkeys"),
	}
})
```

The two login routes already count each client's requests, as [Security Notes](security.md#rate-limits) describes. To cap passkey logins across all clients too, turn the routes off and register them yourself with a global throttle, as [Logging In](login.md#verifying-a-login-in-your-own-handler) shows:

```go
route.Middleware(middleware.ThrottlePerMinute(600).WithBucket("passkey-login").Globally()).Group(func(route *routing.Router) {
	route.Post("/login/passkey/options", pk.LoginOptions)
	route.Post("/login/passkey", pk.Login)
})
```
