/**
 * Browser helpers for `laravel-passkeys`, the Rust crate. Optional: any WebAuthn client that speaks
 * the crate's JSON works with it.
 *
 * Each helper asks your server for options, runs the browser's WebAuthn ceremony, and posts the
 * result back, converting between WebAuthn's binary fields and the base64url JSON the server
 * speaks. The crate provides no routes, so every helper takes the URLs of your own routes.
 */
/** Options shared by every helper. */
export interface PasskeyRequestOptions {
    /** Extra headers for every request, such as a CSRF token your app sends its own way. */
    headers?: Record<string, string>;
}
/** What {@link registerPasskey} takes. */
export interface RegisterOptions extends PasskeyRequestOptions {
    /** The URL of your route that answers with registration options, such as `handlers::options`. */
    optionsUrl: string;
    /** The URL of your route that stores the new passkey, such as `handlers::store`. */
    url: string;
    /** What the user calls the passkey. The server names it `Passkey` when it's left out. */
    name?: string;
}
/** What {@link loginWithPasskey} takes. */
export interface LoginOptions extends PasskeyRequestOptions {
    /** The URL of your route that answers with login options, such as `handlers::login_options`. */
    optionsUrl: string;
    /** The URL of your route that verifies the passkey, such as `handlers::login`. */
    url: string;
    /** Remember the user with a cookie after they log in. Defaults to `false`. */
    remember?: boolean;
    /**
     * Offer passkeys in the browser's autofill instead of a dialog. The page needs an input with
     * `autocomplete="username webauthn"`. Defaults to `false`.
     */
    autofill?: boolean;
    /** Cancels a pending ceremony, such as an autofill request when the user picks a password. */
    signal?: AbortSignal;
}
/** A passkey the server stored, as `handlers::store` answers. */
export interface RegisteredPasskey {
    id: number;
    name: string;
    created_at: string;
    last_used_at: string | null;
}
/** The answer to a passkey login, as `handlers::login` answers. */
export interface LoginResponse {
    /** Whether the passkey verified but the user still owes a two-factor code, so nobody is logged in yet. */
    two_factor: boolean;
}
/**
 * The server refused a passkey request, or the browser returned no passkey. When the browser ends
 * the ceremony itself, such as when the user cancels it, the helpers throw its `DOMException`.
 */
export declare class PasskeyError extends Error {
    /** The HTTP status, when the server refused. */
    readonly status?: number | undefined;
    constructor(message: string, 
    /** The HTTP status, when the server refused. */
    status?: number | undefined);
}
/** Whether this browser can use passkeys at all. */
export declare function browserSupportsPasskeys(): boolean;
/** Whether this browser can offer passkeys in its autofill, for `loginWithPasskey({ autofill: true })`. */
export declare function browserSupportsAutofill(): Promise<boolean>;
/**
 * Registers a passkey for the logged-in user, and returns it as the server stored it.
 *
 * ```ts
 * const passkey = await registerPasskey({
 *   optionsUrl: "/user/passkeys/options",
 *   url: "/user/passkeys",
 *   name: "MacBook",
 * });
 * ```
 */
export declare function registerPasskey(options: RegisterOptions): Promise<RegisteredPasskey>;
/**
 * Logs in with any passkey the user has for this site, and returns the server's answer. Where to go
 * next is yours to pick, since only your application knows its URLs.
 *
 * ```ts
 * const { two_factor } = await loginWithPasskey({
 *   optionsUrl: "/login/passkey/options",
 *   url: "/login/passkey",
 *   remember: true,
 * });
 * window.location.assign(two_factor ? "/two-factor-challenge" : "/dashboard");
 * ```
 */
export declare function loginWithPasskey(options: LoginOptions): Promise<LoginResponse>;
