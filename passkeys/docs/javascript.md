# The Browser Side

- [Introduction](#introduction)
- [The wire format](#the-wire-format)
- [With the browser's own methods](#with-the-browsers-own-methods)
    - [Browser support](#browser-support)
- [Autofill](#autofill)
- [CSRF protection](#csrf-protection)
- [The browser helper](#the-browser-helper)
    - [Registering a passkey](#registering-a-passkey)
    - [Logging in](#logging-in)
    - [Options](#options)
    - [Errors](#errors)

<a name="introduction"></a>
## Introduction

The package needs no particular client. Its routes speak WebAuthn's own JSON serialization, so the browser side may be:

- The browser's own methods, `PublicKeyCredential.parseCreationOptionsFromJSON`, `PublicKeyCredential.parseRequestOptionsFromJSON`, and `credential.toJSON()`, with a few lines of `fetch`.
- The package's browser helper, served at `/vendor/passkeys/passkeys.js`, which also works in browsers without those methods.
- Any other WebAuthn client that follows the JSON serialization, such as a native app's platform API or another browser library.

The paths below are the package's defaults. In a view, link to the routes by name, such as `{{route "passkeys.login"}}`, so a moved path follows.

<a name="the-wire-format"></a>
## The wire format

Every request sends the session cookie, because the ceremony's ID lives in the session. Send `Accept: application/json`, so errors come back as JSON.

| Step | Route | Request body | Answer |
| --- | --- | --- | --- |
| Start registering | `POST /user/passkeys/options` | none | `200`, `{ "publicKey": PublicKeyCredentialCreationOptionsJSON }` |
| Finish registering | `POST /user/passkeys` | `{ "name": "MacBook", "credential": RegistrationResponseJSON }`, `name` optional | `201`, `{ "id", "name", "created_at", "last_used_at" }` |
| List | `GET /user/passkeys` | none | `200`, a list of the above |
| Delete | `DELETE /user/passkeys/{passkey}` | none | `204` |
| Start a login | `POST /login/passkey/options` | none | `200`, `{ "publicKey": PublicKeyCredentialRequestOptionsJSON, "mediation": "conditional" }` |
| Finish a login | `POST /login/passkey` | `{ "credential": AuthenticationResponseJSON, "remember": false }`, `remember` optional | `200`, `{ "two_factor": false }` |

- Binary fields, such as the challenge, user and credential IDs, and signatures, are unpadded base64url strings both ways.
- The options are WebAuthn's JSON dictionaries, which [Registering Passkeys](registering.md#the-registration-options) and [Logging In](login.md#the-login-options) show in full.
- The credentials are what `PublicKeyCredential.toJSON()` returns, as [Registering Passkeys](registering.md#the-new-credential) and [Logging In](login.md#the-passkeys-answer) show.

Errors come back with the framework's JSON error body, `{ "message": "..." }`, plus `errors` for a validation error:

| Status | When |
| --- | --- |
| `401` | A guest called a route that manages passkeys |
| `404` | The passkey to delete isn't one of the user's |
| `409` | `passkeys.ErrAlreadyRegistered`: the credential is already stored |
| `419` | The CSRF token is missing or wrong |
| `422` | A validation error on `name` or `credential`, `passkeys.ErrNoCeremony` (ask for new options), or a `*passkeys.RejectedError` (the passkey didn't verify) |
| `429` | The client has used up a [rate limit](security.md#rate-limits). The response has a `Retry-After` header |
| `500` | The database failed |

An answer that fails to verify still uses its ceremony up, so a client asks for new options before each attempt.

<a name="with-the-browsers-own-methods"></a>
## With the browser's own methods

Browsers that implement WebAuthn's JSON methods need no library. `parseCreationOptionsFromJSON` and `parseRequestOptionsFromJSON` turn the server's options into what `navigator.credentials` takes, and `toJSON()` turns the browser's answer into what the server takes:

```ts
/** Posts JSON with the session cookie and the CSRF token, and returns the JSON answer. */
async function post(url: string, body?: unknown) {
  const token = document.cookie.match(/(?:^|; )XSRF-TOKEN=([^;]*)/)?.[1];
  const response = await fetch(url, {
    method: "POST",
    credentials: "same-origin",
    headers: {
      Accept: "application/json",
      "Content-Type": "application/json",
      ...(token ? { "X-XSRF-TOKEN": decodeURIComponent(token) } : {}),
    },
    body: body === undefined ? null : JSON.stringify(body),
  });
  if (!response.ok) {
    throw new Error((await response.json()).message ?? response.statusText);
  }

  return response.json();
}

// On the settings page, for a logged-in user...
const creation = await post("/user/passkeys/options");
const created = (await navigator.credentials.create({
  publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(creation.publicKey),
})) as PublicKeyCredential;
await post("/user/passkeys", { name: "MacBook", credential: created.toJSON() });

// On the login page...
const request = await post("/login/passkey/options");
const signed = (await navigator.credentials.get({
  publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(request.publicKey),
})) as PublicKeyCredential;
const { two_factor } = await post("/login/passkey", { credential: signed.toJSON(), remember: true });
window.location.assign(two_factor ? "/two-factor-challenge" : "/dashboard");
```

Where the browser goes after a login is the page's choice, because only your application knows its pages. `two_factor` is `true` only when your own login handler started a [two-factor challenge](two-factor.md).

When the user cancels the browser's dialog, or it times out, `navigator.credentials` throws a `DOMException` named `NotAllowedError`. Registering on an authenticator that already holds one of the user's passkeys throws `InvalidStateError`.

<a name="browser-support"></a>
### Browser support

The three JSON methods shipped in Chrome and Edge 129, Firefox 119, and Safari 18.4, and are Baseline since March 2025. Older browsers have WebAuthn but not these methods. Check before you rely on them:

```ts
const hasJsonMethods =
  typeof PublicKeyCredential !== "undefined" &&
  typeof PublicKeyCredential.parseCreationOptionsFromJSON === "function";
```

Where they're missing, decode and encode the base64url fields yourself, or use a library that does, such as [the browser helper](#the-browser-helper). A password manager extension that answers in the browser's place may also return a credential without `toJSON()`, so a page that must work everywhere is safer with a library.

<a name="autofill"></a>
## Autofill

Browsers that support conditional mediation can offer passkeys in the autofill of the username field, without a button. Give the field `autocomplete="username webauthn"`:

```html
<input type="email" name="email" autocomplete="username webauthn">
```

Then start a login with `mediation: "conditional"` when the page loads, once `PublicKeyCredential.isConditionalMediationAvailable()` resolves to `true`. The call waits until the user picks a passkey from the autofill. Pass an `AbortSignal` and abort it when the user logs in with their password instead. The login options last five minutes on the server, so start a new autofill request after an error.

<a name="csrf-protection"></a>
## CSRF protection

The package's routes are in the `web` group, so the framework's CSRF protection covers them, as it does every other form. A client sends the token as the framework's `csrf.md` guide describes: the `XSRF-TOKEN` cookie's value in an `X-XSRF-TOKEN` header, as the example above does, or the content of a `<meta name="csrf-token" content="{{csrfToken}}">` tag in an `X-CSRF-TOKEN` header. A request without it fails with `419`.

<a name="the-browser-helper"></a>
## The browser helper

The package serves a browser helper at `/vendor/passkeys/passkeys.js`, with its TypeScript types at `/vendor/passkeys/passkeys.d.ts`. It's the build of the `@sanlilab/laravel-passkeys` npm package 0.2.0, which speaks the same JSON. It asks your routes for options, runs the ceremony, and posts the answer back, encoding and decoding the base64url fields itself, so it works in browsers without the JSON methods. It has no dependencies.

Import it as an ES module from a view, through the framework's `vendorAsset` function, which adds a hash for cache busting:

```html
<script type="module">
  import { loginWithPasskey } from "{{vendorAsset "passkeys" "passkeys.js"}}";
  // ...
</script>
```

With a bundler, such as Vite, install the npm package instead:

```shell
npm install @sanlilab/laravel-passkeys
```

An application may override the served file by placing its own in `public/vendor/passkeys/`.

<a name="registering-a-passkey"></a>
### Registering a passkey

On the settings page, for a logged-in user, call `registerPasskey` with the URLs of the two registration routes and the name the user chose. It resolves to the stored passkey:

```ts
const passkey = await registerPasskey({
  optionsUrl: "/user/passkeys/options",
  url: "/user/passkeys",
  name: "MacBook",
});
// { id: 7, name: "MacBook", created_at: "...", last_used_at: null }
```

Without a name, the server names the passkey `Passkey`.

<a name="logging-in"></a>
### Logging in

On the login page, call `loginWithPasskey` with the URLs of the two login routes, such as from a "Log in with a passkey" button. It opens the browser's passkey dialog, and resolves to the server's answer:

```ts
const { two_factor } = await loginWithPasskey({
  optionsUrl: "/login/passkey/options",
  url: "/login/passkey",
  remember: true,
});
window.location.assign(two_factor ? "/two-factor-challenge" : "/dashboard");
```

`browserSupportsPasskeys()` returns whether the browser has WebAuthn at all. Hide the passkey button when it's `false`.

For autofill, start a login with `autofill: true` when the page loads, and abort it with a `signal` when the user logs in with their password instead:

```ts
const controller = new AbortController();

if (await browserSupportsAutofill()) {
  loginWithPasskey({
    optionsUrl: "/login/passkey/options",
    url: "/login/passkey",
    autofill: true,
    signal: controller.signal,
  })
    .then(({ two_factor }) => window.location.assign(two_factor ? "/two-factor-challenge" : "/dashboard"))
    .catch((error) => {
      if (error.name !== "AbortError") throw error;
    });
}

document.querySelector("form")?.addEventListener("submit", () => controller.abort());
```

<a name="options"></a>
### Options

| Option | Helper | Type | Means |
| --- | --- | --- | --- |
| `optionsUrl` | both, required | `string` | The URL of the route that answers with options |
| `url` | both, required | `string` | The URL of the route that takes the passkey |
| `name` | `registerPasskey` | `string` | What the user calls the passkey |
| `remember` | `loginWithPasskey` | `boolean` | Give the user the "remember me" cookie. `false` by default |
| `autofill` | `loginWithPasskey` | `boolean` | Offer passkeys in the autofill instead of a dialog. `false` by default |
| `signal` | `loginWithPasskey` | `AbortSignal` | Cancels the ceremony, such as a pending autofill request |
| `headers` | both | `Record<string, string>` | Extra headers for every request |

Leaving out `optionsUrl` or `url` throws a `TypeError` that names the missing URL. Requests are `POST`s with `credentials: "same-origin"` and `Accept: application/json`. They send the CSRF token on their own, from the `XSRF-TOKEN` cookie or the `<meta name="csrf-token">` tag. Headers you pass in `headers` go last, so they replace a header of the same name.

<a name="errors"></a>
### Errors

The helpers reject in two ways:

- When the server refuses a request, they throw a `PasskeyError` with the server's message and the HTTP `status`, such as `422` for a passkey that didn't verify or `429` for too many attempts. They also throw a `PasskeyError`, without a `status`, when the browser returns no passkey.
- When the browser ends the ceremony itself, they throw the browser's own `DOMException`: usually `NotAllowedError` when the user cancels the dialog or it times out, `AbortError` when your `signal` aborts it, and `InvalidStateError` when the user tries to register a second passkey on an authenticator that already holds one of theirs.
