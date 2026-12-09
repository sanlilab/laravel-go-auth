# Token Abilities

- [Introduction](#introduction)
- [Checking abilities with middleware](#checking-abilities-with-middleware)
- [Checking abilities in a handler](#checking-abilities-in-a-handler)
- [Requests the session authenticated](#requests-the-session-authenticated)
- [Errors](#errors)

<a name="introduction"></a>
## Introduction

Abilities limit what a token may do, whatever its owner may do. A user who gives a CI job a token with only `servers:deploy` knows the job can't delete a server, even though the user can. Abilities are strings your application chooses when it [creates a token](tokens.md#creating-tokens), such as `servers:read`. The ability `*` allows everything.

Abilities belong to tokens, not to users. They narrow a token: they never grant a user something your authorization rules don't. Check the user's own permissions with the framework's abilities and `auth.Authorize` as usual, and check the token's abilities on top.

<a name="checking-abilities-with-middleware"></a>
## Checking abilities with middleware

Two middleware let a request through only when the token it authenticated with has the abilities:

- `apitokens.All(...)` requires every one of them.
- `apitokens.Any(...)` requires at least one.

Put them after `apitokens.Authenticate`, which is the middleware that finds the token:

```go
func API(route *routing.Router, cfg *config.Config) {
	route.Middleware(apitokens.Authenticate[models.User](models.Users{})).Group(func(route *routing.Router) {
		route.Middleware(apitokens.All("servers:read")).Get("/servers", servers.Index)
		route.Middleware(apitokens.All("servers:read", "servers:deploy")).Post("/deploys", deploys.Store)
		route.Middleware(apitokens.Any("servers:delete", "servers:admin")).Delete("/servers/{server}", servers.Destroy)
	})
}
```

A token that lacks an ability gets a `403` with an `*apitokens.MissingAbilityError`, whose `Ability` names one ability: for `All`, the first one the token lacks, and for `Any`, the first one listed. A request that didn't authenticate with a token gets a `401` with `apitokens.ErrNoToken`.

Both take at least one ability: their first parameter is a single `string`, so `apitokens.All()` doesn't compile. An empty list would require nothing.

<a name="checking-abilities-in-a-handler"></a>
## Checking abilities in a handler

`apitokens.Current(ctx)` returns the token the current request authenticated with, and false when it didn't use one. The `AccessToken` it returns has `ID`, `Name`, `Abilities`, and `ExpiresAt`, and `Can` and `Cant` check an ability, with `*` allowing everything:

```go
func Destroy(r *web.Request) *web.Response {
	token, ok := apitokens.Current(r)
	if !ok {
		return web.Fail(apitokens.ErrNoToken)
	}
	if token.Cant("servers:delete") && token.Cant("servers:admin") {
		return web.Abort(http.StatusForbidden)
	}

	// Delete the server...

	return web.NoContent()
}
```

Check in the handler when the ability depends on the request, such as one handler that needs a different ability for each action, or when one handler serves requests with and without a token.

`Current` reads the context, so it works in any function the handler passes `r` to. A context that didn't come through `apitokens.Authenticate`, such as a queued job's, has no token.

A `PersonalAccessToken` you loaded from the database, such as from `apitokens.TokensOf`, has `Can` and `Cant` too.

<a name="requests-the-session-authenticated"></a>
## Requests the session authenticated

A request that the session authenticated, such as one from your own frontend, has no token, so `Current` returns false and `All` and `Any` answer it with a `401`, even though the user is logged in.

Sanctum differs here. Its guard also authenticates first-party session requests, and treats them as holding every ability. This package keeps the two apart, so a route that checks abilities serves only tokens. To serve logged-in users on a route that also takes tokens, leave `All` and `Any` off the route and check the token in the handler only when there is one:

```go
func Index(r *web.Request) *web.Response {
	if token, ok := apitokens.Current(r); ok && token.Cant("servers:read") {
		return web.Abort(http.StatusForbidden)
	}

	// List the servers...
}
```

Such a route needs a middleware of your own that authenticates both kinds of request: `apitokens.Authenticate` authenticates only tokens, the framework's `auth.Session` only the session, and the package has no middleware that accepts either.

<a name="errors"></a>
## Errors

The ability middleware fail with these errors:

| Error | Status | When |
| --- | --- | --- |
| `*apitokens.MissingAbilityError` | `403` | The token lacks an ability the route needs. `Ability` names it |
| `apitokens.ErrNoToken` | `401` | The route checks abilities, but the request didn't authenticate with a token |

The framework renders both as JSON for a request that expects JSON, and as an error page for a browser. The JSON's message is the error's text, such as `This token is missing the servers:read ability.` To render them your own way, match them in your application's `Errors.Render`, as the framework's `errors.md` guide shows, with `errors.Is(err, apitokens.ErrNoToken)` and `errors.AsType[*apitokens.MissingAbilityError](err)`.

Tests check them with `AssertError` and `AssertErrorWhere`, as [Testing](testing.md#testing-abilities) shows.
