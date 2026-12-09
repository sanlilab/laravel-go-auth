# Installation

- [Introduction](#introduction)
- [Installation](#installation)
    - [Your user type](#your-user-type)
    - [Installing the package](#installing-the-package)
    - [Running the migrations](#running-the-migrations)
- [What your application builds](#what-your-application-builds)
- [Before you deploy](#before-you-deploy)
    - [The encryption key](#the-encryption-key)
    - [The cache store](#the-cache-store)

<a name="introduction"></a>
## Introduction

`twofactor` adds time-based one-time passwords (TOTP, RFC 6238) to your password logins, the way Laravel Fortify's two-factor authentication does in PHP. A user scans a QR code with an authenticator app, such as Google Authenticator, 1Password, or Authy, and confirms it with the first six-digit code. From then on, logging in takes their password and a code from the app, or one of their single-use [recovery codes](recovery-codes.md).

The package stores the authenticator secret encrypted with your application's `APP_KEY`, and stores only SHA-256 hashes of recovery codes. Each code works once, and wrong answers are rate limited per user. The codes come from [`github.com/pquerna/otp`](https://github.com/pquerna/otp): SHA-1, six digits, 30-second steps, which every authenticator app supports.

The package plugs into the framework's session authentication. Read the framework's `authentication.md` and `session.md` guides first.

<a name="installation"></a>
## Installation

Add the module to your application:

```shell
go get github.com/sanlilab/laravel-go-auth/twofactor
```

Then give your user type two methods, list the package in `bootstrap/app.go`, and run the migrations.

<a name="your-user-type"></a>
### Your user type

A user type that can turn on two-factor authentication implements `twofactor.User`: the framework's `auth.Authenticatable`, plus two methods. Add them to `models/user.go`, with value receivers like the others:

```go
func (User) TwoFactorType() string {
	return "user"
}

func (u User) TwoFactorAccount() string {
	return u.Email
}
```

- `TwoFactorType` is stored with the user's secret. Never change it once users have turned two-factor authentication on: their secrets keep the old name, the package no longer finds them, and those users' logins would stop asking for a code.
- `TwoFactorAccount` is the account name the authenticator app shows under the issuer, such as an email address. It can't contain `:`, which the `otpauth://` URL uses to separate it from the issuer: [`Enable`](enabling.md#starting-the-setup) returns `twofactor.ErrInvalidAccountName` for such a name. The name only labels the entry in the app. Codes don't depend on it, so a user whose email changes keeps a working app.

The tables store the user's `AuthIdentifier` as text, so integer, UUID, ULID, and string keys all work.

<a name="installing-the-package"></a>
### Installing the package

List the package in `bootstrap/app.go`, for the user type that `auth.Session` logs in:

```go
import (
	"github.com/sanlilab/laravel-go-auth/twofactor"
	laravel "go.laravel.com"

	"app/models"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{twofactor.New[models.User](models.Users{})},
		// ...
	}
}
```

`twofactor.New` takes the value that finds the user whose login waits for a code, by their `AuthIdentifier`. Pass the same `auth.Users` you give `laravel.Options.Users`, such as a `models.Users` that keeps suspended accounts out, or `auth.ModelUsers[models.User]{}` when your application has none. The package can't read `laravel.Options.Users` itself, because Laravel doesn't expose it to packages, so you pass it here. A nil value panics.

An application has one `auth.Session` middleware, for one user type, so it installs the package once, for that type.

The package registers its [settings](configuration.md), the migrations, and the [challenge route](challenge.md#the-challenge-route), and [checks the settings](configuration.md#checks-at-startup) when the application starts.

<a name="running-the-migrations"></a>
### Running the migrations

Run the migrations:

```shell
laravel migrate
```

They create two tables. `two_factor_credentials` holds one row per user who has started enabling two-factor authentication:

| Column | Holds |
| --- | --- |
| `authenticatable_type`, `authenticatable_id` | The user's `TwoFactorType()` and `AuthIdentifier()`. Unique together |
| `secret` | The base32 secret, encrypted with `APP_KEY` |
| `confirmed_at` | When the user confirmed their app, or `NULL` while they haven't |
| `last_used_step` | The 30-second step of the last code accepted, so no code works twice |

`two_factor_recovery_codes` holds one row per recovery code: the credential it belongs to, the SHA-256 hash of the code, and `used_at`. Deleting a credential deletes its recovery codes through the foreign key. The tables work on SQLite, PostgreSQL, MySQL, and MariaDB, and every index and foreign key name fits their limits.

<a name="what-your-application-builds"></a>
## What your application builds

The package gives you functions, a challenge route, and a middleware. The pages are yours:

1. A settings section where the user turns two-factor authentication on and off: it calls [`Enable`, `Confirm`, and `Disable`](enabling.md).
2. Your login handler, which checks the password and, for a user with two-factor authentication, [starts a challenge](challenge.md#starting-a-challenge) instead of logging them in.
3. A challenge page with a form for the code or a recovery code. The form posts to the package's [challenge route](challenge.md#the-challenge-route).
4. A way to show and regenerate [recovery codes](recovery-codes.md).

Optionally, the [`Required` middleware](enabling.md#requiring-two-factor-authentication) keeps users without two-factor authentication out of some routes.

<a name="before-you-deploy"></a>
## Before you deploy

<a name="the-encryption-key"></a>
### The encryption key

The secrets are encrypted with `APP_KEY` through the framework's `crypt.Encrypted`, so the key must stay the same as long as the secrets exist. When you rotate it, list the old key in `APP_PREVIOUS_KEYS`, as the framework's `encryption.md` guide describes. A secret that no key decrypts can't be loaded. Every function that reads the user's credential, `IsEnabled` and `Disable` included, then fails, so your login handler can't log that user in at all, not even with a recovery code, until you delete their row from `two_factor_credentials`.

<a name="the-cache-store"></a>
### The cache store

The [rate limit](configuration.md#rate-limits) on answers keeps its counters in the default cache store. The `memory` store keeps a separate count in each process, so an application that runs on more than one server or process allows that many more guesses. Set `CACHE_STORE` to `database` or `redis` in production. The `database` store needs its table, as the framework's `cache.md` guide describes.
