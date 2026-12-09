# Registering Passkeys

- [Introduction](#introduction)
- [The registration options](#the-registration-options)
- [The new credential](#the-new-credential)
    - [The name](#the-name)
    - [What is stored](#what-is-stored)
- [Errors](#errors)
- [Registering from your own handlers](#registering-from-your-own-handlers)
- [Asking for the password first](#asking-for-the-password-first)

<a name="introduction"></a>
## Introduction

A logged-in user registers a passkey in three steps:

1. The browser asks `POST /user/passkeys/options` for options, and the server answers with the options for a new passkey, including a random challenge.
2. The browser passes the options to `navigator.credentials.create`. The authenticator asks the user for their fingerprint, face, or PIN, creates a key pair, and signs the challenge.
3. The browser posts the new credential to `POST /user/passkeys`, and the server verifies it and stores the public key.

The server's two steps are the functions `passkeys.RegistrationOptionsFor` and `passkeys.Register`, which the package's routes serve. [The Browser Side](javascript.md) shows the browser's step.

<a name="the-registration-options"></a>
## The registration options

`POST /user/passkeys/options` takes no body, and answers `200` with WebAuthn's `CredentialCreationOptions` as JSON: one `publicKey` member, a `PublicKeyCredentialCreationOptionsJSON`, with binary fields in unpadded base64url:

```json
{
  "publicKey": {
    "rp": { "name": "Acme", "id": "example.com" },
    "user": { "id": "39L4qpqRQIK-_cuLEGJ2YQ", "name": "taylor@example.com", "displayName": "Taylor" },
    "challenge": "8JQ2dMODoAEPnmqTIii56NuYBaEvHYic1hNrL96COjM",
    "pubKeyCredParams": [{ "type": "public-key", "alg": -7 }, { "type": "public-key", "alg": -257 }],
    "timeout": 300000,
    "excludeCredentials": [{ "type": "public-key", "id": "vPa5ihz-eFHsdJxFHiS9YyJDqgNSiOyLVYxFZht2vRk" }],
    "authenticatorSelection": { "residentKey": "required", "requireResidentKey": true, "userVerification": "required" },
    "attestation": "none"
  }
}
```

`pubKeyCredParams` lists every algorithm `go-webauthn` verifies, so the list is longer than above. Pass `publicKey` to `PublicKeyCredential.parseCreationOptionsFromJSON`, or decode its binary fields yourself, and hand the result to `navigator.credentials.create`.

The options ask for:

- A discoverable credential (`residentKey: "required"`), which the authenticator stores together with the user's handle. [Logging in](login.md) asks for no username, so the browser has to find the passkey on its own. A passkey the authenticator doesn't keep that way could never log in.
- User verification (`userVerification: "required"`): the authenticator must check the user's biometric or PIN, not only their presence.
- None of the user's existing passkeys, listed in `excludeCredentials`, so the browser refuses to register a second passkey on an authenticator that already holds one.
- A user handle, `user.id`. It's a random UUID, not the user's key, generated for the user's first passkey and reused for the others while any remain. It reveals nothing about the account.

The server keeps the state of the ceremony for five minutes, the browser's default timeout, for this session and this user only. Asking for options again replaces the session's earlier registration. [Security Notes](security.md#ceremonies) describes how.

<a name="the-new-credential"></a>
## The new credential

`POST /user/passkeys` takes `{ "name": "MacBook", "credential": { ... } }`, where `name` may be left out. `credential` is the `PublicKeyCredential` that `navigator.credentials.create` returned, as its `toJSON()` serializes it: a `RegistrationResponseJSON`, with binary fields in base64url:

```json
{
  "id": "vPa5ihz-eFHsdJxFHiS9YyJDqgNSiOyLVYxFZht2vRk",
  "rawId": "vPa5ihz-eFHsdJxFHiS9YyJDqgNSiOyLVYxFZht2vRk",
  "type": "public-key",
  "response": {
    "clientDataJSON": "...",
    "attestationObject": "...",
    "transports": ["internal", "hybrid"]
  },
  "authenticatorAttachment": "platform",
  "clientExtensionResults": { "credProps": { "rk": true } }
}
```

The server needs `id`, `rawId`, `type`, `response.clientDataJSON`, and `response.attestationObject`. The other members are optional, so any client that follows WebAuthn's JSON serialization works.

The route answers `201 Created` with the stored passkey:

```json
{ "id": 7, "name": "MacBook", "created_at": "2026-12-02T10:15:00Z", "last_used_at": null }
```

`Register` takes the ceremony's state out of the cache, checks that the same user asked for the options, and verifies the credential with `go-webauthn`: the challenge, the origin, the relying party ID, and user verification. It doesn't check an attestation of the authenticator's make. Then it stores the passkey.

<a name="the-name"></a>
### The name

`name` is what the user calls the passkey, such as the device it lives on, so they can tell their passkeys apart on the [settings page](managing.md). `Register` trims it, and names the passkey `Passkey` when it's empty. A name over 255 characters fails validation on the `name` field before the ceremony is touched, so the user can fix the name and send the same credential again.

<a name="what-is-stored"></a>
### What is stored

The `passkeys` table gets one row: the owner's type and key, the user handle, the name, the SHA-256 of the credential ID, and the credential as JSON. That JSON holds the public key and what the authenticator reported at registration. Nothing in it can sign a login: the private key never leaves the authenticator.

The credential ID is stored as its hash so that a unique index fits it on every database, and two users can never register the same credential.

<a name="errors"></a>
## Errors

| Status | Error | When |
| --- | --- | --- |
| `401` | `auth.ErrUnauthenticated` | A guest called the route |
| `422` | Validation error on `name` | The name is over 255 characters |
| `422` | Validation error on `credential` | The credential is missing or isn't WebAuthn's JSON. The ceremony stays open |
| `422` | `passkeys.ErrNoCeremony` | There's no registration waiting for this session and user: the options were never requested, already used, expired, or requested by another user. Ask for new options |
| `422` | `*passkeys.RejectedError` | The credential didn't verify, such as a wrong challenge or origin, or no user verification. Its `Reason` holds `go-webauthn`'s reason |
| `409` | `passkeys.ErrAlreadyRegistered` | The credential is already stored, for this user or another |

`RegistrationOptionsFor` fails with a `500` when `go-webauthn` can't build the options, or when the user's stored passkeys can't be read.

An answer that gets past the name and the credential's shape uses the ceremony up, even when it fails to verify, so the browser asks for new options before it tries again.

<a name="registering-from-your-own-handlers"></a>
## Registering from your own handlers

With `PASSKEYS_ROUTES=false`, a handler of your own calls the functions:

- `passkeys.RegistrationOptionsFor(r, user)` starts a registration for the user, and returns the `*RegistrationOptions` to send to the browser.
- `passkeys.Register(r, user, name, credential)` verifies the browser's answer against that registration, stores the passkey under `name`, and returns the `*RegisteredPasskey`.

`passkeys.RegistrationCredential` is the browser's answer. Declare it as a field of your input struct, and `r.Bind` or `r.Validate` reads it from the JSON body with your other fields:

```go
type NewPasskey struct {
	Name       string                          `json:"name"`
	Credential passkeys.RegistrationCredential `json:"credential"`
}

func (NewPasskey) Authorize(r *web.Request) error {
	return auth.Authenticated(r)
}

func (f *NewPasskey) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(100)))
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewPasskey]()
	if err != nil {
		return web.Fail(err)
	}

	passkey, err := passkeys.Register(r, models.CurrentUser(r), form.Name, form.Credential)
	if err != nil {
		return web.Fail(err)
	}
	// Notify the user that a passkey was added...

	return web.Created(passkey)
}
```

Everything on this page holds whichever handler calls the functions: the ceremony works once, belongs to one session and one user, and checks the name and the credential.

<a name="asking-for-the-password-first"></a>
## Asking for the password first

A passkey logs its owner in without a password, so registering one is as sensitive as changing the password. Someone at an unlocked computer, or with a stolen session, could add a passkey of their own and keep access after the session ends. Ask the user to confirm their password before the routes that manage passkeys, with a middleware in `Config.ManageMiddleware`, which runs after `auth.Authenticate`:

```go
// PasswordConfirmed lets the request through when the user confirmed their
// password in the last 15 minutes.
func PasswordConfirmed(r *web.Request, next web.Next) *web.Response {
	confirmedAt, ok := r.Session().Value[int64]("auth.password_confirmed_at")
	if !ok || date.Now(r).Unix()-confirmedAt > 15*60 {
		return web.Abort(http.StatusLocked)
	}

	return next(r)
}
```

```go
passkeys.New[models.User](models.Users{}, func(cfg *passkeys.Config) {
	cfg.ManageMiddleware = []web.Middleware{web.MiddlewareFunc(PasswordConfirmed)}
})
```

Your password confirmation page stores `auth.password_confirmed_at` after it checks the password with the `auth.CurrentPassword` rule.
