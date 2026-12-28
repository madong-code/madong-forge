// Package jwt issues and verifies the madong admin token pair. Claims follow
// the PHP JwtToken: HS256, payload {iss,id,client,jti,type,iat,exp,extra}
// with id the user's snowflake ID as a string, access/refresh pairs sharing
// an extra payload, and a server-side JTI registry plus blacklist kept in
// the framework cache.
package jwt

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/golang-jwt/jwt/v5"
	"strings"
	"time"
)

// Token types.
const (
	TypeAccess  = "access"
	TypeRefresh = "refresh"
)

// Client types accepted by the admin API.
const (
	ClientAdmin = "admin"
	ClientWeb   = "web"
	ClientAPI   = "api"
)

var (
	ErrMissing        = errors.New("jwt: token is required")
	ErrInvalid        = errors.New("jwt: the token isn't valid")
	ErrExpired        = errors.New("jwt: the token has expired")
	ErrBlacklisted    = errors.New("jwt: the token has been revoked")
	ErrWrongType      = errors.New("jwt: invalid token type")
	ErrRefreshExpired = errors.New("jwt: the refresh token has expired")
)

// Claims is the JWT payload.
type Claims struct {
	ID     string         `json:"id"`     // user snowflake ID (string)
	Client string         `json:"client"` // admin / web / api
	Type   string         `json:"type"`   // access / refresh
	Extra  map[string]any `json:"extra,omitempty"`
	JTI    string         `json:"jti"`
	Issuer string         `json:"iss,omitempty"`
	jwt.RegisteredClaims
}

// Manager signs and verifies tokens against the server-side store.
type Manager struct {
	secret     []byte
	issuer     string
	accessTTL  time.Duration
	refreshTTL time.Duration
	store      *Store
}

// NewManager builds a manager over the store. The secret must be a real
// secret: an empty one panics like JwtSecret::assertValid.
func NewManager(secret, issuer string, accessTTL, refreshTTL time.Duration, store *Store) *Manager {
	if strings.TrimSpace(secret) == "" {
		panic("jwt: JWT_SECRET is empty; refusing to sign tokens with a blank secret")
	}

	if issuer == "" {
		issuer = "webman"
	}

	return &Manager{
		secret:     []byte(secret),
		issuer:     issuer,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		store:      store,
	}
}

// AccessTTL returns the access token lifetime.
func (m *Manager) AccessTTL() time.Duration { return m.accessTTL }

// RefreshTTL returns the refresh token lifetime.
func (m *Manager) RefreshTTL() time.Duration { return m.refreshTTL }

// Pair is what the login and refresh endpoints answer with. ExpiresTime
// mirrors the PHP contract: a Unix-second timestamp (time() + expires_in).
type Pair struct {
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ClientID     string `json:"client_id"`
	ExpiresTime  int64  `json:"expires_time"`
}

// Generate issues a fresh access/refresh pair. The token registry records
// both JTIs so verify can reject self-signed tokens and refresh can find
// the pair.
func (m *Manager) Generate(ctx context.Context, id, client string, extra map[string]any) (*Pair, error) {
	return m.issue(ctx, id, client, extra)
}

// Verify parses, blacklists, type-checks, and registry-checks an access
// token, returning the claims on success.
func (m *Manager) Verify(ctx context.Context, token string) (*Claims, error) {
	claims, err := m.parse(token)
	if err != nil {
		return nil, err
	}

	if m.store.Blacklisted(ctx, claims.JTI) {
		return nil, ErrBlacklisted
	}

	if claims.Type != TypeAccess {
		return nil, ErrWrongType
	}

	if claims.ID == "" {
		return nil, ErrInvalid
	}

	if !m.store.Exists(ctx, claims.JTI) {
		return nil, ErrInvalid
	}

	return claims, nil
}

// Refresh rotates a refresh token into a new pair: both old tokens go to
// the blacklist, the registry entries go away, and a fresh pair is issued
// carrying the original extra payload.
func (m *Manager) Refresh(ctx context.Context, refreshToken string) (*Pair, error) {
	if strings.TrimSpace(refreshToken) == "" {
		refreshToken = "" // handled by parse below
	}

	claims, err := m.parse(refreshToken)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrRefreshExpired
		}

		return nil, err
	}

	if claims.Type != TypeRefresh {
		return nil, ErrWrongType
	}

	if m.store.Blacklisted(ctx, claims.JTI) {
		return nil, ErrBlacklisted
	}

	info, ok := m.store.Get(ctx, claims.JTI)
	if !ok {
		return nil, ErrInvalid
	}

	// Revoke the old pair.
	if info.AccessJTI != "" {
		_ = m.store.Blacklist(ctx, info.AccessJTI, m.accessTTL)
		_ = m.store.Delete(ctx, info.AccessJTI)
		_ = m.store.RemoveFromUserIndex(ctx, claims.ID, info.AccessJTI)
	}

	_ = m.store.Blacklist(ctx, claims.JTI, m.accessTTL)
	_ = m.store.Delete(ctx, claims.JTI)
	_ = m.store.RemoveFromUserIndex(ctx, claims.ID, claims.JTI)

	return m.issue(ctx, claims.ID, claims.Client, info.Extra)
}

