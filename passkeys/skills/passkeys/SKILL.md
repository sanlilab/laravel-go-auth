---
name: passkeys
description: Adds passwordless login with passkeys (WebAuthn) to a Laravel Go application with the github.com/sanlilab/laravel-go-auth/passkeys package and its browser helper. Use when implementing `PasskeyType` and `PasskeyName`, installing `passkeys.New`, using or replacing the passkey routes, calling `RegistrationOptionsFor`, `Register`, `LoginOptionsFor` or `VerifyLogin`, configuring the relying party or the `PASSKEYS_*` variables, building the passkey settings page or login button, writing the browser side with `navigator.credentials` or `registerPasskey`/`loginWithPasskey`, combining passkeys with twofactor, deploying to more than one server, or testing passkey routes.
---

# Passkeys with passkeys

## Read the installed guides first

The package ships Markdown guides for the exact version in the application's `go.mod`. From the application's root, print their directory with this skill's script, then read the guide for your task before writing code. Never guess this package's API from Laravel's PHP passkey packages or from the Rust crate it was ported from.

```sh
sh .agents/skills/passkeys/scripts/docs-path.sh
```

Adjust the path if the skill is installed elsewhere, such as `.claude/skills/`. `<docs>/documentation.md` lists every guide.

| Task | Guide |
| --- | --- |
| Install, `passkeys.User`, `passkeys.New`, the routes, the table, the relying party, `PASSKEYS_*`, the cache store | `installation.md` |
| `RegistrationOptionsFor`, `Register`, `RegistrationCredential`, the options and credential JSON, names, errors, password confirmation | `registering.md` |
| `LoginOptionsFor`, `VerifyLogin`, `LoginCredential`, `LoginResponse`, the options and credential JSON, errors, your own login handler | `login.md` |
| `List`, `Delete`, the list and delete routes, `ManageMiddleware` | `managing.md` |
| The wire format, the browser's `parse*FromJSON`/`toJSON()`, autofill, CSRF, the browser helper at `/vendor/passkeys/passkeys.js` | `javascript.md` |
| Asking for a `twofactor` code after a passkey | `two-factor.md` |
| What is stored, ceremonies, the signature counter, rate limits | `security.md` |
| Tests, the software authenticator | `testing.md` |

Sessions, caching, and CSRF are the framework's: read its `session.md`, `cache.md`, `csrf.md`, and `testing.md` in the `go.laravel.com` module's `docs/`.

## Rules

- Install `passkeys.New[models.User](users)` once, for the user type `auth.Session` logs in. Pass the same `auth.Users` the application gives `laravel.Options.Users` (such as `models.Users{}`), or `auth.ModelUsers[models.User]{}` when it has none; its `Find` is where suspended accounts are kept out.
- The package registers six routes in the `web` group, named `passkeys.*`. Pass their URLs to the browser code, or render them with `{{route "passkeys.login"}}`. Add a password confirmation to the four management routes with `Config.ManageMiddleware`.
- To change what a route does, such as asking for a two-factor code after a passkey, set `PASSKEYS_ROUTES=false`, serve the package's handler methods where they fit, and write your own handler around `VerifyLogin` or `Register`. Never leave the package's `POST /login/passkey` on next to a login handler that asks for a code: it skips the code.
- Declare `passkeys.RegistrationCredential` or `passkeys.LoginCredential` as a field of your input struct and read it with `r.Bind` or `r.Validate`. Never parse the credential yourself; the functions check it.
- `VerifyLogin` doesn't log anyone in: call `auth.Login` yourself, or `twofactor.Challenge` for users with `twofactor.IsEnabled` and answer `passkeys.LoginResponse{TwoFactor: true}`.
- The browser speaks WebAuthn's JSON: `PublicKeyCredential.parseCreationOptionsFromJSON(options.publicKey)`, `parseRequestOptionsFromJSON`, and `credential.toJSON()` work in Chrome/Edge 129+, Firefox 119+ and Safari 18.4+. Elsewhere, use the helper the package serves at `{{vendorAsset "passkeys" "passkeys.js"}}`, or `@sanlilab/laravel-passkeys` from npm. The browser picks where to go after a login from `{ "two_factor": bool }`.
- Never change `PasskeyType()` once passkeys exist.
- Use `CACHE_STORE=database` or `redis` whenever the application runs on more than one server or process. Ceremony state and the login rate limits live in the cache, and with `memory` an answer that reaches another process fails with `ErrNoCeremony`.
- Choose the relying party ID (`PASSKEYS_RP_ID`, default `APP_URL`'s host) before users register passkeys, and never change it: passkeys bound to the old ID stop working. Use `http://localhost`, not `127.0.0.1`, in development.
- Every answer needs fresh options from the same session: never cache or reuse options.
- In tests, use `ActingAs` for the management routes, and `github.com/descope/virtualwebauthn` for full ceremonies, with `APP_URL=http://localhost`. Give each browser its own cookie jar with `client.NewBrowser()`.
