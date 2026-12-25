# Changelog

Notable changes to `apitokens`. Before 1.0, a minor release may break.

## 0.2.0 (2026-12-25)

- Requires Laravel Go 0.5.0. An application on an earlier version must upgrade the framework first; its upgrade guide lists the changes.

## 0.1.1 (2026-12-14)

- Requires `golang.org/x/net` 0.64.0, which fixes GO-2026-7051 and GO-2026-7052. The release is two days younger than the two-week cooldown, which security fixes skip. Build with Go 1.27.5 or later for the standard library fixes.

## 0.1.0 (2026-12-11)

The first release, ported from the Rust crate `laravel-api-tokens` 0.2.

- `apitokens.Create(ctx, user, name, abilities, options...)` stores a token and returns its plain text once, with `ExpiresIn`, `ExpiresAt`, and `NeverExpires`. `TokensOf`, `RevokeToken`, and `RevokeTokens` list and revoke a user's tokens. `RevokeToken` returns `ErrTokenNotFound`, a `404`, for a key that isn't one of the user's tokens. Each user type names itself with a `TokenableType` method.
- A token reads `{prefix}{id}|{secret}`. The database keeps only the SHA-256 hash of its 40-character secret, compared in constant time. `PlainTextToken` prints as `PlainTextToken([redacted])`, stays out of slog records, and refuses to marshal to JSON.
- `apitokens.Authenticate[U](users)` wraps `auth.Via`. It accepts only unexpired tokens of its own user type whose owner `users.Find` returns, records `last_used_at` without touching `updated_at`, and makes the token available to `Current`.
- The `All` and `Any` middleware answer `401` with `ErrNoToken` to a request without a token, a session-authenticated one included, and `403` with `*MissingAbilityError` to a token without the abilities. Both take at least one ability.
- `apitokens.New()` reads `API_TOKENS_EXPIRATION` and `API_TOKENS_PREFIX`, and registers the `personal_access_tokens` migration and the `apitokens:prune-expired --hours=24` command. The application doesn't start when `API_TOKENS_EXPIRATION` is negative or more minutes than a `time.Duration` holds.
- Guides in `docs/` and an Agent Skill in `skills/apitokens/`.
