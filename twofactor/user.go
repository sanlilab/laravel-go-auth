package twofactor

import (
	"context"
	"fmt"
	"reflect"

	"go.laravel.com/auth"
)

// User is a user type that can turn on two-factor authentication. Implement
// it on your user model with value receivers, next to auth.Authenticatable:
//
//	func (User) TwoFactorType() string      { return "user" }
//	func (u User) TwoFactorAccount() string { return u.Email }
type User interface {
	auth.Authenticatable
	// TwoFactorType names the user type in its stored secret, such as
	// "user". Never change it once users have turned two-factor
	// authentication on: their secrets keep the old name, and their logins
	// would stop asking for a code.
	TwoFactorType() string
	// TwoFactorAccount is the account name authenticator apps show under
	// the issuer, such as an email address. It can't contain ":".
	TwoFactorAccount() string
}

// Users finds a user by their AuthIdentifier. auth.ModelUsers and every
// auth.Users implement it, so pass the same value as your application's
// laravel.Options.Users, or auth.ModelUsers[U]{}. Return nil, nil for a user
// who may not log in, such as a suspended account.
type Users[U any] interface {
	Find(ctx context.Context, id string) (*U, error)
}

func mustHaveUsers[U any](users Users[U], caller string) {
	if users == nil || reflect.ValueOf(users).Kind() == reflect.Pointer && reflect.ValueOf(users).IsNil() {
		panic(fmt.Sprintf("%s needs users that find a user by their ID: pass auth.ModelUsers[%[2]s]{} or your own auth.Users[%[2]s]", caller, reflect.TypeFor[U]()))
	}
}
