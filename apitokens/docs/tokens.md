# Issuing and Revoking Tokens

- [Introduction](#introduction)
- [Creating tokens](#creating-tokens)
    - [The plain-text token](#the-plain-text-token)
    - [What the database stores](#what-the-database-stores)
    - [Expiry](#expiry)
- [Listing a user's tokens](#listing-a-users-tokens)
- [Revoking tokens](#revoking-tokens)
- [Finding a token by its plain text](#finding-a-token-by-its-plain-text)

<a name="introduction"></a>
## Introduction

A user creates tokens from a page in your application, usually a settings page where they're logged in with the session. Each token gets a name, such as the device or integration it's for, and the [abilities](abilities.md) it may perform. The user copies the plain-text token into the client once, and from then on the client sends it with every request.

The examples on this page are handlers for a settings page. They use a `models.User` that implements `apitokens.Tokenable`, as [Installation](installation.md#your-user-type) shows.

<a name="creating-tokens"></a>
## Creating tokens

`apitokens.Create` takes the user, a name, and the abilities, and stores the token. It returns an `*apitokens.NewToken`, which holds the stored `PersonalAccessToken` in `Token` and the plain text in `PlainText`:

```go
package tokens

import (
	"time"

	"github.com/sanlilab/laravel-go-auth/apitokens"
	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type NewToken struct {
	Name      string   `json:"name"`
	Abilities []string `json:"abilities"`
}

func (NewToken) Authorize(r *web.Request) error {
	return auth.Authenticated(r)
}

func (f *NewToken) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewToken]()
	if err != nil {
		return web.Fail(err)
	}

	token, err := apitokens.Create(r, models.CurrentUser(r), form.Name, form.Abilities,
		apitokens.ExpiresIn(90*24*time.Hour))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"id":    token.Token.ID,
		"token": token.PlainText.Reveal(),
	})
}
```

The abilities are any strings your application chooses, such as `servers:read`. `[]string{"*"}` allows every ability, and an empty or nil list allows none: the token still authenticates its owner, but every route that [checks an ability](abilities.md) refuses it.

<a name="the-plain-text-token"></a>
### The plain-text token

A plain-text token reads `{prefix}{id}|{secret}`, such as `acme_42|Xq9...`:

- `prefix` is `API_TOKENS_PREFIX`, empty by default.
- `id` is the token's key in the `personal_access_tokens` table.
- `secret` is 40 random letters and digits from `crypto/rand`, through `str.Random`.

The plain text exists only in the `NewToken` that `Create` returns. Hand it to the user in the response that created it, and tell them to copy it now: no later request can read it again. If the user loses it, they create a new token and revoke the old one.

The package keeps the plain text from leaking where it can:

- `PlainText` is an `apitokens.PlainTextToken`. Formatting it with any `fmt` verb, or logging it with `slog`, prints `PlainTextToken([redacted])`. So does formatting a whole `NewToken`.
- `PlainTextToken` refuses to marshal to JSON, so `web.JSON(token)` fails instead of sending the secret somewhere you didn't mean it to go. Put `token.PlainText.Reveal()` in the response, as above.
- `Reveal` returns a plain `string`. Keeping that copy out of logs, error messages, and the session is up to you.

Never log a plain-text token, store it, or put it in a URL. Anyone who holds it can act as the user, with the token's abilities, until it expires or is revoked.

<a name="what-the-database-stores"></a>
### What the database stores

The `token` column holds the SHA-256 hash of the secret, as 64 hex characters, never the secret itself. When a request presents a token, the package loads the row by the `id` in the token, hashes the presented secret, and compares the two hashes in constant time with `crypto/subtle`, so the comparison doesn't leak how much of a guess was right. A copy of the database lets nobody authenticate, because the secret can't be recovered from its hash.

The hash has no salt and no work factor, unlike a password hash. It doesn't need them: the secret is 40 random characters, so nobody can guess it or look it up, and hashing stays fast enough to run on every request.

<a name="expiry"></a>
### Expiry

A new token expires `API_TOKENS_EXPIRATION` minutes after it's created, or never when that's `0`, the default. A token may choose its own expiry instead, with one of these options:

```go
// Expires 30 days from now.
ci, err := apitokens.Create(r, user, "ci", []string{"deploy"},
	apitokens.ExpiresIn(30*24*time.Hour))

// Expires at the end of the year.
audit, err := apitokens.Create(r, user, "audit", []string{"reports:read"},
	apitokens.ExpiresAt(time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)))

// Never expires, even when API_TOKENS_EXPIRATION is set.
backup, err := apitokens.Create(r, user, "backup", []string{"*"},
	apitokens.NeverExpires())
```

When you pass more than one, the last one wins. The package reads the time from `date.Now`, so a test's `Travel` moves it.

`Authenticate` rejects a token from the moment `expires_at` passes. `token.IsExpired(ctx)` tells you whether a token you loaded has expired, such as to mark it on the settings page. An expired token stays in the table until you [prune it](pruning.md).

<a name="listing-a-users-tokens"></a>
## Listing a user's tokens

`apitokens.TokensOf(ctx, user)` returns the user's tokens, newest first. A `PersonalAccessToken` has these fields:

| Field | Type | Holds |
| --- | --- | --- |
| `ID` | `int64` | The token's key, for revoking it |
| `TokenableType` | `string` | The owner's `TokenableType()` |
| `TokenableID` | `string` | The owner's `AuthIdentifier()` |
| `Name` | `string` | The name the user gave it |
| `Hash` | `string` | The SHA-256 hash of the secret. Left out of JSON |
| `Abilities` | `db.JSON[[]string]` | Its abilities. `token.Abilities.V` is the list |
| `LastUsedAt` | `*time.Time` | When a request last authenticated with it |
| `ExpiresAt` | `*time.Time` | When it stops working, or nil for never |
| `CreatedAt`, `UpdatedAt` | `time.Time` | Timestamps |

Its methods are `Can`, `Cant`, `IsExpired`, and `Revoke`. The hash is tagged `json:"-"`, so a list of tokens can go straight into a response:

```go
func Index(r *web.Request) *web.Response {
	tokens, err := apitokens.TokensOf(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(tokens)
}
```

`TokensOf` returns only the tokens of the user's own type and key. Using a token sets `last_used_at` but leaves `updated_at` alone, so `updated_at` changes only when your code edits the token.

<a name="revoking-tokens"></a>
## Revoking tokens

Revoking a token deletes its row, so the next request that presents it gets a `401`. There are three ways:

- `apitokens.RevokeToken(ctx, user, id)` revokes one of the user's tokens by its key. A key that isn't one of the user's tokens returns `apitokens.ErrTokenNotFound`, a `404`, so a handler can pass the key straight from the URL without letting one user revoke another's token.
- `apitokens.RevokeTokens(ctx, user)` revokes every token the user owns and returns how many there were. Use it when the user changes their password, or when you suspend them.
- `token.Revoke(ctx)` revokes a `PersonalAccessToken` you've already loaded.

```go
func Destroy(r *web.Request) *web.Response {
	id, err := r.PathInt("token")
	if err != nil {
		return web.Fail(err)
	}

	if err := apitokens.RevokeToken(r, models.CurrentUser(r), id); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
```

```go
route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
	route.Delete("/settings/tokens/{token}", tokens.Destroy)
})
```

A request that is already past `Authenticate` when you revoke its token finishes normally. Revoking stops the requests that start after it.

To let a client revoke the token it's calling with, such as a CLI's `logout` command, read the token's key from [`apitokens.Current`](abilities.md#checking-abilities-in-a-handler) and pass it to `RevokeToken`.

<a name="finding-a-token-by-its-plain-text"></a>
## Finding a token by its plain text

`apitokens.FindByPlainText(ctx, text)` returns the stored token whose key and secret match the plain text, with or without the configured prefix, or nil. It's meant for code that authenticates outside a route, such as a WebSocket handshake.

It checks only the secret. It doesn't check the token's expiry or its user type, and it doesn't load the user or record `last_used_at`. [`Authenticate`](authentication.md#when-a-token-authenticates) does all of that, so prefer it whenever a route can use it, and check `IsExpired` and `TokenableType` yourself when it can't.
