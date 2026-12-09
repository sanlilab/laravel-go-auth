# apitokens

<a href="https://sanlilab.dev">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/sanlilab/assets/main/logo/made-by-sanlilab-dark.svg">
    <img alt="Made by SanliLab" src="https://raw.githubusercontent.com/sanlilab/assets/main/logo/made-by-sanlilab-light.svg" height="32">
  </picture>
</a>

Hashed, scoped, expiring API tokens for [Laravel Go](https://laravel.com/go), like Laravel Sanctum's personal access tokens.

Users create one token per device or integration. The plain-text token is shown once; the database keeps only the SHA-256 hash of its secret, compared in constant time. Each token carries a list of abilities, an optional expiry, and the time it was last used, and can be revoked at any time. `apitokens.Authenticate` is a request guard that runs through the framework's `auth.Via`.

## Installation

```shell
go get github.com/sanlilab/laravel-go-auth/apitokens
```

Give your user model a `TokenableType` method, and list the package in `bootstrap/app.go`:

```go
// models/user.go
func (User) TokenableType() string {
	return "user"
}
```

```go
// bootstrap/app.go
Packages: []laravel.Package{apitokens.New()},
```

Then run `laravel migrate` to create the `personal_access_tokens` table.

## Example

A logged-in user creates a token, and a client calls the API with it:

```go
// On the settings page. Show the plain text now: it can't be read again.
func StoreToken(r *web.Request) *web.Response {
	token, err := apitokens.Create(r, models.CurrentUser(r), "deploy-bot",
		[]string{"servers:read", "servers:deploy"},
		apitokens.ExpiresIn(30*24*time.Hour))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]string{"token": token.PlainText.Reveal()})
}

// In routes/api.go. Clients send Authorization: Bearer <token>.
func API(route *routing.Router, cfg *config.Config) {
	route.Middleware(apitokens.Authenticate[models.User](models.Users{})).Group(func(route *routing.Router) {
		route.Middleware(apitokens.All("servers:read")).Get("/servers", servers.Index)
	})
}
```

A token without `servers:read` gets a `403`. A request the session authenticated has no token, so `All` answers it with a `401`, unlike Sanctum.

## Library choice

The package uses only the Go standard library for its cryptography: `crypto/sha256` hashes secrets, `crypto/subtle` compares hashes in constant time, and the secrets come from `crypto/rand` through the framework's `str.Random`. A token is a random secret looked up by key and compared by hash, which these primitives do completely. A third-party library would add a dependency without adding a check.

## Documentation

The guides cover every option, error, and limit. They ship inside the module, in its `docs/` directory, so the copy in your module cache matches the version in your `go.mod`.

- [Installation and Configuration](docs/installation.md): your user type, the package, the table, and the `API_TOKENS_*` variables.
- [Issuing and Revoking Tokens](docs/tokens.md): creating tokens, the plain text, what is stored, expiry, listing, and revoking.
- [Authenticating Requests](docs/authentication.md): `Authenticate`, when a token authenticates, several user types, and throttling.
- [Token Abilities](docs/abilities.md): the `All` and `Any` middleware, `Current`, session requests, and errors.
- [Pruning Expired Tokens](docs/pruning.md): the `apitokens:prune-expired` command and its schedule.
- [Testing](docs/testing.md): sending tokens in tests, abilities, expiry, and pruning.

## Agent skill

The module also ships an [Agent Skill](https://agentskills.io) that points coding agents at the guides for your installed version and lists the rules they most often get wrong. Install it into your application with:

```shell
npx skills add sanlilab/laravel-go-auth --skill apitokens
```

## License

MIT
