package twofactor

import (
	"errors"
	"fmt"
	"log/slog"
)

// secret holds text that must not reach a log, an error message, or a
// response by accident. Formatting it with fmt or slog prints its type and
// [redacted], and it refuses to marshal to JSON.
type secret struct {
	kind  string
	value string
}

// Reveal returns the text, to show to the user it belongs to.
func (s secret) Reveal() string { return s.value }

func (s secret) String() string { return s.kind + "([redacted])" }

func (s secret) GoString() string { return s.String() }

func (s secret) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(s.String())) }

func (s secret) LogValue() slog.Value { return slog.StringValue(s.String()) }

func (s secret) MarshalJSON() ([]byte, error) {
	return nil, errors.New("twofactor: a " + s.kind + " doesn't marshal to JSON: put its Reveal() in the response")
}

// SetupKey is the secret in base32, for users who type it into their
// authenticator app instead of scanning the QR code. Read it with Reveal.
type SetupKey struct{ secret }

// RecoveryCode is a single-use recovery code, which logs a user in when
// they've lost their authenticator. Users see their codes once: only their
// hashes are stored. Read it with Reveal.
type RecoveryCode struct{ secret }

func newSetupKey(key string) SetupKey { return SetupKey{secret{kind: "SetupKey", value: key}} }

func newRecoveryCode(code string) RecoveryCode {
	return RecoveryCode{secret{kind: "RecoveryCode", value: code}}
}
