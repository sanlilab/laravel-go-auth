# Installation and Configuration

- [Introduction](#introduction)
- [Installation](#installation)
    - [Your user type](#your-user-type)
    - [Installing the package](#installing-the-package)
    - [The routes](#the-routes)
    - [Running the migration](#running-the-migration)
- [The relying party](#the-relying-party)
    - [Local development](#local-development)
- [Configuration](#configuration)
    - [Checks at startup](#checks-at-startup)
    - [Changing settings in code](#changing-settings-in-code)
- [The cache store](#the-cache-store)

<a name="introduction"></a>
## Introduction

`passkeys` lets users log in with passkeys: Face ID, Touch ID, Windows Hello, a password manager, or a security key, without typing a username or a password. A user registers a passkey from a settings page while logged in, and from then on logs in by choosing it in the browser's dialog or autofill.

The server side of WebAuthn comes from [`github.com/go-webauthn/webauthn`](https://github.com/go-webauthn/webauthn). The package gives you six routes that speak WebAuthn's JSON, a function for each step of a ceremony for handlers of your own, a `passkeys` table, and a browser helper. The browser side is yours to call: the browser's own WebAuthn methods, the package's [browser helper](javascript.md#the-browser-helper), or any other WebAuthn client, as [The Browser Side](javascript.md) explains. The server stores only public keys, so its database holds nothing that logs anyone in.

The package plugs into the framework's session authentication. Read the framework's `authentication.md`, `session.md`, and `cache.md` guides first.

<a name="installation"></a>
## Installation

Add the module to your application:

```shell
go get github.com/sanlilab/laravel-go-auth/passkeys
```

Then give your user type two methods, list the package in `bootstrap/app.go`, and run the migration.

<a name="your-user-type"></a>
### Your user type

A user type that can have passkeys implements `passkeys.User`: the framework's `auth.Authenticatable`, plus two methods. Add them to `models/user.go`, with value receivers like the others:

```go
func (User) PasskeyType() string {
	return "user"
}

func (u User) PasskeyName() string {
	return u.Email
}

// Optional: a friendlier name shown next to the account name.
func (u User) PasskeyDisplayName() string {
	return u.Name
}
```

- `PasskeyType` is stored with each passkey. A passkey logs in only a user of the type it was registered for.
- `PasskeyName` is the account name the browser and the password manager show next to the passkey, such as an email address. `PasskeyDisplayName`, from the optional `passkeys.DisplayNamer` interface, is a friendlier name shown with it, and defaults to `PasskeyName`. Both are copied onto the authenticator when the passkey is registered, so a later change doesn't reach passkeys that already exist.

The table stores the user's `AuthIdentifier` as text, so integer, UUID, ULID, and string keys all work.

<a name="installing-the-package"></a>
### Installing the package

List the package in `bootstrap/app.go`, for the user type that `auth.Session` logs in:

```go
import (
	"github.com/sanlilab/laravel-go-auth/passkeys"
	laravel "go.laravel.com"

	"app/models"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{passkeys.New[models.User](models.Users{})},
		// ...
	}
}
```

`passkeys.New` takes the value that finds the owner of the passkey a login presents, by their `AuthIdentifier`. Pass the same `auth.Users` you give `laravel.Options.Users`, such as a `models.Users` that keeps suspended accounts out, or `auth.ModelUsers[models.User]{}` when your application has none. Return `nil, nil` from its `Find` to keep a user out: their passkeys then fail to log in, and stay registered. The package can't read `laravel.Options.Users` itself, because Laravel doesn't expose it to packages, so you pass it here. A nil value panics.

The package registers its [settings](#configuration), the migration, the routes, and the browser helper at `/vendor/passkeys/passkeys.js`, and [checks the settings](#checks-at-startup) when the application starts.

<a name="the-routes"></a>
### The routes

A passkey takes six routes: two to register one, two to log in with one, and two for a settings page to list and delete them. The package registers them in the `web` group, because a ceremony keeps its ID in the session:

| Method and path | Name | Handler | Does |
| --- | --- | --- | --- |
| `POST /user/passkeys/options` | `passkeys.options` | `Options` | Starts [registering a passkey](registering.md) for the logged-in user |
| `POST /user/passkeys` | `passkeys.store` | `Store` | Verifies the new passkey and stores it |
| `GET /user/passkeys` | `passkeys.index` | `Index` | [Lists](managing.md) the user's passkeys |
| `DELETE /user/passkeys/{passkey}` | `passkeys.destroy` | `Destroy` | Deletes one of them |
| `POST /login/passkey/options` | `passkeys.login.options` | `LoginOptions` | Starts a [login](login.md) |
| `POST /login/passkey` | `passkeys.login` | `Login` | Verifies the passkey and logs its owner in |

The four that manage passkeys run `auth.Authenticate`, then `Config.ManageMiddleware`, such as a [password confirmation](registering.md#asking-for-the-password-first). The two login routes count each client's requests themselves, as [Security Notes](security.md#rate-limits) describes.

`PASSKEYS_MANAGE_PATH` and `PASSKEYS_LOGIN_PATH` move the two groups. When a route needs to do more, such as asking for a two-factor code after a passkey, set `PASSKEYS_ROUTES=false` and register the routes yourself: serve the package's handlers, which are methods of the value `passkeys.New` returns, where they fit, and write the others around the same functions. [Logging In](login.md#verifying-a-login-in-your-own-handler) and [Passkeys and Two-Factor Authentication](two-factor.md) show how.

<a name="running-the-migration"></a>
### Running the migration

Run the migrations to create the `passkeys` table:

```shell
laravel migrate
```

| Column | Holds |
| --- | --- |
| `authenticatable_type`, `authenticatable_id` | The owner's `PasskeyType()` and `AuthIdentifier()`. Indexed together |
| `user_handle` | The random UUID the authenticator stores as the user's ID |
| `credential_id` | The SHA-256 of the passkey's credential ID, with a unique index |
| `name` | The name the user gave it |
| `credential` | The `go-webauthn` credential as JSON: the public key and what the authenticator reported at registration |
| `sign_count` | The highest signature counter a login has shown, or `0` |
| `last_used_at` | When the passkey last logged its owner in |
| `created_at`, `updated_at` | Timestamps |

The table works on SQLite, PostgreSQL, MySQL, and MariaDB.

<a name="the-relying-party"></a>
## The relying party

In WebAuthn, your application is the relying party. A browser binds each passkey to the relying party's ID, a domain, and only offers the passkey on pages of that domain. The package builds the relying party from `APP_URL` unless you configure it:

- The origin is `PASSKEYS_ORIGIN`, or `APP_URL`. Logins and registrations are accepted only from that exact origin: its scheme, host, and port. Subdomains and other ports are refused.
- The relying party ID is `PASSKEYS_RP_ID`, or the origin's host. It must be the origin's host or a domain the host belongs to: an origin of `https://login.example.com` may use `example.com` or `login.example.com`.
- The name browsers show while asking for a passkey is `PASSKEYS_RP_NAME`, or `APP_NAME`.

Choose the relying party ID before users register passkeys, and keep it. Passkeys registered under one ID never work under another, so changing it, or moving the application to another domain, leaves every user without their passkeys.

<a name="local-development"></a>
### Local development

Browsers allow passkeys only on HTTPS origins and on `http://localhost`. Use `APP_URL=http://localhost:8000`, with the port your server listens on, rather than `http://127.0.0.1:8000`: an origin whose host is an IP address has no domain to be the relying party ID, so the application doesn't start with it.

<a name="configuration"></a>
## Configuration

The package reads these environment variables into `passkeys.Config` when the application starts:

| Variable | Field | Means | Default |
| --- | --- | --- | --- |
| `PASSKEYS_RP_ID` | `RelyingPartyID` | The domain passkeys are bound to | The origin's host |
| `PASSKEYS_ORIGIN` | `Origin` | The one origin browsers may call from | `APP_URL` |
| `PASSKEYS_RP_NAME` | `RelyingPartyName` | The name browsers show while asking for a passkey | `APP_NAME` |
| `PASSKEYS_ATTEMPTS_PER_MINUTE` | `AttemptsPerMinute` | Passkey logins each client may attempt per minute. A successful login starts the count over | `10` |
| `PASSKEYS_LOGIN_OPTIONS_PER_MINUTE` | `LoginOptionsPerMinute` | Passkey logins each client may start per minute, by asking for login options | `30` |
| `PASSKEYS_ROUTES` | `Routes` | Whether the package registers its six routes | `true` |
| `PASSKEYS_MANAGE_PATH` | `ManagePath` | Where the four routes that manage passkeys live | `/user/passkeys` |
| `PASSKEYS_LOGIN_PATH` | `LoginPath` | Where the two login routes live | `/login/passkey` |
| none | `ManageMiddleware` | Middleware for the four routes that manage passkeys, after `auth.Authenticate` | none |

The package has no setting for where the browser goes after a login: the browser code that made the request picks that, because only your application knows its pages.

<a name="checks-at-startup"></a>
### Checks at startup

The package builds the relying party when the application starts, so settings that can't work stop a deployment instead of every passkey. The application refuses to start, with an error that names the setting, when:

- The origin isn't an `http` or `https` URL with a host, or its host is an IP address.
- The relying party ID isn't the origin's host or a domain it belongs to.
- `PASSKEYS_ATTEMPTS_PER_MINUTE` or `PASSKEYS_LOGIN_OPTIONS_PER_MINUTE` is below `1`, which would refuse every login.
- A path doesn't start with `/` while the routes are on.
- A number variable isn't a whole number, or `PASSKEYS_ROUTES` isn't a boolean.

<a name="changing-settings-in-code"></a>
### Changing settings in code

`passkeys.New` takes functions that change the settings after the package reads them from the environment:

```go
Packages: []laravel.Package{
	passkeys.New[models.User](models.Users{}, func(cfg *passkeys.Config) {
		cfg.RelyingPartyID = "example.com"
		cfg.RelyingPartyName = "Acme"
		cfg.ManageMiddleware = []web.Middleware{middleware.PasswordConfirmed{}}
	}),
},
```

Here `middleware.PasswordConfirmed` stands for a middleware of your own. Read the settings the application started with from `passkeys.From[models.User](ctx).Config()`.

<a name="the-cache-store"></a>
## The cache store

Between the request for options and the browser's answer, a ceremony's state waits in the default cache store, and the login rate limits count there too. When the application runs on more than one server or process, the cache must be one they share: set `CACHE_STORE=database` or `CACHE_STORE=redis`. With the `memory` store, an answer that reaches another process than its options fails with `passkeys.ErrNoCeremony`. [Security Notes](security.md#ceremonies) explains why the state lives in the cache.
