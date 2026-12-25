# Changelog

Notable changes to `twofactor`. Before 1.0, a minor release may break.

## 0.2.0 (2026-12-25)

- Requires Laravel Go 0.5.0. An application on an earlier version must upgrade the framework first; its upgrade guide lists the changes.

## 0.1.1 (2026-12-14)

- Requires `golang.org/x/net` 0.64.0, which fixes GO-2026-7051 and GO-2026-7052. The release is two days younger than the two-week cooldown, which security fixes skip. Build with Go 1.27.5 or later for the standard library fixes.

## 0.1.0 (2026-12-11)

The first release, ported from the Rust crate `laravel-two-factor` 0.3.

- `twofactor.New[U](users)` installs the package for the user type that `auth.Session` logs in. `users` finds the user whose login waits for a code. A user type implements `twofactor.User` with `TwoFactorType` and `TwoFactorAccount`.
- `Enable`, `Confirm`, `Disable`, and `IsEnabled` turn two-factor authentication on and off. `Enable` returns a `*Setup` with an SVG QR code, the setup key, and the recovery codes. The secret is encrypted with `APP_KEY`, and recovery codes are stored as SHA-256 hashes.
- `Challenge` starts the second step of a login under a new session ID. The package registers `POST /two-factor-challenge` as `twofactor.login`, throttled per client, which redirects to the intended page or `TWO_FACTOR_REDIRECT`, and answers JSON with `204`. `ReadAnswer` and `PassChallenge` serve a handler of your own.
- Every code works once, by its time step, and every recovery code once, even under concurrent requests. Wrong answers fail validation on `code` or `recovery_code`, and are rate limited per user with `rate.Attempt` before the code is checked.
- `RegenerateRecoveryCodes` and `RemainingRecoveryCodes` manage recovery codes. `Required[U]` lets only users with two-factor authentication through, or redirects browsers to `RedirectTo`.
- `SetupKey`, `RecoveryCode`, `Setup`, and `Answer` print `[redacted]` with fmt and slog, and the secrets refuse to marshal to JSON.
- Settings: `TWO_FACTOR_ISSUER`, `TWO_FACTOR_RECOVERY_CODES`, `TWO_FACTOR_WINDOW`, `TWO_FACTOR_ATTEMPTS_PER_MINUTE`, `TWO_FACTOR_REDIRECT`, `TWO_FACTOR_ROUTES`, and `TWO_FACTOR_PATH`. The application doesn't start when one can't work, such as an issuer with `:` or zero attempts per minute.
- Guides in `docs/` and an Agent Skill in `skills/twofactor/`.
