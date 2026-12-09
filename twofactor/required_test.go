package twofactor_test

import (
	"testing"

	"github.com/sanlilab/laravel-go-auth/twofactor"
)

func TestUsersWithoutTwoFactorAreForbidden(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")

	client.ActingAs(&user).Get("/admin").AssertForbidden().AssertError(twofactor.ErrRequired)
}

func TestUsersWithTwoFactorPass(t *testing.T) {
	client := newApp(t)
	client.Freeze()
	user, _ := userWithTwoFactor(t, client, "taylor@laravel.com")

	client.ActingAs(&user).Get("/admin").AssertOK()
}

func TestBrowsersMayBeSentToTheSetupPage(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "taylor@laravel.com")

	client.ActingAs(&user).Get("/billing").AssertRedirect("/settings/security")
	client.ActingAs(&user).WithHeader("Accept", "application/json").Get("/billing").AssertForbidden()
}
