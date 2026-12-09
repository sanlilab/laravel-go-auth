package passkeys

import (
	"net/http"

	"go.laravel.com/web"
)

var (
	// ErrNoCeremony is a 422 for an answer without a ceremony waiting for
	// this session and user: the options were never requested, were already
	// used, expired, or were requested by another user. Ask for new options.
	ErrNoCeremony error = &web.Error{Status: http.StatusUnprocessableEntity, Message: "There is no passkey ceremony in progress."}

	// ErrAlreadyRegistered is a 409 for a credential that's already stored,
	// for this user or another.
	ErrAlreadyRegistered error = &web.Error{Status: http.StatusConflict, Message: "The passkey is already registered."}

	// ErrPasskeyNotFound is the 404 that Delete returns for a key that isn't
	// one of the user's passkeys.
	ErrPasskeyNotFound error = &web.Error{Status: http.StatusNotFound}
)

// RejectedError is a 422 for a passkey that didn't verify: a wrong signature,
// challenge, or origin, no user verification, an unknown passkey, an owner
// that Users doesn't find, or a signature counter that didn't rise. Its
// message doesn't say which; Reason does, for your logs.
type RejectedError struct {
	// Reason is why the passkey was rejected, or nil when it was unknown or
	// had no owner.
	Reason error
}

func (*RejectedError) Error() string { return "The passkey could not be verified." }

// StatusCode returns 422.
func (*RejectedError) StatusCode() int { return http.StatusUnprocessableEntity }

// Unwrap returns Reason.
func (e *RejectedError) Unwrap() error { return e.Reason }
