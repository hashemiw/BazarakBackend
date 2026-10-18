package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const AccessTTL = 15 * time.Minute
const RefreshTTL = 7 * 24 * time.Hour

var ErrInvalidToken = errors.New("invalid token")

type Claims struct {
	UserID    uint   `json:"user_id"`
	SessionID string `json:"sid"`
	Type      string `json:"type"`
	jwt.RegisteredClaims
}

func NewID() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
func HashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
func GenerateTokens(userID uint, sessionID, secret string) (string, string, error) {
	makeToken := func(kind string, ttl time.Duration) (string, error) {
		id, err := NewID()
		if err != nil {
			return "", err
		}
		now := time.Now()
		c := Claims{UserID: userID, SessionID: sessionID, Type: kind, RegisteredClaims: jwt.RegisteredClaims{
			Issuer: "bazarak", Subject: strconv.FormatUint(uint64(userID), 10), ID: id,
			IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		}}
		return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(secret))
	}
	access, err := makeToken("access", AccessTTL)
	if err != nil {
		return "", "", err
	}
	refresh, err := makeToken("refresh", RefreshTTL)
	return access, refresh, err
}
func ValidateToken(raw, secret, kind string) (*Claims, error) {
	c := new(Claims)
	t, err := jwt.ParseWithClaims(raw, c, func(t *jwt.Token) (interface{}, error) { return []byte(secret), nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithIssuer("bazarak"))
	if err != nil {
		return nil, err
	}
	if !t.Valid || c.Type != kind || c.UserID == 0 || c.SessionID == "" || c.ID == "" || c.Subject != fmt.Sprint(c.UserID) {
		return nil, ErrInvalidToken
	}
	return c, nil
}
