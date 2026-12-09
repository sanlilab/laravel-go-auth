package twofactor

import (
	"crypto/subtle"
	"strings"
	"time"
	"unicode"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

const (
	// stepSeconds is the length of one TOTP time step.
	stepSeconds = 30
	// maxWindow keeps the window to ten steps either way, five minutes,
	// beyond which a code is no longer a second factor worth the name.
	maxWindow = 10
)

var codeOptions = totp.ValidateOpts{
	Period:    stepSeconds,
	Digits:    otp.DigitsSix,
	Algorithm: otp.AlgorithmSHA1,
}

// newKey makes a new secret of 160 random bits, and the otpauth:// URL that
// authenticator apps scan.
func newKey(issuer, account string) (*otp.Key, error) {
	return totp.Generate(totp.GenerateOpts{
		Issuer:      issuer,
		AccountName: account,
		Period:      stepSeconds,
		SecretSize:  20,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
}

// matchingStep returns the time step that code belongs to, within window
// steps of now, or false when the code isn't valid now. Spaces in the code
// are ignored.
func matchingStep(secret, code string, now time.Time, window int) (int64, bool, error) {
	code = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, code)

	current := now.Unix() / stepSeconds
	var (
		step  int64
		found bool
	)
	// Every step in the window is checked, so the time taken doesn't say
	// which one matched.
	for offset := -int64(window); offset <= int64(window); offset++ {
		candidate := current + offset
		want, err := totp.GenerateCodeCustom(secret, time.Unix(candidate*stepSeconds, 0), codeOptions)
		if err != nil {
			return 0, false, err
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 && !found {
			step, found = candidate, true
		}
	}

	return step, found, nil
}
