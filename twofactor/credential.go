package twofactor

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
)

// credential is a user's authenticator secret, and whether they've confirmed
// it.
type credential struct {
	ID                  int64
	AuthenticatableType string
	AuthenticatableID   string
	Secret              crypt.Encrypted[string] `json:"-"`
	ConfirmedAt         *time.Time
	LastUsedStep        *int64
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

func (credential) TableName() string { return "two_factor_credentials" }

func (c credential) confirmed() bool { return c.ConfirmedAt != nil }

// storedRecoveryCode is the hash of one recovery code.
type storedRecoveryCode struct {
	ID                    int64
	TwoFactorCredentialID int64
	Code                  string
	UsedAt                *time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

func (storedRecoveryCode) TableName() string { return "two_factor_recovery_codes" }

func credentialsOf[U User](user *U) *model.Builder[credential] {
	return model.Query[credential]().
		WhereEq("authenticatable_type", (*user).TwoFactorType()).
		WhereEq("authenticatable_id", (*user).AuthIdentifier())
}

// credentialOf returns the user's credential, or nil when they have none.
func credentialOf[U User](ctx context.Context, user *U) (*credential, error) {
	found, err := credentialsOf(user).First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &found, nil
}

// start replaces the user's unconfirmed secret, if any, with a new one. It
// returns ErrAlreadyEnabled when the user has a confirmed secret, which only
// Disable removes. Run it in a transaction, so a confirmation that lands
// meanwhile is either seen here or finds its secret gone.
func start[U User](ctx context.Context, user *U, secret string) (*credential, error) {
	if _, err := credentialsOf(user).WhereNull("confirmed_at").Delete(ctx); err != nil {
		return nil, err
	}
	exists, err := credentialsOf(user).Exists(ctx)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrAlreadyEnabled
	}

	created := credential{
		AuthenticatableType: (*user).TwoFactorType(),
		AuthenticatableID:   (*user).AuthIdentifier(),
		Secret:              crypt.NewEncrypted(secret),
	}
	if err := model.Create(ctx, &created); err != nil {
		return nil, err
	}

	return &created, nil
}

// claimStep records that a code from step was used, unless a code from that
// step or a later one already was. It reports whether this call claimed the
// step, so each code works once.
func (c credential) claimStep(ctx context.Context, step int64) (bool, error) {
	claimed, err := model.Query[credential]().
		WhereEq("id", c.ID).
		WhereGroup(func(q *model.Builder[credential]) *model.Builder[credential] {
			return q.WhereNull("last_used_step").OrWhereLt("last_used_step", step)
		}).
		Update(ctx, db.Values{"last_used_step": step})

	return claimed == 1, err
}

// replaceRecoveryCodes replaces the credential's recovery codes in one
// transaction, so an interrupted request never leaves the user without the
// codes they last saw.
func (c credential) replaceRecoveryCodes(ctx context.Context, count int) ([]RecoveryCode, error) {
	codes := make([]RecoveryCode, count)
	for i := range codes {
		codes[i] = newRecoveryCode(str.Random(10) + "-" + str.Random(10))
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[storedRecoveryCode]().WhereEq("two_factor_credential_id", c.ID).Delete(ctx); err != nil {
			return err
		}
		if count == 0 {
			return nil
		}
		stored := make([]storedRecoveryCode, count)
		for i, code := range codes {
			stored[i] = storedRecoveryCode{TwoFactorCredentialID: c.ID, Code: hashCode(code.Reveal())}
		}

		return model.CreateMany(ctx, stored)
	})
	if err != nil {
		return nil, err
	}

	return codes, nil
}

// useRecoveryCode marks the recovery code used and reports true, or reports
// false when it isn't one of the credential's unused codes.
func (c credential) useRecoveryCode(ctx context.Context, code string) (bool, error) {
	unused, err := c.unusedRecoveryCodes().Get(ctx)
	if err != nil {
		return false, err
	}

	hash := hashCode(code)
	var found *storedRecoveryCode
	for i := range unused {
		// Every stored hash is compared, so the time taken doesn't say which
		// one matched.
		if subtle.ConstantTimeCompare([]byte(unused[i].Code), []byte(hash)) == 1 {
			found = &unused[i]
		}
	}
	if found == nil {
		return false, nil
	}

	used, err := model.Query[storedRecoveryCode]().
		WhereEq("id", found.ID).
		WhereNull("used_at").
		Update(ctx, db.Values{"used_at": date.Now(ctx)})

	return used == 1, err
}

func (c credential) unusedRecoveryCodes() *model.Builder[storedRecoveryCode] {
	return model.Query[storedRecoveryCode]().
		WhereEq("two_factor_credential_id", c.ID).
		WhereNull("used_at")
}

// hashCode returns the SHA-256 hash of a recovery code, as the database
// stores it. Surrounding spaces don't change it.
func hashCode(code string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(code)))

	return hex.EncodeToString(sum[:])
}
