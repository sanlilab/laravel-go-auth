package apitokens

import (
	"errors"
	"fmt"
	"log/slog"

	"go.laravel.com/str"
)

const redacted = "PlainTextToken([redacted])"

// PlainTextToken is a token in plain text, which the user sees once when it's
// created. Read it with [PlainTextToken.Reveal]. Formatting it with fmt or
// slog prints PlainTextToken([redacted]), and it refuses to marshal to JSON,
// so it can't leak into a log or a response by accident.
type PlainTextToken struct {
	text string
}

// Reveal returns the token, to hand to the user who created it.
func (p PlainTextToken) Reveal() string {
	return p.text
}

// String returns PlainTextToken([redacted]).
func (PlainTextToken) String() string {
	return redacted
}

// GoString returns PlainTextToken([redacted]), for %#v.
func (PlainTextToken) GoString() string {
	return redacted
}

// Format prints PlainTextToken([redacted]) for every verb.
func (PlainTextToken) Format(f fmt.State, _ rune) {
	_, _ = f.Write([]byte(redacted))
}

// LogValue keeps the token out of slog records.
func (PlainTextToken) LogValue() slog.Value {
	return slog.StringValue(redacted)
}

// MarshalJSON refuses to marshal the token. Put Reveal's result in the
// response instead.
func (PlainTextToken) MarshalJSON() ([]byte, error) {
	return nil, errors.New("apitokens: a PlainTextToken doesn't marshal to JSON: put token.PlainText.Reveal() in the response")
}

func randomSecret() string {
	return str.Random(secretLength)
}
