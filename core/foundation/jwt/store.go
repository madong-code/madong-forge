package jwt

import (
	"context"
	"go.laravel.com/cache"
	"time"
)

// TokenInfo is the server-side record one token pair carries.
type TokenInfo struct {
	ID         string         `json:"id"`
	ClientType string         `json:"client_type"`
	AccessJTI  string         `json:"access_jti"`
	RefreshJTI string         `json:"refresh_jti"`
	Extra      map[string]any `json:"extra"`
	CreatedAt  int64          `json:"created_at"`
}

// Store keeps the JTI registry and the blacklist in the application's
// default cache (Redis-backed in production, database or memory otherwise).
// Every method takes the request context, which carries the cache scope.
type Store struct {
	prefix string
}

// NewStore builds a store under the given key prefix ("jwt:" by default).
func NewStore(prefix string) *Store {
	if prefix == "" {
		prefix = "jwt:"
	}

	return &Store{prefix: prefix}
}

// Save records the token pair info under the JTI, optionally indexing it
// under the user for session listing.
func (s *Store) Save(ctx context.Context, jti string, info TokenInfo, ttl time.Duration, indexUser bool) error {
	if err := cache.Put(ctx, s.prefix+jti, info, ttl); err != nil {
		return err
	}

	if indexUser {
		return s.addToUserIndex(ctx, info.ID, jti, info)
	}

	return nil
}

// Get returns the token info stored under the JTI.
func (s *Store) Get(ctx context.Context, jti string) (TokenInfo, bool) {
	info, ok, err := cache.Get[TokenInfo](ctx, s.prefix+jti)
	if err != nil {
		return TokenInfo{}, false
	}

	return info, ok
}

// Exists reports whether the JTI is still registered (not expired/revoked).
func (s *Store) Exists(ctx context.Context, jti string) bool {
	_, ok, _ := cache.Get[TokenInfo](ctx, s.prefix+jti)

	return ok
}

// Delete removes the JTI from the registry.
func (s *Store) Delete(ctx context.Context, jti string) error {
	return cache.Forget(ctx, s.prefix+jti)
}

// Blacklist marks the JTI revoked until ttl passes.
func (s *Store) Blacklist(ctx context.Context, jti string, ttl time.Duration) error {
	return cache.Put(ctx, s.prefix+"blacklist:"+jti, "1", ttl)
}

// Blacklisted reports whether the JTI sits on the blacklist.
func (s *Store) Blacklisted(ctx context.Context, jti string) bool {
	_, ok, _ := cache.Get[string](ctx, s.prefix+"blacklist:"+jti)

	return ok
}

// UserTokens returns the user's indexed JTIs with their token info.
func (s *Store) UserTokens(ctx context.Context, userID string) (map[string]TokenInfo, error) {
	sessions, ok, err := cache.Get[map[string]TokenInfo](ctx, s.prefix+"user:"+userID)
	if err != nil || !ok {
		return map[string]TokenInfo{}, err
	}

	return sessions, nil
}

// CountByUser counts the user's live sessions.
func (s *Store) CountByUser(ctx context.Context, userID string) (int, error) {
	sessions, err := s.UserTokens(ctx, userID)

	return len(sessions), err
}

// RemoveFromUserIndex drops one JTI from the user's session index.
func (s *Store) RemoveFromUserIndex(ctx context.Context, userID, jti string) error {
	sessions, err := s.UserTokens(ctx, userID)
	if err != nil {
		return err
	}

	if _, exists := sessions[jti]; !exists {
		return nil
	}

	delete(sessions, jti)

	return s.writeUserIndex(ctx, userID, sessions)
}

func (s *Store) addToUserIndex(ctx context.Context, userID, jti string, info TokenInfo) error {
	sessions, err := s.UserTokens(ctx, userID)
	if err != nil {
		return err
	}

	sessions[jti] = info

	return s.writeUserIndex(ctx, userID, sessions)
}

func (s *Store) writeUserIndex(ctx context.Context, userID string, sessions map[string]TokenInfo) error {
	// The index outlives short access tokens; one refresh cycle (a week)
	// matches the PHP user:{id} hash's effective lifetime.
	return cache.Put(ctx, s.prefix+"user:"+userID, sessions, 7*24*time.Hour)
}
