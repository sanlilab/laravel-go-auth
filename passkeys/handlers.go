package passkeys

import (
	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// The handlers of the package's routes. When the routes are off, an
// application may serve some of them at paths of its own, and write the
// others around the functions they call.

type newPasskey struct {
	Name       string                 `json:"name"`
	Credential RegistrationCredential `json:"credential"`
}

type passkeyLogin struct {
	Credential LoginCredential `json:"credential"`
	Remember   bool            `json:"remember"`
}

// Options answers with the options to register a passkey for the logged-in
// user, from [RegistrationOptionsFor]. It takes no body. A guest gets
// auth.ErrUnauthenticated.
func (p *Passkeys[U]) Options(r *web.Request) *web.Response {
	user := auth.User[U](r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	options, err := RegistrationOptionsFor(r, user)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(options)
}

// Store verifies the browser's new passkey for the logged-in user with
// [Register], and answers 201 Created with it. The body is {"name": "...",
// "credential": {...}}, and name may be left out. A guest gets
// auth.ErrUnauthenticated.
func (p *Passkeys[U]) Store(r *web.Request) *web.Response {
	user := auth.User[U](r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	body, err := r.Bind[newPasskey]()
	if err != nil {
		return web.Fail(err)
	}
	if body.Credential == nil {
		return web.Fail(requiredCredential())
	}
	passkey, err := Register(r, user, body.Name, body.Credential)
	if err != nil {
		return web.Fail(err)
	}

	return web.Created(passkey)
}

// Index answers with the logged-in user's passkeys, oldest first, from
// [List]. A guest gets auth.ErrUnauthenticated.
func (p *Passkeys[U]) Index(r *web.Request) *web.Response {
	user := auth.User[U](r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	list, err := List(r, user)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(list)
}

// Destroy deletes the logged-in user's passkey whose key is the route's
// passkey parameter, with [Delete], and answers 204 No Content, or 404 for a
// key that isn't one of the user's passkeys. A guest gets
// auth.ErrUnauthenticated.
func (p *Passkeys[U]) Destroy(r *web.Request) *web.Response {
	user := auth.User[U](r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	id, err := r.PathInt("passkey")
	if err != nil {
		return web.Fail(ErrPasskeyNotFound)
	}
	if err := Delete(r, user, id); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// LoginOptions answers with the options for a passkey login, from
// [LoginOptionsFor]. It takes no body.
func (p *Passkeys[U]) LoginOptions(r *web.Request) *web.Response {
	options, err := LoginOptionsFor[U](r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(options)
}

// Login verifies the browser's passkey with [VerifyLogin], logs its owner in,
// and answers {"two_factor": false}. The body is {"credential": {...},
// "remember": false}, and remember may be left out.
//
// A passkey proves both possession of a device and the user's biometric or
// PIN, so this login skips any two-factor challenge. To ask for a code
// anyway, turn the routes off and write the login handler around VerifyLogin.
func (p *Passkeys[U]) Login(r *web.Request) *web.Response {
	body, err := r.Bind[passkeyLogin]()
	if err != nil {
		return web.Fail(err)
	}
	if body.Credential == nil {
		return web.Fail(requiredCredential())
	}
	user, err := VerifyLogin[U](r, body.Credential)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, user, body.Remember); err != nil {
		return web.Fail(err)
	}

	return web.JSON(LoginResponse{})
}

func requiredCredential() error {
	var fields validation.Errors
	fields.Add("credential", "The credential field is required.")

	return &web.InputError{Fields: fields}
}
