---
name: twofactor
description: Adds TOTP two-factor authentication with recovery codes to a Laravel Go application with the github.com/sanlilab/laravel-go-auth/twofactor package (like Fortify's two-factor authentication). Use when implementing `TwoFactorType` and `TwoFactorAccount`, writing the two-factor settings page, changing the login handler, adding the challenge page, showing or regenerating recovery codes, using the `Required` middleware, setting the `TWO_FACTOR_*` variables, or testing two-factor logins.
---

# Two-factor authentication with twofactor

## Read the installed guides first

The package ships Markdown guides for the exact version in the application's `go.mod`. From the application's root, print their directory with this skill's script, then read the guide for your task before writing code. Never guess this package's API from Fortify or from the Rust crate it was ported from.

```sh
sh .agents/skills/twofactor/scripts/docs-path.sh
```

Adjust the path if the skill is installed elsewhere, such as `.claude/skills/`. `<docs>/documentation.md` lists every guide.

| Task | Guide |
| --- | --- |
| Install, `twofactor.User`, `twofactor.New`, the tables, `APP_KEY`, the cache store | `installation.md` |
| `TWO_FACTOR_*` variables, startup checks, the time window, rate limits | `configuration.md` |
| `Enable`, `Confirm`, `Disable`, `IsEnabled`, `Required`, the errors | `enabling.md` |
| The login handler, `Challenge`, the challenge page and route, `ReadAnswer`, `PassChallenge` | `challenge.md` |
| Showing, counting, and regenerating recovery codes | `recovery-codes.md` |
| Tests, generating codes with `pquerna/otp` | `testing.md` |

Logins and sessions are the framework's: read its `authentication.md`, `session.md`, and `testing.md` in the `go.laravel.com` module's `docs/`.

## Rules

- Install `twofactor.New[models.User](users)` once, for the user type `auth.Session` logs in. Pass the same `auth.Users` the application gives `laravel.Options.Users` (such as `models.Users{}`), or `auth.ModelUsers[models.User]{}` when it has none.
- Never change `TwoFactorType()` once users have turned two-factor authentication on: their secrets stop being found, and their logins stop asking for a code.
- In the login handler, check the password with `auth.Validate`, never `auth.Attempt`. For a user with `twofactor.IsEnabled`, call `twofactor.Challenge(r, user, remember)` and redirect to the challenge page instead of logging them in.
- The package registers `POST /two-factor-challenge` as `twofactor.login`. Write the challenge page yourself, at `GET` on the same path: its form posts exactly one of `code` or `recovery_code`. For a handler of your own, set `TWO_FACTOR_ROUTES=false` and call `twofactor.ReadAnswer` and `twofactor.PassChallenge`.
- Show the QR code, the setup key, and the recovery codes once, in the response to the request that created them, with `Reveal()`. Never log them, store them, put them in the session or a flash message, or send them by email. They refuse to marshal to JSON on purpose.
- Ask for the password with `auth.CurrentPassword` before `Enable`, `Disable`, and `RegenerateRecoveryCodes`. The package doesn't.
- A wrong code is a validation error on `code` or `recovery_code`, not one of the package's errors. Show it next to the field.
- Use `CACHE_STORE=database` or `redis` in production: the rate limit on answers lives in the cache. Keep `APP_KEY`, and list old keys in `APP_PREVIOUS_KEYS` when rotating it: the secrets are encrypted with it.
- In tests, generate codes from `setup.SetupKey().Reveal()` with `pquerna/otp`, call `client.Freeze()` first, and `client.Travel(30 * time.Second)` after `Confirm`, because every code works once and confirming uses one. The test client keeps the session between the login and the challenge.
