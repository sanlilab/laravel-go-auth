package passkeys

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// storedPasskey is a registered passkey, as the passkeys table stores it.
type storedPasskey struct {
	ID                  int64
	AuthenticatableType string
	AuthenticatableID   string
	UserHandle          string
	CredentialID        string
	Name                string
	Credential          db.JSON[webauthn.Credential] `json:"-"`
	// SignCount is the highest signature counter a login has shown, or 0
	// for authenticators without one.
	SignCount  int64 `db:",default"`
	LastUsedAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (storedPasskey) TableName() string { return "passkeys" }

// RegisteredPasskey is one of a user's passkeys, as a settings page lists it.
// Nothing in it is secret, and nothing in it identifies the passkey to an
// authenticator.
type RegisteredPasskey struct {
	// ID is the passkey's key, for deleting it.
	ID int64 `json:"id"`
	// Name is the name the user gave it, such as the device it lives on.
	Name string `json:"name"`
	// CreatedAt is when the user registered it.
	CreatedAt time.Time `json:"created_at"`
	// LastUsedAt is when the user last logged in with it.
	LastUsedAt *time.Time `json:"last_used_at"`
}

func (s storedPasskey) registered() RegisteredPasskey {
	return RegisteredPasskey{ID: s.ID, Name: s.Name, CreatedAt: s.CreatedAt, LastUsedAt: s.LastUsedAt}
}

func passkeysOf[U User](user *U) *model.Builder[storedPasskey] {
	return model.Query[storedPasskey]().
		WhereEq("authenticatable_type", (*user).PasskeyType()).
		WhereEq("authenticatable_id", (*user).AuthIdentifier())
}

// belongsTo reports whether the passkey was registered for a user of type U
// under the user handle that the browser's answer names.
func belongsTo[U User](s storedPasskey, userHandle []byte) bool {
	var zero U
	handle, err := uuid.Parse(s.UserHandle)

	return err == nil && s.AuthenticatableType == zero.PasskeyType() && string(handle[:]) == string(userHandle)
}

// findCredential returns the passkey with the credential ID, or nil.
func findCredential(ctx context.Context, credentialID []byte) (*storedPasskey, error) {
	found, err := model.Query[storedPasskey]().WhereEq("credential_id", fingerprint(credentialID)).First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &found, nil
}

// recordUse records a login with the passkey, whose signature counter must
// rise above the highest one seen. An authenticator that keeps a counter
// raises it on every signature, so a lower or equal one comes from a copy of
// the authenticator, or from a login that lost a race with a later one. A
// counter of 0 means the authenticator keeps none, as synced passkeys do.
func (s storedPasskey) recordUse(ctx context.Context, counter uint32) error {
	query := model.Query[storedPasskey]().WhereEq("id", s.ID)
	if counter == 0 {
		query = query.WhereEq("sign_count", 0)
	} else {
		query = query.WhereLt("sign_count", int64(counter))
	}

	recorded, err := query.Update(ctx, db.Values{"sign_count": int64(counter), "last_used_at": date.Now(ctx)})
	if err != nil {
		return err
	}
	if recorded == 0 {
		return &RejectedError{Reason: errors.New("passkeys: the signature counter didn't rise above the highest one seen")}
	}

	return nil
}

// fingerprint returns the SHA-256 of a credential ID, which fits a unique
// index on every database.
func fingerprint(credentialID []byte) string {
	sum := sha256.Sum256(credentialID)

	return hex.EncodeToString(sum[:])
}

// owner is a user as go-webauthn sees them: a user handle and the passkeys
// registered under it.
type owner struct {
	handle      []byte
	name        string
	displayName string
	credentials []webauthn.Credential
}

func (o owner) WebAuthnID() []byte                         { return o.handle }
func (o owner) WebAuthnName() string                       { return o.name }
func (o owner) WebAuthnDisplayName() string                { return o.displayName }
func (o owner) WebAuthnCredentials() []webauthn.Credential { return o.credentials }
