---
name: apitokens
description: Issues, checks, and revokes personal access tokens in a Laravel Go application with the github.com/sanlilab/laravel-go-auth/apitokens package (hashed, scoped, expiring tokens, like Sanctum). Use when implementing `TokenableType`, protecting routes with `apitokens.Authenticate`, `apitokens.All` or `apitokens.Any`, creating or revoking tokens, setting the `API_TOKENS_*` variables, pruning expired tokens, or testing token-protected routes.
---

# API tokens with apitokens

## Read the installed guides first

The package ships Markdown guides for the exact version in the application's `go.mod`. From the application's root, print their directory with this skill's script, then read the guide for your task before writing code. Never guess this package's API from Sanctum or from the Rust crate it was ported from.

```sh
sh .agents/skills/apitokens/scripts/docs-path.sh
```

Adjust the path if the skill is installed elsewhere, such as `.claude/skills/`. `<docs>/documentation.md` lists every guide.

| Task | Guide |
| --- | --- |
| Install, `TokenableType`, the table, `API_TOKENS_*`, startup checks | `installation.md` |
| `apitokens.Create`, the plain text, what is stored, expiry, listing, revoking | `tokens.md` |
| `apitokens.Authenticate`, when a token authenticates, several user types, throttling | `authentication.md` |
| `All`, `Any`, `Current`, session requests, `ErrNoToken`, `MissingAbilityError` | `abilities.md` |
| `apitokens:prune-expired` and its schedule | `pruning.md` |
| Tests | `testing.md` |

Authentication itself is the framework's: read its `authentication.md` (Stateless authentication) and `testing.md` in the `go.laravel.com` module's `docs/`.

## Rules

- List `apitokens.New()` once in `laravel.Options.Packages`, however many user types own tokens.
- Protect token routes with `apitokens.Authenticate[models.User](users)`, not a hand-written `auth.Via` guard: only `Authenticate` makes the token available to `Current`, `All`, and `Any`.
- Pass `Authenticate` the same `auth.Users` the application uses for logins (`models.Users{}`), or `auth.ModelUsers[models.User]{}` when it has none. It finds token owners with it, so that's where suspended accounts are kept out.
- Give every user type its own `TokenableType()`, and never change it once tokens exist. Two types with the same name let a token of one authenticate the other type's user with the same key.
- The plain text exists only in the `NewToken` that `Create` returns. Put `token.PlainText.Reveal()` in the response that created the token, once. Never log it, store it in a column, the session, or a flash message, put it in a URL, or format it into an error. `PlainTextToken` refuses to marshal to JSON on purpose.
- Put token routes in `routes/api.go`, with `All` or `Any` after `Authenticate`. They answer `401` to a request the session authenticated, unlike Sanctum, so never put them on routes your own frontend calls with the session.
- Abilities only narrow a token. Still authorize the user with `auth.Authorize`.
- Revoke a key that came from a request with `apitokens.RevokeToken(r, user, id)`, which returns a `404` for another user's token. Never delete a `PersonalAccessToken` found by a raw ID from the request.
- Schedule `apitokens:prune-expired`: expired tokens stay in the table until it runs.
- The package doesn't rate limit token requests. Add `middleware.ThrottlePerMinute` after `Authenticate`.
- In tests, create a real token and send it with `client.WithToken(token.PlainText.Reveal())`. `ActingAs` skips the guard, so every route behind `All` or `Any` answers `401` to it.
