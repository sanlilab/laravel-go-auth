package apitokens

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// secretLength is the number of random letters and digits in a token's
// secret.
const secretLength = 40

// PersonalAccessToken is a token as the personal_access_tokens table stores
// it. The Hash column holds the SHA-256 hash of the token's secret, never the
// secret itself, and is left out of JSON.
type PersonalAccessToken struct {
	// ID is the token's key, which is also the part of the plain-text token
	// before the |.
	ID int64 `json:"id"`
	// TokenableType is the owner's [Tokenable.TokenableType].
	TokenableType string `json:"tokenable_type"`
	// TokenableID is the owner's AuthIdentifier.
	TokenableID string `json:"tokenable_id"`
	// Name is the name the user gave the token, such as a device.
	Name string `json:"name"`
	// Hash is the SHA-256 hash of the secret, in hex.
	Hash string `json:"-" db:"token"`
	// Abilities lists what the token may do. "*" allows everything.
	Abilities db.JSON[[]string] `json:"abilities"`
	// LastUsedAt is when a request last authenticated with the token.
	LastUsedAt *time.Time `json:"last_used_at"`
	// ExpiresAt is when the token stops working, or nil for never.
	ExpiresAt *time.Time `json:"expires_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// Can reports whether the token may perform ability.
func (t PersonalAccessToken) Can(ability string) bool {
	return allows(t.Abilities.V, ability)
}

// Cant reports whether the token may not perform ability.
func (t PersonalAccessToken) Cant(ability string) bool {
	return !t.Can(ability)
}

// IsExpired reports whether the token has expired by the application's clock.
func (t PersonalAccessToken) IsExpired(ctx context.Context) bool {
	return t.ExpiresAt != nil && !t.ExpiresAt.After(date.Now(ctx))
}

// Revoke deletes the token, so requests can't authenticate with it anymore.
func (t *PersonalAccessToken) Revoke(ctx context.Context) error {
	return model.Delete(ctx, t)
}

// NewToken is a token that was just created, with its plain text.
type NewToken struct {
	// Token is the stored token.
	Token PersonalAccessToken
	// PlainText is the token in plain text. Show it to the user now: it
	// can't be read again.
	PlainText PlainTextToken
}

// FindByPlainText returns the stored token whose key and secret match text,
// with or without the configured prefix, or nil when none does. It checks only
// the secret: not the expiry, the owner's type, or the owner. Prefer
// [Authenticate], which checks all of them, whenever a route can use it.
func FindByPlainText(ctx context.Context, text string) (*PersonalAccessToken, error) {
	id, secret, ok := parse(text, From(ctx).cfg.Prefix)
	if !ok {
		return nil, nil
	}

	token, err := model.Find[PersonalAccessToken](ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(hash(secret)), []byte(token.Hash)) != 1 {
		return nil, nil
	}

	return &token, nil
}

// issue stores a new token and returns it with its plain text.
func issue(ctx context.Context, tokenableType, tokenableID, name string, abilities []string, expiresAt *time.Time) (*NewToken, error) {
	if abilities == nil {
		abilities = []string{}
	}
	secret := randomSecret()

	token := PersonalAccessToken{
		TokenableType: tokenableType,
		TokenableID:   tokenableID,
		Name:          name,
		Hash:          hash(secret),
		Abilities:     db.NewJSON(slices.Clone(abilities)),
		ExpiresAt:     expiresAt,
	}
	if err := model.Create(ctx, &token); err != nil {
		return nil, err
	}

	text := From(ctx).cfg.Prefix + strconv.FormatInt(token.ID, 10) + "|" + secret

	return &NewToken{Token: token, PlainText: PlainTextToken{text: text}}, nil
}

// parse splits a token as a client sends it, {prefix}{id}|{secret}. A token
// without the prefix parses too, so tokens issued before a prefix was set
// keep working.
func parse(text, prefix string) (id int64, secret string, ok bool) {
	text, _ = strings.CutPrefix(text, prefix)
	key, secret, found := strings.Cut(text, "|")
	if !found || secret == "" {
		return 0, "", false
	}
	id, err := strconv.ParseInt(key, 10, 64)
	if err != nil || id <= 0 {
		return 0, "", false
	}

	return id, secret, true
}

// hash returns the SHA-256 hash of a secret in hex, as the token column
// stores it.
func hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))

	return hex.EncodeToString(sum[:])
}

func allows(abilities []string, ability string) bool {
	return slices.ContainsFunc(abilities, func(granted string) bool {
		return granted == "*" || granted == ability
	})
}
