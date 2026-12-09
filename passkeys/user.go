package passkeys

import (
	"context"
	"fmt"
	"reflect"

	"go.laravel.com/auth"
)

// User is a user type that can register passkeys and log in with them.
// Implement it on your user model with value receivers, next to
// auth.Authenticatable:
//
//	func (User) PasskeyType() string     { return "user" }
//	func (u User) PasskeyName() string   { return u.Email }
type User interface {
	auth.Authenticatable
	// PasskeyType names the user type in each passkey it owns, such as
	// "user". A passkey logs in only a user of the type it was registered
	// for.
	PasskeyType() string
	// PasskeyName is the account name the browser and the password manager
	// show next to the passkey, such as an email address.
	PasskeyName() string
}

// DisplayNamer is a [User] with a friendlier name to show next to the account
// name, such as their full name. Without it, the display name is the
// PasskeyName.
type DisplayNamer interface {
	PasskeyDisplayName() string
}

// Users finds the owner of a passkey by their AuthIdentifier. auth.ModelUsers
// and every auth.Users implement it, so pass the same value as your
// application's laravel.Options.Users, or auth.ModelUsers[U]{}. Return nil,
// nil for a user who may not log in, such as a suspended account.
type Users[U any] interface {
	Find(ctx context.Context, id string) (*U, error)
}

func mustHaveUsers[U any](users Users[U]) {
	if users == nil || reflect.ValueOf(users).Kind() == reflect.Pointer && reflect.ValueOf(users).IsNil() {
		panic(fmt.Sprintf("passkeys.New needs users that find a passkey's owner: pass auth.ModelUsers[%[1]s]{} or your own auth.Users[%[1]s]", reflect.TypeFor[U]()))
	}
}

func displayName[U User](user *U) string {
	if named, ok := any(*user).(DisplayNamer); ok {
		return named.PasskeyDisplayName()
	}

	return (*user).PasskeyName()
}
