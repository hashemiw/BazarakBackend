package auth

import (
	"github.com/golang-jwt/jwt/v5"
	"testing"
	"time"
)

func TestTokenValidation(t *testing.T) {
	secret := "unit-test-secret-at-least-thirty-two-bytes"
	a, r, err := GenerateTokens(42, "session", secret)
	if err != nil {
		t.Fatal(err)
	}
	if c, e := ValidateToken(a, secret, "access"); e != nil || c.UserID != 42 {
		t.Fatalf("access: %v", e)
	}
	if _, e := ValidateToken(r, secret, "access"); e == nil {
		t.Fatal("refresh accepted as access")
	}
	if _, e := ValidateToken(a, secret, "refresh"); e == nil {
		t.Fatal("access accepted as refresh")
	}
	for _, claims := range []jwt.MapClaims{
		{"user_id": "bad", "sid": "s", "type": "access", "iss": "bazarak", "exp": time.Now().Add(time.Hour).Unix()},
		{"user_id": 42, "sid": "s", "type": "access", "iss": "bazarak"},
		{"user_id": 42, "sid": "s", "type": "access", "iss": "bazarak", "exp": time.Now().Add(-time.Hour).Unix()},
	} {
		raw, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
		if _, err := ValidateToken(raw, secret, "access"); err == nil {
			t.Fatal("invalid claims accepted")
		}
	}
	c, _ := ValidateToken(a, secret, "access")
	raw, _ := jwt.NewWithClaims(jwt.SigningMethodHS384, c).SignedString([]byte(secret))
	if _, err := ValidateToken(raw, secret, "access"); err == nil {
		t.Fatal("wrong algorithm accepted")
	}
}
