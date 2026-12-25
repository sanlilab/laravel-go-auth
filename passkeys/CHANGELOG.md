# Changelog

Notable changes to `passkeys`. Before 1.0, a minor release may break.

## 0.2.0 (2026-12-25)

- Requires Laravel Go 0.5.0. An application on an earlier version must upgrade the framework first; its upgrade guide lists the changes.
- Login throttling counts an IPv6 client by its `/64` network, as the framework's own limits now do, with `r.IPNetwork()`. IPv4 clients are still counted per address.

## 0.1.1 (2026-12-14)

- Requires `golang.org/x/net` 0.64.0, which fixes GO-2026-7051 and GO-2026-7052. The release is two days younger than the two-week cooldown, which security fixes skip. Build with Go 1.27.5 or later for the standard library fixes.

## 0.1.0 (2026-12-11)

The first release, ported from the Rust crate `laravel-passkeys` 0.3.

- `passkeys.New[U](users)` installs the package for the user type that `auth.Session` logs in. `users` finds a passkey's owner. A user type implements `passkeys.User` with `PasskeyType` and `PasskeyName`, and optionally `PasskeyDisplayName`.
- Six routes in the `web` group, named `passkeys.options`, `passkeys.store`, `passkeys.index`, `passkeys.destroy`, `passkeys.login.options`, and `passkeys.login`, served by handler methods an application may mount itself with `PASSKEYS_ROUTES=false`. `Config.ManageMiddleware` runs on the management routes after `auth.Authenticate`.
- `RegistrationOptionsFor`, `Register`, `List`, `Delete`, `LoginOptionsFor`, and `VerifyLogin` serve handlers of your own. `VerifyLogin` returns the owner without logging them in, for composing with `twofactor`.
- Registration asks for a discoverable credential with user verification, excludes the user's passkeys, and reuses one random user handle per user. Passkeys are verified with `go-webauthn` v0.18.2 against the relying party built from `APP_URL`, `PASSKEYS_ORIGIN`, `PASSKEYS_RP_ID`, and `PASSKEYS_RP_NAME`.
- Each ceremony is kept in the cache, claimed once with `cache.Add`, and expires after five minutes. The signature counter must rise for authenticators that keep one. Logins are rate limited per IP with `PASSKEYS_ATTEMPTS_PER_MINUTE` and `PASSKEYS_LOGIN_OPTIONS_PER_MINUTE`.
- Errors: `ErrNoCeremony`, `*RejectedError`, `ErrAlreadyRegistered`, and `ErrPasskeyNotFound`. The application doesn't start when the relying party can't work, such as an IP address as the host.
- The routes speak the JSON of the npm package `@sanlilab/laravel-passkeys`, the same browser helpers the Rust crate uses.
- Guides in `docs/` and an Agent Skill in `skills/passkeys/`.
