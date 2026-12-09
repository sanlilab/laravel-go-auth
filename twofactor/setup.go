package twofactor

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// Setup is what a user needs to finish turning on two-factor authentication,
// from [Enable]. Every part of it holds or is a secret, so show it only to
// the user, in the response to the request that called Enable. Formatting it
// prints how many recovery codes it holds and nothing secret.
type Setup struct {
	qrCode        string
	key           SetupKey
	recoveryCodes []RecoveryCode
}

// QRCodeSVG returns an SVG QR code that authenticator apps scan, 192 by 192
// pixels, black on white. It encodes the otpauth:// URL with the secret, so
// show it only to the user.
func (s *Setup) QRCodeSVG() string { return s.qrCode }

// SetupKey returns the secret in base32, for typing into an authenticator app
// by hand.
func (s *Setup) SetupKey() SetupKey { return s.key }

// RecoveryCodes returns the new recovery codes. Show them once: only their
// hashes are stored.
func (s *Setup) RecoveryCodes() []RecoveryCode { return slices.Clone(s.recoveryCodes) }

func (s *Setup) String() string {
	return fmt.Sprintf("Setup{QRCode: [redacted], SetupKey: [redacted], RecoveryCodes: %d}", len(s.recoveryCodes))
}

// Format prints [Setup.String] for every verb.
func (s *Setup) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(s.String())) }

// Enable starts turning on two-factor authentication for user. It stores a new
// encrypted secret and fresh recovery codes, and returns the QR code to scan.
// Two-factor authentication isn't on until the user proves their app works
// with [Confirm]. Calling Enable again before confirming starts over with a
// new secret.
//
// It returns [ErrAlreadyEnabled] when the user has already confirmed, and
// [ErrInvalidAccountName] when their TwoFactorAccount contains ":".
func Enable[U User](ctx context.Context, user *U) (*Setup, error) {
	cfg := From[U](ctx).cfg
	account := (*user).TwoFactorAccount()
	if strings.Contains(account, ":") {
		return nil, ErrInvalidAccountName
	}
	key, err := newKey(cfg.Issuer, account)
	if err != nil {
		return nil, fmt.Errorf("twofactor: making the secret: %w", err)
	}
	qrCode, err := qrSVG(key.URL())
	if err != nil {
		return nil, fmt.Errorf("twofactor: drawing the QR code: %w", err)
	}

	var codes []RecoveryCode
	err = db.Transaction(ctx, func(ctx context.Context) error {
		created, err := start(ctx, user, key.Secret())
		if err != nil {
			return err
		}
		codes, err = created.replaceRecoveryCodes(ctx, cfg.RecoveryCodes)

		return err
	})
	if err != nil {
		return nil, err
	}

	return &Setup{qrCode: qrCode, key: newSetupKey(key.Secret()), recoveryCodes: codes}, nil
}

// Confirm finishes turning on two-factor authentication with a code from the
// user's app.
//
// A wrong, expired, or used code fails validation on the code field. Too many
// codes in a minute return the framework's *rate.TooManyAttemptsError, a 429.
// It returns [ErrNotEnabled] when Enable wasn't called first or replaced the
// secret meanwhile, and [ErrAlreadyEnabled] when it's already confirmed.
func Confirm[U User](ctx context.Context, user *U, code string) error {
	found, err := credentialOf(ctx, user)
	if err != nil {
		return err
	}
	if found == nil {
		return ErrNotEnabled
	}
	if found.confirmed() {
		return ErrAlreadyEnabled
	}

	key := "twofactor:confirm:" + (*user).TwoFactorType() + ":" + (*user).AuthIdentifier()
	cfg := From[U](ctx).cfg
	err = throttled(ctx, cfg, key, "code", invalidCode, func() (bool, error) {
		return checkCode(ctx, cfg, *found, code)
	})
	if err != nil {
		return err
	}

	confirmed, err := model.Query[credential]().
		WhereEq("id", found.ID).
		WhereNull("confirmed_at").
		Update(ctx, db.Values{"confirmed_at": date.Now(ctx)})
	if err != nil {
		return err
	}
	if confirmed == 0 {
		return ErrNotEnabled
	}

	return nil
}

// Disable turns off two-factor authentication, deleting the user's secret and
// recovery codes. It succeeds when there's nothing to turn off. Ask for the
// user's password first, with the auth.CurrentPassword rule.
func Disable[U User](ctx context.Context, user *U) error {
	_, err := credentialsOf(user).Delete(ctx)

	return err
}

// IsEnabled reports whether the user has confirmed two-factor authentication,
// so their logins need a code.
func IsEnabled[U User](ctx context.Context, user *U) (bool, error) {
	found, err := credentialOf(ctx, user)
	if err != nil {
		return false, err
	}

	return found != nil && found.confirmed(), nil
}

// RegenerateRecoveryCodes replaces the user's recovery codes with new ones,
// which the user sees once. It returns [ErrNotEnabled] when the user has no
// secret.
func RegenerateRecoveryCodes[U User](ctx context.Context, user *U) ([]RecoveryCode, error) {
	found, err := credentialOf(ctx, user)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, ErrNotEnabled
	}

	return found.replaceRecoveryCodes(ctx, From[U](ctx).cfg.RecoveryCodes)
}

// RemainingRecoveryCodes returns how many of the user's recovery codes are
// still unused, or 0 for a user without a secret.
func RemainingRecoveryCodes[U User](ctx context.Context, user *U) (int, error) {
	found, err := credentialOf(ctx, user)
	if err != nil || found == nil {
		return 0, err
	}

	return found.unusedRecoveryCodes().Count(ctx)
}

// checkCode accepts code once, when it's a current code of the credential.
func checkCode(ctx context.Context, cfg Config, c credential, code string) (bool, error) {
	step, ok, err := matchingStep(c.Secret.Value, code, date.Now(ctx), cfg.Window)
	if err != nil || !ok {
		return false, err
	}

	return c.claimStep(ctx, step)
}

// throttled runs check under the user's rate limit. Each check takes an
// attempt before it runs, so concurrent answers can't all pass the limit
// before any is counted. A passed check clears the attempts, and a failed one
// fails validation on field.
func throttled(ctx context.Context, cfg Config, key, field, message string, check func() (bool, error)) error {
	if _, err := rate.Attempt(ctx, key, rate.PerMinute(cfg.AttemptsPerMinute)); err != nil {
		return err
	}

	passed, err := check()
	if err != nil {
		return err
	}
	if !passed {
		var fields validation.Errors
		fields.Add(field, message)

		return &web.InputError{Fields: fields}
	}

	return rate.Clear(ctx, key)
}
