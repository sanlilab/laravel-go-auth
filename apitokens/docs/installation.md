# Installation and Configuration

- [Introduction](#introduction)
- [Installation](#installation)
    - [Your user type](#your-user-type)
    - [Installing the package](#installing-the-package)
    - [Running the migration](#running-the-migration)
- [Configuration](#configuration)
    - [Checks at startup](#checks-at-startup)
    - [Changing settings in code](#changing-settings-in-code)

<a name="introduction"></a>
## Introduction

`apitokens` gives your users personal access tokens, the way Laravel Sanctum does in PHP. A user creates one token per device or integration, such as a CLI or a CI job, and the client sends it in the `Authorization: Bearer` header. Each token has a name, a list of [abilities](abilities.md), an optional expiry, and the time it was last used, and the user can revoke it at any time.

The database keeps only the SHA-256 hash of each token's secret. The plain-text token exists once, in the value `apitokens.Create` returns, so your application must show it to the user right away. [Issuing and Revoking Tokens](tokens.md) covers what is stored and how.

The package plugs into Laravel's stateless authentication: `apitokens.Authenticate` is a request guard that runs through `auth.Via`. Read the framework's `authentication.md` guide first, especially its Stateless authentication section.

<a name="installation"></a>
## Installation

Add the module to your application:

```shell
go get github.com/sanlilab/laravel-go-auth/apitokens
```

Then give your user type a `TokenableType` method, list the package in `bootstrap/app.go`, and run the migration.

<a name="your-user-type"></a>
### Your user type

A user type that owns tokens implements `apitokens.Tokenable`: the framework's `auth.Authenticatable`, plus a name for the type. Add the method to `models/user.go`, with a value receiver like the others:

```go
func (User) TokenableType() string {
	return "user"
}
```

`TokenableType` is stored with every token. [`Authenticate`](authentication.md) for one user type accepts only tokens stored with that type's name, so every user type that owns tokens needs a name of its own. Two types that share a name would let a token for user 1 of one type authenticate user 1 of the other. [Several user types](authentication.md#several-user-types) shows a second type.

The token stores its owner's `AuthIdentifier` as text in `tokenable_id`, so integer, UUID, ULID, and string keys all share one table.

<a name="installing-the-package"></a>
### Installing the package

List the package once in `bootstrap/app.go`, however many user types own tokens:

```go
import (
	"github.com/sanlilab/laravel-go-auth/apitokens"
	laravel "go.laravel.com"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{apitokens.New()},
		// ...
	}
}
```

The package registers its [settings](#configuration), the `personal_access_tokens` migration, and the [`apitokens:prune-expired`](pruning.md) command. It adds no routes and no global middleware: you put [`apitokens.Authenticate`](authentication.md) on the routes that take tokens.

<a name="running-the-migration"></a>
### Running the migration

Run the migrations to create the `personal_access_tokens` table:

```shell
laravel migrate
```

| Column | Holds |
| --- | --- |
| `id` | The token's key, which is also the part of the plain-text token before the `\|` |
| `tokenable_type` | The owner's `TokenableType()` |
| `tokenable_id` | The owner's `AuthIdentifier()` |
| `name` | The name the user gave the token |
| `token` | The SHA-256 hash of the secret, 64 hex characters, with a unique index |
| `abilities` | The abilities, as a JSON array |
| `last_used_at` | When a request last authenticated with the token |
| `expires_at` | When the token stops working, or `NULL` for never. Indexed, for pruning |
| `created_at`, `updated_at` | Timestamps |

An index on `tokenable_type` and `tokenable_id` serves the lookups of a user's tokens. The table and the queries work on SQLite, PostgreSQL, MySQL, and MariaDB.

<a name="configuration"></a>
## Configuration

The package reads these environment variables into `apitokens.Config` when the application starts:

| Variable | Field | Means | Default |
| --- | --- | --- | --- |
| `API_TOKENS_EXPIRATION` | `Expiration` | Minutes until a new token expires. `0` means a new token never expires unless it sets its own expiry | `0` |
| `API_TOKENS_PREFIX` | `Prefix` | Text put before every new token, such as `acme_` | empty |

`API_TOKENS_EXPIRATION` applies when a token is created: it sets that token's `expires_at`. Changing the variable later doesn't change the tokens that already exist. A token may set its own expiry instead, as [Expiry](tokens.md#expiry) shows.

A prefix lets a secret scanner recognize your tokens when one leaks into a repository or a log, through a pattern that matches the prefix. `Authenticate` still accepts tokens issued before you set a prefix, because a token without the prefix parses as it is. Changing a prefix that was already set breaks the tokens issued with the old one: the old prefix stays in front of the key, so the key doesn't parse, and those clients get a `401`.

<a name="checks-at-startup"></a>
### Checks at startup

The package checks its settings when the application starts, so a bad setting stops a deployment instead of failing every token you create. The application refuses to start when:

- `API_TOKENS_EXPIRATION` isn't a whole number.
- `API_TOKENS_EXPIRATION` is negative, or more minutes than a `time.Duration` holds (about 292 years, 153,722,867 minutes). The error names the variable.
- Code sets `Config.Expiration` below zero.

<a name="changing-settings-in-code"></a>
### Changing settings in code

`apitokens.New` takes functions that change the settings after the package reads them from the environment:

```go
Packages: []laravel.Package{
	apitokens.New(func(cfg *apitokens.Config) {
		cfg.Prefix = "acme_"
		cfg.Expiration = 90 * 24 * time.Hour
	}),
},
```

Read the settings the application started with from `apitokens.From(ctx).Config()`.
