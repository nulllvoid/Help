package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Claims identifies the admin a token was issued to and when it expires.
// Tokens are a hand-rolled HMAC-signed payload (deliberately simpler than
// full JWT: one signing algorithm, one claim set, no header) rather than
// pulling in a JWT library for this MVP's single use case.
type Claims struct {
	AdminID  string `json:"sub"`
	Username string `json:"usr"`
	Exp      int64  `json:"exp"`
}

var ErrInvalidToken = errors.New("invalid or expired token")

func CreateToken(secret []byte, adminID, username string, ttl time.Duration) (string, error) {
	claims := Claims{AdminID: adminID, Username: username, Exp: time.Now().Add(ttl).Unix()}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	sig := sign(secret, encodedPayload)
	return encodedPayload + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func ParseToken(secret []byte, token string) (Claims, error) {
	parts := strings.SplitN(token, ".", 2)
	if len(parts) != 2 {
		return Claims{}, ErrInvalidToken
	}
	encodedPayload, encodedSig := parts[0], parts[1]

	sig, err := base64.RawURLEncoding.DecodeString(encodedSig)
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	expected := sign(secret, encodedPayload)
	if subtle.ConstantTimeCompare(sig, expected) != 1 {
		return Claims{}, ErrInvalidToken
	}

	payload, err := base64.RawURLEncoding.DecodeString(encodedPayload)
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var claims Claims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return Claims{}, ErrInvalidToken
	}
	if time.Now().Unix() > claims.Exp {
		return Claims{}, ErrInvalidToken
	}

	return claims, nil
}

func sign(secret []byte, encodedPayload string) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(encodedPayload))
	return mac.Sum(nil)
}
