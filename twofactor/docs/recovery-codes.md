# Recovery Codes

- [Introduction](#introduction)
- [What a recovery code looks like](#what-a-recovery-code-looks-like)
- [What is stored](#what-is-stored)
- [Logging in with a recovery code](#logging-in-with-a-recovery-code)
- [Counting the codes left](#counting-the-codes-left)
- [Regenerating the codes](#regenerating-the-codes)

<a name="introduction"></a>
## Introduction

A recovery code logs a user in once, in place of a code from their authenticator app, when they've lost the phone the app was on. Each user gets `TWO_FACTOR_RECOVERY_CODES` of them, `8` by default, when they [start the setup](enabling.md#starting-the-setup), and a fresh set whenever they regenerate them.

The user sees their codes once, in the response that created them. Tell them to save the codes somewhere other than the phone, such as a password manager or a printout.

<a name="what-a-recovery-code-looks-like"></a>
## What a recovery code looks like

A code is two groups of 10 random letters and digits joined by a dash, such as `aB3dE5gH7j-K9mN1pQ3rS`, from `crypto/rand` through the framework's `str.Random`. Codes are case-sensitive. Spaces around a code are ignored, so a code pasted with a line break still works.

`twofactor.RecoveryCode` holds one code. Read it with `Reveal()`. Formatting it prints `RecoveryCode([redacted])`, and it refuses to marshal to JSON.

<a name="what-is-stored"></a>
## What is stored

The `two_factor_recovery_codes` table stores the SHA-256 hash of each code, never the code itself, with `used_at` empty until the code is used. A copy of the database reveals no code. The table can't give a code back either, so a user who lost theirs regenerates them.

The codes belong to the user's credential. Turning two-factor authentication off deletes them, and so does starting the setup over before confirming.

<a name="logging-in-with-a-recovery-code"></a>
## Logging in with a recovery code

The challenge page posts the code in the `recovery_code` field instead of `code`, as [The Login Challenge](challenge.md#reading-the-answer) describes. The package hashes the code and compares the hash with every one of the user's unused codes in constant time. A match marks that code used and logs the user in.

Each code works once, even when several requests send it at the same moment: marking it used is a single conditional update, and only one request's update succeeds. A used code, or a code of another user, fails validation on `recovery_code`. A wrong recovery code takes an [attempt](configuration.md#rate-limits) like a wrong code does, from the same count.

Logging in with a recovery code doesn't change anything else: the authenticator app keeps working, and two-factor authentication stays on. Suggest that the user regenerates their codes, or sets up their app again, once they're back in.

<a name="counting-the-codes-left"></a>
## Counting the codes left

`twofactor.RemainingRecoveryCodes(ctx, user)` returns how many of the user's codes are still unused, or `0` for a user who never started the setup or has turned it off. Show a warning when it runs low, so the user regenerates their codes before they run out.

<a name="regenerating-the-codes"></a>
## Regenerating the codes

`twofactor.RegenerateRecoveryCodes(ctx, user)` replaces all of the user's codes with new ones, used or not, and returns the new codes. Ask for the password first, as for [turning it off](enabling.md#turning-it-off):

```go
func Regenerate(r *web.Request) *web.Response {
	if _, err := r.Validate[PasswordCheck](); err != nil {
		return web.Fail(err)
	}

	codes, err := twofactor.RegenerateRecoveryCodes(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}

	revealed := make([]string, len(codes))
	for i, code := range codes {
		revealed[i] = code.Reveal()
	}

	return web.JSON(revealed)
}
```

The old codes stop working at once. The new ones replace them in one transaction, so a request that fails halfway leaves the user with the codes they last saw. The codes can't be read again, so show them in the response.

`RegenerateRecoveryCodes` returns `twofactor.ErrNotEnabled` (`409`) for a user without a secret, one who never started the setup or has turned it off. A user who started but hasn't confirmed gets new codes for the pending setup.
