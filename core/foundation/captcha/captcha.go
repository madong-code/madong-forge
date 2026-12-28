// Package captcha renders the login image captcha and SMS codes, storing
// answers through the framework cache (Redis-backed in production) with the
// PHP contract: a 4-character phrase over a #F2F3F5 background, a UUID key,
// and a 300-second expiry.
package captcha

import (
	"context"
	"github.com/mojocn/base64Captcha"
	"go.laravel.com/cache"
	"image/color"
	"strings"
	"time"
)

const (
	phraseSource = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKMNPQRSTUVWXYZ"
	smsPrefix    = "captcha:sms:"
	keyPrefix    = "captcha:"
)

// Store keeps captcha answers behind the framework cache.
type Store struct {
	expire time.Duration
}

// NewStore builds a cache-backed store; expire matches the captcha TTL.
func NewStore(expire time.Duration) *Store {
	return &Store{expire: expire}
}

// Set stores the answer for the captcha id. The value goes through the
// cache's JSON encoding, so it must stay a plain string.
func (s *Store) Set(ctx context.Context, id, value string) error {
	return cache.Put(ctx, keyPrefix+id, value, s.expire)
}

// Get returns and optionally clears the stored answer; a missing answer
// reads back as "".
func (s *Store) Get(ctx context.Context, id string, clear bool) string {
	value, _, err := cache.Get[string](ctx, keyPrefix+id)
	if err != nil {
		return ""
	}

	if clear {
		_ = cache.Forget(ctx, keyPrefix+id)
	}

	return value
}

// Verify compares the stored answer to the answer, optionally consuming it.
func (s *Store) Verify(ctx context.Context, id, answer string, clear bool) bool {
	stored := s.Get(ctx, id, clear)

	return stored != "" && strings.EqualFold(stored, answer)
}

// Service renders captchas through the base64Captcha engine.
type Service struct {
	driver  *base64Captcha.DriverString
	store   *Store
	length  int
	smsSize int
}

// NewService wires the string driver with the PHP look: 120x36 PNG,
// background #F2F3F5, four characters, noise plus hollow lines.
func NewService(store *Store) *Service {
	driver := base64Captcha.NewDriverString(
		36, 120, 10,
		base64Captcha.OptionShowHollowLine|base64Captcha.OptionShowSlimeLine,
		4, phraseSource,
		&color.RGBA{R: 242, G: 243, B: 245, A: 255},
		nil, nil,
	)

	return &Service{driver: driver, store: store, length: 4, smsSize: 6}
}

// Generate renders a fresh captcha and returns (uuid, data-uri base64 PNG).
func (s *Service) Generate(ctx context.Context) (string, string, error) {
	captcha := base64Captcha.NewCaptcha(s.driver.ConvertFonts(), storeAdapter{s.store, ctx})

	id, b64, _, err := captcha.Generate()

	return id, b64, err
}

// Check validates a captcha answer and consumes it.
func (s *Service) Check(ctx context.Context, key, value string) bool {
	return s.store.Verify(ctx, key, value, true)
}

// GenerateSms issues a 6-digit SMS code keyed by phone number and returns it
// (the PHP build returns the code in the response for dev convenience).
func (s *Service) GenerateSms(ctx context.Context, phone string) (string, error) {
	code := base64Captcha.RandText(s.smsSize, "0123456789")

	if err := s.store.Set(ctx, smsPrefix+phone, code); err != nil {
		return "", err
	}

	return code, nil
}

// CheckSms validates an SMS code and consumes it.
func (s *Service) CheckSms(ctx context.Context, phone, value string) bool {
	stored := s.store.Get(ctx, smsPrefix+phone, true)

	return stored != "" && strings.EqualFold(stored, value)
}

// storeAdapter lifts our Store into base64Captcha's Store interface, carrying
// the request context the captcha engine can't pass down itself.
type storeAdapter struct {
	store *Store
	ctx   context.Context
}

func (a storeAdapter) Set(id, value string) error {
	return a.store.Set(a.ctx, id, value)
}

func (a storeAdapter) Get(id string, clear bool) string {
	return a.store.Get(a.ctx, id, clear)
}

func (a storeAdapter) Verify(id, answer string, clear bool) bool {
	return a.store.Verify(a.ctx, id, answer, clear)
}