// Logout blacklists the token's whole pair so neither half replays.
func (m *Manager) Logout(ctx context.Context, token string) error {
	claims, err := m.parse(token)
	if err != nil {
		return err
	}

	// Read the pair info before the JTI entry is removed below.
	info, _ := m.store.Get(ctx, claims.JTI)

	ttl := m.refreshTTL
	_ = m.store.Blacklist(ctx, claims.JTI, ttl)
	_ = m.store.Delete(ctx, claims.JTI)
	_ = m.store.RemoveFromUserIndex(ctx, claims.ID, claims.JTI)

	if info.RefreshJTI != "" {
		_ = m.store.Blacklist(ctx, info.RefreshJTI, ttl)
		_ = m.store.Delete(ctx, info.RefreshJTI)
	}

	return nil
}

// LogoutAll revokes every session of the user and returns how many died.
func (m *Manager) LogoutAll(ctx context.Context, userID string) (int, error) {
	sessions, err := m.store.UserTokens(ctx, userID)
	if err != nil {
		return 0, err
	}

	count := 0
	for jti, info := range sessions {
		_ = m.store.Blacklist(ctx, jti, m.refreshTTL)
		_ = m.store.Delete(ctx, jti)
		_ = m.store.RemoveFromUserIndex(ctx, userID, jti)

		if info.RefreshJTI != "" {
			_ = m.store.Blacklist(ctx, info.RefreshJTI, m.refreshTTL)
			_ = m.store.Delete(ctx, info.RefreshJTI)
		}

		count++
	}

	return count, nil
}

// Sessions lists the user's live sessions.
func (m *Manager) Sessions(ctx context.Context, userID string) ([]SessionInfo, error) {
	sessions, err := m.store.UserTokens(ctx, userID)
	if err != nil {
		return nil, err
	}

	list := make([]SessionInfo, 0, len(sessions))
	for jti, info := range sessions {
		list = append(list, SessionInfo{
			JTI:        jti,
			ClientType: info.ClientType,
			CreatedAt:  info.CreatedAt,
			Extra:      info.Extra,
		})
	}

	return list, nil
}

// CountSessions returns how many devices the user has live.
func (m *Manager) CountSessions(ctx context.Context, userID string) (int, error) {
	return m.store.CountByUser(ctx, userID)
}

// Kickout force-revokes one session by JTI (ProfileController::kickoutSession);
// it reports false when the JTI is unknown.
func (m *Manager) Kickout(ctx context.Context, jti string) bool {
	info, ok := m.store.Get(ctx, jti)
	if !ok {
		return false
	}

	_ = m.store.Blacklist(ctx, jti, m.refreshTTL)
	_ = m.store.Delete(ctx, jti)
	_ = m.store.RemoveFromUserIndex(ctx, info.ID, jti)

	if info.RefreshJTI != "" {
		_ = m.store.Blacklist(ctx, info.RefreshJTI, m.refreshTTL)
		_ = m.store.Delete(ctx, info.RefreshJTI)
	}

	return true
}

func (m *Manager) issue(ctx context.Context, id, client string, extra map[string]any) (*Pair, error) {
	accessJTI, err := newJTI()
	if err != nil {
		return nil, err
	}

	refreshJTI, err := newJTI()
	if err != nil {
		return nil, err
	}

	now := time.Now()
	access, err := m.encode(id, client, accessJTI, TypeAccess, extra, now, m.accessTTL)
	if err != nil {
		return nil, err
	}

	refresh, err := m.encode(id, client, refreshJTI, TypeRefresh, extra, now, m.refreshTTL)
	if err != nil {
		return nil, err
	}

	info := TokenInfo{
		ID:         id,
		ClientType: client,
		AccessJTI:  accessJTI,
		RefreshJTI: refreshJTI,
		Extra:      extra,
		CreatedAt:  now.Unix(),
	}

	if err := m.store.Save(ctx, accessJTI, info, m.accessTTL, true); err != nil {
		return nil, err
	}

	if err := m.store.Save(ctx, refreshJTI, info, m.refreshTTL, false); err != nil {
		return nil, err
	}

	return &Pair{
		TokenType:    "Bearer",
		ExpiresIn:    int64(m.accessTTL.Seconds()),
		AccessToken:  access,
		RefreshToken: refresh,
		ClientID:     client,
		ExpiresTime:  now.Add(m.accessTTL).Unix(),
	}, nil
}

func (m *Manager) encode(id, client, jti, tokenType string, extra map[string]any, now time.Time, ttl time.Duration) (string, error) {
	// The PHP payload keeps iat/exp as plain Unix seconds, so build the
	// claims as a map instead of RegisteredClaims (whose NumericDate
	// marshals fractional timestamps).
	payload := map[string]any{
		"iss":    m.issuer,
		"id":     id,
		"client": client,
		"jti":    jti,
		"type":   tokenType,
		"iat":    now.Unix(),
		"exp":    now.Unix() + int64(ttl.Seconds()),
		"nbf":    now.Unix(),
	}

	if len(extra) > 0 {
		payload["extra"] = extra
	}

	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims(payload)).SignedString(m.secret)
}

func (m *Manager) parse(token string) (*Claims, error) {
	if strings.TrimSpace(token) == "" {
		return nil, ErrMissing
	}

	claims := &Claims{}
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)

	if _, err := parser.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) {
		return m.secret, nil
	}); err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpired
		}

		return nil, ErrInvalid
	}

	return claims, nil
}

func newJTI() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("jwt: generating the JTI: %w", err)
	}

	return hex.EncodeToString(buf), nil
}

// SessionInfo describes one live session.
type SessionInfo struct {
	JTI        string         `json:"jti"`
	ClientType string         `json:"client_type"`
	CreatedAt  int64          `json:"created_at"`
	Extra      map[string]any `json:"extra"`
}
