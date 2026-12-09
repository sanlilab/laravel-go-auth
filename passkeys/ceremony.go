package passkeys

import (
	"context"
	"errors"

	"go.laravel.com/cache"
	"go.laravel.com/session"
	"go.laravel.com/str"
	"go.laravel.com/web"
)

const (
	registrationSlot   = "passkeys.registration"
	authenticationSlot = "passkeys.authentication"
)

var errNoSession = errors.New("passkeys: the request has no session: serve the passkey routes in the web group")

// startCeremony keeps a ceremony's state in the cache under a random ID, and
// puts the ID in the session, replacing the session's earlier ceremony of the
// same kind.
//
// The session holds only the ID because a session in a cookie lives on in
// every copy of that cookie, so a state kept there could be used again. A
// cache entry can be claimed once, and a new ID per ceremony keeps it that
// way: an ID never names a second state.
func startCeremony(r *web.Request, slot string, state any) error {
	s := r.Session()
	if s == nil {
		return errNoSession
	}
	if earlier, ok := s.Value[string](slot); ok {
		if err := cache.Forget(r, ceremonyKey(earlier)); err != nil {
			return err
		}
	}
	id := str.Random(40)
	if err := cache.Put(r, ceremonyKey(id), state, ceremonyTimeout); err != nil {
		return err
	}
	s.Put(slot, id)

	return nil
}

// finishCeremony takes the state of the session's ceremony out of the cache,
// so the ceremony works once. Two requests that send the same session at once
// may both find the state, but only one claims it: cache.Add stores the claim
// for the first caller alone.
func finishCeremony[T any](ctx context.Context, s *session.Session, slot string) (T, error) {
	var zero T
	if s == nil {
		return zero, errNoSession
	}
	id, ok := s.Value[string](slot)
	if !ok {
		return zero, ErrNoCeremony
	}
	s.Forget(slot)

	key := ceremonyKey(id)
	claimed, err := cache.Add(ctx, key+":claimed", true, ceremonyTimeout)
	if err != nil {
		return zero, err
	}
	if !claimed {
		return zero, ErrNoCeremony
	}
	state, found, err := cache.Pull[T](ctx, key)
	if err != nil {
		return zero, err
	}
	if !found {
		return zero, ErrNoCeremony
	}

	return state, nil
}

func ceremonyKey(id string) string {
	return "passkeys:ceremony:" + id
}
