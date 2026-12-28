package feature_test

import (
	"errors"
	"go.laravel.com/db"
	"madong/apps/admin/services"
	"madong/core/foundation/captcha"
	"madong/core/foundation/jwt"
	"madong/tests"
	"strings"
	"testing"
	"time"
)

// TestJWTAuthEchoFlow covers the whole authenticated path: the middleware
// accepts a generated access token and the handler sees the claims.
func TestJWTAuthEchoFlow(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	pair, err := services.From(ctx).JWT.Generate(ctx, "482100327730000001", jwt.ClientAdmin, map[string]any{"user_name": "admin"})
	if err != nil {
		t.Fatalf("generating the token pair: %v", err)
	}

	if pair.TokenType != "Bearer" || pair.AccessToken == "" || pair.RefreshToken == "" {
		t.Fatalf("pair = %+v", pair)
	}

	if pair.ExpiresIn != 7200 {
		t.Fatalf("expires_in = %d, want 7200", pair.ExpiresIn)
	}

	client.WithToken(pair.AccessToken).GetJSON("/adminapi/echo").AssertOK().
		AssertJSONPath("code", 0).
		AssertJSONPath("data.user_id", "482100327730000001")
}

func TestJWTAuthRejectsAnonymousAndGarbageTokens(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/adminapi/echo").AssertUnauthorized().
		AssertJSONPath("code", 401)

	client.WithToken("not-a-jwt").GetJSON("/adminapi/echo").AssertUnauthorized().
		AssertJSONPath("code", 401)
}

// TestJWTVerifyDetails pins the server-side checks: refresh tokens never
// verify as access tokens, and unknown JTIs are rejected.
func TestJWTVerifyDetails(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	manager := services.From(ctx).JWT

	pair, err := manager.Generate(ctx, "1001", jwt.ClientAdmin, nil)
	if err != nil {
		t.Fatalf("generating: %v", err)
	}

	if _, err := manager.Verify(ctx, pair.RefreshToken); !errors.Is(err, jwt.ErrWrongType) {
		t.Fatalf("verifying a refresh token as access: err = %v, want ErrWrongType", err)
	}

	claims, err := manager.Verify(ctx, pair.AccessToken)
	if err != nil {
		t.Fatalf("verifying the access token: %v", err)
	}

	if claims.ID != "1001" || claims.Client != jwt.ClientAdmin || claims.Type != jwt.TypeAccess {
		t.Fatalf("claims = %+v", claims)
	}

	// A token with a broken signature is invalid even though its payload
	// claims a registered JTI.
	parts := strings.Split(pair.AccessToken, ".")
	if len(parts) != 3 {
		t.Fatalf("the access token has %d segments, want 3", len(parts))
	}

	tampered := parts[0] + "." + parts[1] + "." + strings.Repeat("A", len(parts[2]))
	if _, err := manager.Verify(ctx, tampered); !errors.Is(err, jwt.ErrInvalid) {
		t.Fatalf("verifying a tampered token: err = %v, want ErrInvalid", err)
	}
}

// TestJWTRefreshRotatesThePair proves the rotation: the new pair works, the
// old access and refresh tokens are both dead.
func TestJWTRefreshRotatesThePair(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	manager := services.From(ctx).JWT

	pair, err := manager.Generate(ctx, "2002", jwt.ClientAdmin, map[string]any{"user_name": "admin"})
	if err != nil {
		t.Fatalf("generating: %v", err)
	}

	fresh, err := manager.Refresh(ctx, pair.RefreshToken)
	if err != nil {
		t.Fatalf("refreshing: %v", err)
	}

	claims, err := manager.Verify(ctx, fresh.AccessToken)
	if err != nil {
		t.Fatalf("the refreshed access token must verify: %v", err)
	}

	if claims.ID != "2002" {
		t.Fatalf("refreshed claims = %+v", claims)
	}

	if _, err := manager.Verify(ctx, pair.AccessToken); !errors.Is(err, jwt.ErrBlacklisted) {
		t.Fatalf("the old access token: err = %v, want ErrBlacklisted", err)
	}

	if _, err := manager.Refresh(ctx, pair.RefreshToken); !errors.Is(err, jwt.ErrBlacklisted) {
		t.Fatalf("the old refresh token: err = %v, want ErrBlacklisted", err)
	}
}

