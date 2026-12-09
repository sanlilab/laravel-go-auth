package twofactor

import (
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

const (
	pendingID       = "twofactor.login.id"
	pendingRemember = "twofactor.login.remember"
)

var errNoSession = errors.New("twofactor: the request has no session: serve the login and challenge routes in the web group")

// Challenge starts the second step of a login, for a user whose password was
// correct. Call it in your login handler instead of logging the user in, then
// send them to your challenge page. remember gives them a "remember me"
// cookie once they pass the challenge.
//
//	user, err := auth.Validate[models.User](r, form.Email, form.Password)
//	// ...
//	if enabled, err := twofactor.IsEnabled(r, user); err != nil {
//		return web.Fail(err)
//	} else if enabled {
//		if err := twofactor.Challenge(r, user, form.Remember); err != nil {
//			return web.Fail(err)
//		}
//		return web.Redirect("/two-factor-challenge")
//	}
//
// Challenge gives the session a new ID before it stores the pending login, so
// a session ID planted before the password was checked can't answer the
// challenge.
func Challenge[U User](r *web.Request, user *U, remember bool) error {
	session := r.Session()
	if session == nil {
		return errNoSession
	}
	session.Regenerate()
	session.Put(pendingID, (*user).AuthIdentifier())
	session.Put(pendingRemember, remember)

	return nil
}

// HasPendingChallenge reports whether the session has a login waiting for its
// second factor, such as to decide whether to show the challenge page.
func HasPendingChallenge(r *web.Request) bool {
	session := r.Session()

	return session != nil && session.Has(pendingID)
}

// Answer is the answer to a challenge: a code from the user's app, or one of
// their recovery codes. Build one with [CodeAnswer] or [RecoveryCodeAnswer],
// or read it from a request with [ReadAnswer]. Formatting it hides the code.
type Answer struct {
	recovery bool
	code     secret
}

// CodeAnswer is an answer with the six-digit code from the authenticator app.
func CodeAnswer(code string) Answer {
	return Answer{code: secret{kind: "Code", value: code}}
}

// RecoveryCodeAnswer is an answer with one of the user's recovery codes.
func RecoveryCodeAnswer(code string) Answer {
	return Answer{recovery: true, code: secret{kind: "RecoveryCode", value: code}}
}

func (a Answer) String() string { return "Answer(" + a.code.String() + ")" }

// Format prints [Answer.String] for every verb.
func (a Answer) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(a.String())) }

type challengeForm struct {
	Code         string `json:"code"`
	RecoveryCode string `json:"recovery_code"`
}

// ReadAnswer reads the answer from the request body, as a form or as JSON. The
// body holds exactly one of code or recovery_code, the fields Fortify's
// challenge form sends. A body with both or neither fails validation before
// any code is checked, so it takes none of the user's attempts. A field with
// only spaces counts as missing.
func ReadAnswer(r *web.Request) (Answer, error) {
	form, err := r.Bind[challengeForm]()
	if err != nil {
		return Answer{}, err
	}
	code := strings.TrimSpace(form.Code) != ""
	recovery := strings.TrimSpace(form.RecoveryCode) != ""

	var fields validation.Errors
	switch {
	case code && recovery:
		fields.Add("code", "The code field is prohibited when recovery code is present.")
	case code:
		return CodeAnswer(form.Code), nil
	case recovery:
		return RecoveryCodeAnswer(form.RecoveryCode), nil
	default:
		fields.Add("code", "The code field is required when recovery code is not present.")
		fields.Add("recovery_code", "The recovery code field is required when code is not present.")
	}

	return Answer{}, &web.InputError{Fields: fields}
}

// PassChallenge checks answer against the session's pending login, logs the
// user in, and returns them. Use it in a challenge handler of your own, such
// as one that redirects somewhere of its own choosing.
//
// It returns [ErrNoPendingLogin] when there's no pending login or Users no
// longer finds its user, and [ErrNotEnabled] when the user turned two-factor
// authentication off meanwhile. A wrong or used code fails validation on the
// code or recovery_code field, and too many answers in a minute return the
// framework's *rate.TooManyAttemptsError, a 429.
func PassChallenge[U User](r *web.Request, answer Answer) (*U, error) {
	session := r.Session()
	if session == nil {
		return nil, errNoSession
	}
	id, ok := session.Value[string](pendingID)
	if !ok {
		return nil, ErrNoPendingLogin
	}
	remember, _ := session.Value[bool](pendingRemember)

	t := From[U](r)
	user, err := t.users.Find(r, id)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrNoPendingLogin
	}
	found, err := credentialOf(r, user)
	if err != nil {
		return nil, err
	}
	if found == nil || !found.confirmed() {
		return nil, ErrNotEnabled
	}

	key := "twofactor:challenge:" + (*user).TwoFactorType() + ":" + id
	if answer.recovery {
		err = throttled(r, t.cfg, key, "recovery_code", invalidRecoveryCode, func() (bool, error) {
			return found.useRecoveryCode(r, answer.code.value)
		})
	} else {
		err = throttled(r, t.cfg, key, "code", invalidCode, func() (bool, error) {
			return checkCode(r, t.cfg, *found, answer.code.value)
		})
	}
	if err != nil {
		return nil, err
	}

	session.Forget(pendingID, pendingRemember)
	if err := auth.Login(r, user, remember); err != nil {
		return nil, err
	}

	return user, nil
}

// Login is the handler of the challenge route, twofactor.login. It reads the
// answer with [ReadAnswer] and passes the challenge with [PassChallenge], then
// redirects a browser to the page Authenticate saved, or else to
// Config.Redirect, and answers a request that expects JSON with 204 No
// Content. It fails as ReadAnswer and PassChallenge do.
func (t *TwoFactor[U]) Login(r *web.Request) *web.Response {
	answer, err := ReadAnswer(r)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := PassChallenge[U](r, answer); err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.NoContent()
	}

	return auth.RedirectIntended(t.cfg.Redirect)
}
