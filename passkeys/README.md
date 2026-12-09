# passkeys

<a href="https://sanlilab.dev">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/sanlilab/assets/main/logo/made-by-sanlilab-dark.svg">
    <img alt="Made by SanliLab" src="https://raw.githubusercontent.com/sanlilab/assets/main/logo/made-by-sanlilab-light.svg" height="32">
  </picture>
</a>

Passwordless login with passkeys (WebAuthn) for [Laravel Go](https://laravel.com/go), built on [`go-webauthn`](https://github.com/go-webauthn/webauthn).

Users register a passkey from a settings page, and from then on log in with Face ID, Touch ID, Windows Hello, a password manager, or a security key, without a username or a password. The server stores only public keys. Each ceremony works once, the signature counter catches cloned authenticators, and logins are rate limited per client.

## Installation

```shell
go get github.com/sanlilab/laravel-go-auth/passkeys
```

Give your user model two methods, and list the package in `bootstrap/app.go` for that user type:

```go
// models/user.go
func (User) PasskeyType() string   { return "user" }
func (u User) PasskeyName() string { return u.Email }
```

```go
// bootstrap/app.go
Packages: []laravel.Package{passkeys.New[models.User](models.Users{})},
```

`passkeys.New` takes the `auth.Users` that finds the owner of the passkey a login presents: the same value you give `laravel.Options.Users`, or `auth.ModelUsers[models.User]{}`. Passkeys are bound to `APP_URL`'s host. Then run `laravel migrate` to create the `passkeys` table.

## Example

The package registers six routes in the `web` group: `POST /user/passkeys/options` and `POST /user/passkeys` to register a passkey, `GET` and `DELETE /user/passkeys` to manage them, and `POST /login/passkey/options` and `POST /login/passkey` to log in. The browser helpers from the npm package [`@sanlilab/laravel-passkeys`](https://www.npmjs.com/package/@sanlilab/laravel-passkeys), the same package the Rust crate uses, run a ceremony against them:

```shell
npm install @sanlilab/laravel-passkeys
```

```ts
import { loginWithPasskey, registerPasskey } from "@sanlilab/laravel-passkeys";

// On the settings page, for a logged-in user...
await registerPasskey({ optionsUrl: "/user/passkeys/options", url: "/user/passkeys", name: "MacBook" });

// On the login page...
const { two_factor } = await loginWithPasskey({ optionsUrl: "/login/passkey/options", url: "/login/passkey" });
window.location.assign(two_factor ? "/two-factor-challenge" : "/dashboard");
```

The package is optional: the browser's own `parseCreationOptionsFromJSON`, `parseRequestOptionsFromJSON`, and `toJSON()` speak the same JSON.

To do something of your own after a passkey, such as asking for a [`twofactor`](../twofactor) code, turn the routes off and write the login handler around `passkeys.VerifyLogin`, as the two-factor guide shows.

## Library choice

The package builds on [`github.com/go-webauthn/webauthn`](https://github.com/go-webauthn/webauthn) v0.18.2, the WebAuthn library most Go projects use, maintained by the go-webauthn organization and pinned at a release from September 2026. It builds the options, and verifies registrations and logins: the challenge, the origin, the relying party ID, user verification, and the signature. The package adds what the library leaves to its callers: single-use ceremonies kept in the cache, the signature counter check in one conditional update, rate limits, and the routes.

User handles are random UUIDs from [`github.com/google/uuid`](https://github.com/google/uuid) v1.6.0, which `go-webauthn` and Laravel already depend on. The tests sign with the software authenticator [`github.com/descope/virtualwebauthn`](https://github.com/descope/virtualwebauthn) v1.0.5, a test-only dependency.

## Documentation

The guides cover every option, error, and limit. They ship inside the module, in its `docs/` directory, so the copy in your module cache matches the version in your `go.mod`.

- [Installation and Configuration](docs/installation.md): your user type, the package, the routes, the table, the relying party, the `PASSKEYS_*` variables, and the cache store.
- [Registering Passkeys](docs/registering.md): the options, the credential, names, what is stored, errors, your own handlers, and password confirmation.
- [Logging In](docs/login.md): the options, the passkey's answer, what a login checks, errors, and your own login handler.
- [Managing Passkeys](docs/managing.md): listing and deleting passkeys, a settings page of your own, and middleware for the routes.
- [The Browser Side](docs/javascript.md): the wire format, the browser's own methods, autofill, CSRF, and `@sanlilab/laravel-passkeys`.
- [Passkeys and Two-Factor Authentication](docs/two-factor.md): asking for a `twofactor` code after a passkey.
- [Security Notes](docs/security.md): what is stored, ceremonies, the signature counter, and rate limits.
- [Testing](docs/testing.md): tests without an authenticator, and a software authenticator for full ceremonies.

## Agent skill

The module also ships an [Agent Skill](https://agentskills.io) that points coding agents at the guides for your installed version and lists the rules they most often get wrong. Install it into your application with:

```shell
npx skills add sanlilab/laravel-go-auth --skill passkeys
```

## License

MIT
