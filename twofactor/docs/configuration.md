# Configuration and Limits

- [Configuration](#configuration)
    - [Changing settings in code](#changing-settings-in-code)
- [Checks at startup](#checks-at-startup)
- [Codes and time](#codes-and-time)
- [Rate limits](#rate-limits)
- [What the package doesn't do](#what-the-package-doesnt-do)

<a name="configuration"></a>
## Configuration

The package reads these environment variables into `twofactor.Config` when the application starts:

| Variable | Field | Means | Default |
| --- | --- | --- | --- |
| `TWO_FACTOR_ISSUER` | `Issuer` | The name authenticator apps show above the account, such as your product's name. It can't contain `:` | `APP_NAME` |
| `TWO_FACTOR_RECOVERY_CODES` | `RecoveryCodes` | How many recovery codes a user gets, from 0 to 100 | `8` |
| `TWO_FACTOR_WINDOW` | `Window` | How many 30-second steps a code may be early or late, from 0 to 10 | `1` |
| `TWO_FACTOR_ATTEMPTS_PER_MINUTE` | `AttemptsPerMinute` | Answers one user may submit per minute, at the challenge and when confirming. A correct answer starts the count over | `5` |
| `TWO_FACTOR_REDIRECT` | `Redirect` | Where the [challenge route](challenge.md#the-challenge-route) sends a browser after the user passes, unless `auth.Authenticate` saved the page they asked for | `/` |
| `TWO_FACTOR_ROUTES` | `Routes` | Whether the package registers its challenge route | `true` |
| `TWO_FACTOR_PATH` | `Path` | The path of the challenge route | `/two-factor-challenge` |

The issuer only goes into the QR code, so changing it later relabels nothing in the apps that already scanned it, and their codes keep working. `TWO_FACTOR_RECOVERY_CODES` applies when codes are generated, so users keep the number of codes they already have until they regenerate them.

<a name="changing-settings-in-code"></a>
### Changing settings in code

`twofactor.New` takes functions that change the settings after the package reads them from the environment:

```go
Packages: []laravel.Package{
	twofactor.New[models.User](models.Users{}, func(cfg *twofactor.Config) {
		cfg.Issuer = "Acme"
		cfg.RecoveryCodes = 10
	}),
},
```

Read the settings the application started with from `twofactor.From[models.User](ctx).Config()`.

<a name="checks-at-startup"></a>
## Checks at startup

The package checks the settings when the application starts, so a setting that can't work stops a deployment instead of every login. The application refuses to start, with an error that names the variable, when:

- `TWO_FACTOR_ATTEMPTS_PER_MINUTE` is below `1`, which would throttle every answer, so no code could ever be checked.
- The issuer is empty, or contains `:`, which the `otpauth://` URL can't hold. That includes an `APP_NAME` with a colon, such as `Acme: Staging`, when `TWO_FACTOR_ISSUER` isn't set: set `TWO_FACTOR_ISSUER` to a name without one.
- `TWO_FACTOR_RECOVERY_CODES` is below 0 or above 100.
- `TWO_FACTOR_WINDOW` is below 0 or above 10. Ten steps either way is five minutes, past which a code is no longer much of a second factor.
- `TWO_FACTOR_PATH` doesn't start with `/` while the routes are on.
- A number variable isn't a whole number, or `TWO_FACTOR_ROUTES` isn't a boolean.

<a name="codes-and-time"></a>
## Codes and time

A code belongs to a 30-second step of Unix time. The package accepts the code of the current step, and of `TWO_FACTOR_WINDOW` steps before and after it, so a phone whose clock is a little off still works. With the default window of `1`, it accepts the previous, the current, and the next code. A window of `0` accepts only the current step, and each step you add gives an attacker more codes to guess. Spaces in a code are ignored, so `123 456` works. The package compares codes in constant time, and checks every step in the window whichever one matches.

Every code works once. The package records the step of each code it accepts, at the challenge and when confirming, and rejects any later code from that step or an earlier one. So a code that someone watched the user type can't be used again, and after a user confirms their app, the next login needs the code of a later step.

The package reads the time from `date.Now`, so a test's `Freeze` and `Travel` move it. The server's clock matters as much as the phone's: keep it synchronized with NTP.

<a name="rate-limits"></a>
## Rate limits

Every answer to the [login challenge](challenge.md) and every [confirmation](enabling.md#confirming-the-app) takes an attempt with the framework's `rate.Attempt` before the code is checked, so concurrent answers can't all slip in before any is counted. The limits are kept per user: one for the challenge and one for confirming, so a user who mistypes on the settings page doesn't lose challenge attempts.

The framework counts attempts with a token bucket. With the default of `5` per minute, a user can submit five wrong answers at once, and then one more every 12 seconds. Once the bucket is empty, an answer gets a `429 Too Many Requests` with a `Retry-After` header and a `*rate.TooManyAttemptsError`, before its code is checked. A correct answer empties the count. A body that fails [validation](challenge.md#reading-the-answer), such as one with neither field, takes no attempt.

Because the limit belongs to the user rather than the client, an attacker who knows a user's password can spend that user's challenge attempts, and the user's own answers stay throttled for as long as the attacker keeps sending wrong ones. Guessing stays slow either way: five codes at once and then one every 12 seconds, against a million possible codes. The password check in your login handler is what keeps attackers from reaching the challenge, so [throttle it](challenge.md#throttling-the-login-and-the-challenge) too.

The counters live in the default cache store. Use the `database` or `redis` store when the application runs on more than one server or process, as [Installation](installation.md#the-cache-store) explains.

<a name="what-the-package-doesnt-do"></a>
## What the package doesn't do

- It doesn't ask for the password before `Enable`, `Disable`, or `RegenerateRecoveryCodes`. Your handlers do, with the `auth.CurrentPassword` validation rule.
- It doesn't remember a trusted device. Every login of a user with two-factor authentication asks for a code.
- It doesn't send codes by email or SMS. Codes come only from the authenticator app or the recovery codes.
- It doesn't notify the user when two-factor authentication is turned on or off, or when a recovery code is used. Send those notifications from your handlers.
- It doesn't render the challenge page or the settings page. Those are your application's views.
