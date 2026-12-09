package passkeys

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// nameLimit is the longest name a passkey may have, in characters.
const nameLimit = 255

// RegistrationOptions are the options the browser passes to
// navigator.credentials.create to register a passkey, from
// [RegistrationOptionsFor]. They marshal to WebAuthn's
// CredentialCreationOptions as JSON: {"publicKey": {...}}, with binary fields
// in unpadded base64url.
type RegistrationOptions struct {
	creation *protocol.CredentialCreation
}

// MarshalJSON returns the options as WebAuthn's JSON.
func (o RegistrationOptions) MarshalJSON() ([]byte, error) {
	return json.Marshal(o.creation)
}

// RegistrationCredential is a new passkey as the browser created it, for
// [Register]: the JSON object that toJSON() returns for the
// PublicKeyCredential from navigator.credentials.create. Use it as a field of
// your input struct, and r.Bind and r.Validate read it from a JSON body with
// your other fields. Register checks that it's WebAuthn's JSON.
type RegistrationCredential map[string]any

// pendingRegistration is a registration waiting for the browser's answer, for
// the user who asked for its options.
type pendingRegistration struct {
	OwnerType  string               `json:"owner_type"`
	Owner      string               `json:"owner"`
	UserHandle string               `json:"user_handle"`
	Session    webauthn.SessionData `json:"session"`
}

// RegistrationOptionsFor starts registering a passkey for user, and returns
// the options to send to the browser. The ceremony waits five minutes for
// [Register], for this session and this user only. Asking again replaces the
// session's earlier registration.
func RegistrationOptionsFor[U User](r *web.Request, user *U) (*RegistrationOptions, error) {
	p := From[U](r)
	existing, err := passkeysOf(user).OrderBy("id").Get(r)
	if err != nil {
		return nil, err
	}
	handle := uuid.New()
	if len(existing) > 0 {
		if handle, err = uuid.Parse(existing[0].UserHandle); err != nil {
			return nil, fmt.Errorf("passkeys: passkey %d has a corrupt user handle: %w", existing[0].ID, err)
		}
	}
	credentials := make(webauthn.Credentials, len(existing))
	for i, stored := range existing {
		credentials[i] = stored.Credential.V
	}

	// Logging in asks for no username, so a passkey the authenticator
	// doesn't keep as a discoverable credential could never log in.
	creation, session, err := p.webauthn.BeginRegistration(
		owner{handle: handle[:], name: (*user).PasskeyName(), displayName: displayName(user)},
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationRequired,
		}),
		webauthn.WithExclusions(credentials.CredentialDescriptors()),
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation),
	)
	if err != nil {
		return nil, fmt.Errorf("passkeys: building the registration options: %w", err)
	}

	pending := pendingRegistration{
		OwnerType:  (*user).PasskeyType(),
		Owner:      (*user).AuthIdentifier(),
		UserHandle: handle.String(),
		Session:    *session,
	}
	if err := startCeremony(r, registrationSlot, pending); err != nil {
		return nil, err
	}

	return &RegistrationOptions{creation: creation}, nil
}

// Register verifies the browser's new credential against the session's
// registration, and stores it as user's passkey under name. The name is
// trimmed, and a blank one becomes "Passkey".
//
// A name over 255 characters, or a credential that isn't WebAuthn's JSON,
// fails validation and leaves the ceremony open. Any other answer uses the
// ceremony up, and fails with [ErrNoCeremony] when the session has no
// registration for this user, with a [*RejectedError] when the credential
// doesn't verify, and with [ErrAlreadyRegistered] when it's already stored.
func Register[U User](r *web.Request, user *U, name string, credential RegistrationCredential) (*RegisteredPasskey, error) {
	name, err := passkeyName(name)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(credential)
	if err != nil || credential == nil {
		return nil, invalidCredential()
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(raw)
	if err != nil {
		return nil, invalidCredential()
	}

	pending, err := finishCeremony[pendingRegistration](r, r.Session(), registrationSlot)
	if err != nil {
		return nil, err
	}
	if pending.OwnerType != (*user).PasskeyType() || pending.Owner != (*user).AuthIdentifier() {
		return nil, ErrNoCeremony
	}
	handle, err := uuid.Parse(pending.UserHandle)
	if err != nil {
		return nil, err
	}

	p := From[U](r)
	created, err := p.webauthn.CreateCredential(owner{handle: handle[:]}, pending.Session, parsed)
	if err != nil {
		return nil, &RejectedError{Reason: err}
	}
	if found, err := findCredential(r, created.ID); err != nil {
		return nil, err
	} else if found != nil {
		return nil, ErrAlreadyRegistered
	}

	stored := storedPasskey{
		AuthenticatableType: (*user).PasskeyType(),
		AuthenticatableID:   (*user).AuthIdentifier(),
		UserHandle:          pending.UserHandle,
		CredentialID:        fingerprint(created.ID),
		Name:                name,
		Credential:          db.NewJSON(*created),
	}
	if err := model.Create(r, &stored); err != nil {
		return nil, err
	}
	registered := stored.registered()

	return &registered, nil
}

// List returns user's passkeys, oldest first.
func List[U User](ctx context.Context, user *U) ([]RegisteredPasskey, error) {
	stored, err := passkeysOf(user).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]RegisteredPasskey, len(stored))
	for i, s := range stored {
		list[i] = s.registered()
	}

	return list, nil
}

// Delete deletes one of user's passkeys, so it can't log in anymore. A key
// that isn't one of user's passkeys returns [ErrPasskeyNotFound], a 404, so
// one user can't delete another's.
func Delete[U User](ctx context.Context, user *U, id int64) error {
	deleted, err := passkeysOf(user).WhereEq("id", id).Delete(ctx)
	if err != nil {
		return err
	}
	if deleted == 0 {
		return ErrPasskeyNotFound
	}

	return nil
}

func passkeyName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Passkey", nil
	}
	if utf8.RuneCountInString(name) > nameLimit {
		var fields validation.Errors
		fields.Add("name", fmt.Sprintf("The name field must not be greater than %d characters.", nameLimit))

		return "", &web.InputError{Fields: fields}
	}

	return name, nil
}

func invalidCredential() error {
	var fields validation.Errors
	fields.Add("credential", "The credential field must be a WebAuthn credential.")

	return &web.InputError{Fields: fields}
}
