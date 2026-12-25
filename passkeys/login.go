package passkeys

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"go.laravel.com/rate"
	"go.laravel.com/web"
)

// LoginOptions are the options the browser passes to
// navigator.credentials.get to log in with a passkey, from
// [LoginOptionsFor]. They marshal to WebAuthn's CredentialRequestOptions as
// JSON: {"publicKey": {...}, "mediation": "conditional"}, with binary fields
// in unpadded base64url.
type LoginOptions struct {
	assertion *protocol.CredentialAssertion
}

// MarshalJSON returns the options as WebAuthn's JSON.
func (o LoginOptions) MarshalJSON() ([]byte, error) {
	return json.Marshal(o.assertion)
}

// LoginCredential is a passkey's answer to a login, for [VerifyLogin]: the
// JSON object that toJSON() returns for the PublicKeyCredential from
// navigator.credentials.get. Use it as a field of your input struct, and
// r.Bind and r.Validate read it from a JSON body with your other fields.
// VerifyLogin checks that it's WebAuthn's JSON.
type LoginCredential map[string]any

// LoginResponse is the answer to a passkey login, from which the browser picks
// where to go next. The package's login route answers {"two_factor": false}.
// A login handler of your own that starts a two-factor challenge answers
// {"two_factor": true}, so the browser shows the challenge page.
type LoginResponse struct {
	// TwoFactor is whether the passkey verified but the user still owes a
	// two-factor code, so nobody is logged in yet.
	TwoFactor bool `json:"two_factor"`
}

// LoginOptionsFor starts a login with any of the passkeys of users of type U,
// and returns the options to send to the browser. The ceremony waits five
// minutes for [VerifyLogin], for this session. Asking again replaces the
// session's earlier login.
//
// Each call counts against the client's PASSKEYS_LOGIN_OPTIONS_PER_MINUTE, by
// its IPv4 address or IPv6 /64 network, before anything is stored. Over the
// limit, it returns the framework's *rate.TooManyAttemptsError, a 429.
func LoginOptionsFor[U User](r *web.Request) (*LoginOptions, error) {
	p := From[U](r)
	limit := rate.PerMinute(p.cfg.LoginOptionsPerMinute)
	if _, err := rate.Attempt(r, "passkeys:login-options:"+r.IPNetwork(), limit); err != nil {
		return nil, err
	}

	assertion, session, err := p.webauthn.BeginDiscoverableMediatedLogin(
		protocol.MediationConditional,
		webauthn.WithUserVerification(protocol.VerificationRequired),
	)
	if err != nil {
		return nil, fmt.Errorf("passkeys: building the login options: %w", err)
	}
	if err := startCeremony(r, authenticationSlot, session); err != nil {
		return nil, err
	}

	return &LoginOptions{assertion: assertion}, nil
}

// VerifyLogin verifies a passkey's answer to the session's login, and returns
// its owner without logging them in. Log them in with auth.Login, start a
// two-factor challenge, or refuse them: what follows is your handler's.
//
// A credential that isn't WebAuthn's JSON fails validation, and isn't
// counted. Every other call counts against the client's
// PASSKEYS_ATTEMPTS_PER_MINUTE, by its IPv4 address or IPv6 /64 network,
// before anything else is checked, and a verified passkey starts the count
// over. Over the limit, it returns the framework's *rate.TooManyAttemptsError,
// a 429. Any other answer uses the ceremony up, and fails with [ErrNoCeremony]
// when the session has no login, and with a [*RejectedError] when the passkey
// doesn't verify, belongs to another user type or user handle, its owner isn't
// found, or its signature counter didn't rise.
func VerifyLogin[U User](r *web.Request, credential LoginCredential) (*U, error) {
	raw, err := json.Marshal(credential)
	if err != nil || credential == nil {
		return nil, invalidCredential()
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(raw)
	if err != nil {
		return nil, invalidCredential()
	}

	p := From[U](r)
	attempts := "passkeys:login:" + r.IPNetwork()
	if _, err := rate.Attempt(r, attempts, rate.PerMinute(p.cfg.AttemptsPerMinute)); err != nil {
		return nil, err
	}
	session, err := finishCeremony[webauthn.SessionData](r, r.Session(), authenticationSlot)
	if err != nil {
		return nil, err
	}

	var (
		stored    *storedPasskey
		user      *U
		lookupErr error
	)
	identify := func(rawID, userHandle []byte) (webauthn.User, error) {
		stored, lookupErr = findCredential(r, rawID)
		if lookupErr != nil || stored == nil || !belongsTo[U](*stored, userHandle) {
			return nil, errUnknownPasskey
		}
		user, lookupErr = p.users.Find(r, stored.AuthenticatableID)
		if lookupErr != nil || user == nil {
			return nil, errUnknownPasskey
		}
		handle, _ := uuid.Parse(stored.UserHandle)

		return owner{handle: handle[:], credentials: []webauthn.Credential{stored.Credential.V}}, nil
	}

	verified, err := p.webauthn.ValidateDiscoverableLogin(identify, session, parsed)
	switch {
	case lookupErr != nil:
		return nil, lookupErr
	case errors.Is(err, errUnknownPasskey):
		return nil, &RejectedError{}
	case err != nil:
		return nil, &RejectedError{Reason: err}
	}
	if err := stored.recordUse(r, verified.Authenticator.SignCount); err != nil {
		return nil, err
	}
	if err := rate.Clear(r, attempts); err != nil {
		return nil, err
	}

	return user, nil
}

// errUnknownPasskey stands for a passkey that isn't registered for a user of
// the type, or whose owner isn't found. The login fails without saying which.
var errUnknownPasskey = errors.New("passkeys: the passkey isn't registered, or its owner isn't found")