func TestJWTLogoutBlacklistsTheWholePair(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	manager := services.From(ctx).JWT

	pair, err := manager.Generate(ctx, "3003", jwt.ClientAdmin, nil)
	if err != nil {
		t.Fatalf("generating: %v", err)
	}

	if err := manager.Logout(ctx, pair.AccessToken); err != nil {
		t.Fatalf("logging out: %v", err)
	}

	if _, err := manager.Verify(ctx, pair.AccessToken); !errors.Is(err, jwt.ErrBlacklisted) {
		t.Fatalf("access after logout: err = %v, want ErrBlacklisted", err)
	}

	if _, err := manager.Refresh(ctx, pair.RefreshToken); !errors.Is(err, jwt.ErrBlacklisted) {
		t.Fatalf("refresh after logout: err = %v, want ErrBlacklisted", err)
	}
}

func TestJWTSessionsCountAndLogoutAll(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	manager := services.From(ctx).JWT

	const user = "4004"

	for i := 0; i < 2; i++ {
		if _, err := manager.Generate(ctx, user, jwt.ClientAdmin, nil); err != nil {
			t.Fatalf("generating session %d: %v", i, err)
		}
	}

	count, err := manager.CountSessions(ctx, user)
	if err != nil {
		t.Fatalf("counting sessions: %v", err)
	}

	if count != 2 {
		t.Fatalf("sessions = %d, want 2", count)
	}

	sessions, err := manager.Sessions(ctx, user)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("listing sessions: %d sessions, err = %v", len(sessions), err)
	}

	revoked, err := manager.LogoutAll(ctx, user)
	if err != nil || revoked != 2 {
		t.Fatalf("logout all: %d revoked, err = %v", revoked, err)
	}

	if count, _ := manager.CountSessions(ctx, user); count != 0 {
		t.Fatalf("sessions after logout all = %d, want 0", count)
	}
}

// TestCaptchaRoundtrip renders a captcha, reads its answer from the store,
// and checks the case-insensitive single-use comparison.
func TestCaptchaRoundtrip(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	store := captcha.NewStore(time.Minute)
	service := captcha.NewService(store)

	id, b64, err := service.Generate(ctx)
	if err != nil {
		t.Fatalf("generating the captcha: %v", err)
	}

	if id == "" || !strings.HasPrefix(b64, "data:image/png;base64,") {
		t.Fatalf("id = %q, b64 = %q", id, b64)
	}

	answer := store.Get(ctx, id, false)
	if len(answer) != 4 {
		t.Fatalf("answer = %q, want 4 characters", answer)
	}

	if !service.Check(ctx, id, strings.ToUpper(answer)) {
		t.Fatal("the check must be case-insensitive")
	}

	if service.Check(ctx, id, answer) {
		t.Fatal("the answer must be consumed after one check")
	}
}

// TestAllMadongTablesMigrate counts the migrated madong tables: 37 sys_*
// in the system migration, 12 member*, 2 generate*, 3 web*, and the 3
// sys_review* tables = 57.
func TestAllMadongTablesMigrate(t *testing.T) {
	client := tests.New(t)

	count, err := db.SelectOne[int](client.Context(),
		"SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() "+
			"AND (table_name LIKE 'sys_%' OR table_name LIKE 'member%' OR table_name LIKE 'generate_%' OR table_name LIKE 'web_%')")
	if err != nil {
		t.Fatalf("counting the madong tables: %v", err)
	}

	if count != 57 {
		t.Fatalf("madong tables = %d, want 57", count)
	}
}

func TestSmsCodeRoundtrip(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	store := captcha.NewStore(time.Minute)
	service := captcha.NewService(store)

	code, err := service.GenerateSms(ctx, "13800000000")
	if err != nil {
		t.Fatalf("generating the sms code: %v", err)
	}

	if len(code) != 6 {
		t.Fatalf("code = %q, want 6 digits", code)
	}

	if !service.CheckSms(ctx, "13800000000", code) {
		t.Fatal("the fresh code must pass")
	}

	if service.CheckSms(ctx, "13800000000", code) {
		t.Fatal("the code must be consumed after one check")
	}
}
