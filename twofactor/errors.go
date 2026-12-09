package twofactor

import (
	"net/http"

	"go.laravel.com/web"
)

// The errors the package's functions and middleware return. A wrong code
// isn't one of them: it fails validation on the code or recovery_code field,
// so forms show the message next to the field.
var (
	// ErrAlreadyEnabled is a 409 from Enable or Confirm for a user who has
	// already confirmed two-factor authentication. Disable it first to
	// start over.
	ErrAlreadyEnabled error = &web.Error{Status: http.StatusConflict, Message: "Two-factor authentication is already enabled."}

	// ErrNotEnabled is a 409 from Confirm without an unconfirmed secret,
	// from RegenerateRecoveryCodes without any secret, and from a challenge
	// for a user who turned two-factor authentication off after it started.
	ErrNotEnabled error = &web.Error{Status: http.StatusConflict, Message: "Two-factor authentication is not enabled."}

	// ErrRequired is the 403 that Required returns to a user without
	// two-factor authentication.
	ErrRequired error = &web.Error{Status: http.StatusForbidden, Message: "Two-factor authentication is required."}

	// ErrNoPendingLogin is a 401 from an answer to the challenge without a
	// pending login in the session, or for a user that Users no longer finds.
	ErrNoPendingLogin error = &web.Error{Status: http.StatusUnauthorized, Message: "There is no pending two-factor login."}

	// ErrInvalidAccountName is a 422 from Enable for a user whose
	// TwoFactorAccount contains ":", which the otpauth:// URL can't hold.
	ErrInvalidAccountName error = &web.Error{Status: http.StatusUnprocessableEntity, Message: "The two-factor account name contains \":\"."}
)

const (
	invalidCode         = "The provided two-factor authentication code was invalid."
	invalidRecoveryCode = "The provided two-factor recovery code was invalid."
)
