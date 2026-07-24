// Package hashutil provides one-way hashing for sensitive identifiers such
// as phone numbers, so raw numbers are never persisted.
package hashutil

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// HashPhone returns a salted SHA-256 (HMAC) hex digest of a phone number.
// HMAC (rather than plain salted SHA-256) is used so the salt acts as a
// proper key and the digest cannot be reproduced without it.
func HashPhone(phone, salt string) string {
	normalized := normalize(phone)
	mac := hmac.New(sha256.New, []byte(salt))
	mac.Write([]byte(normalized))
	return hex.EncodeToString(mac.Sum(nil))
}

// normalize strips whitespace and non-numeric formatting so the same
// number always hashes to the same value regardless of how WhatsApp
// formats it (e.g. "+91 98765 43210" vs "919876543210").
func normalize(phone string) string {
	var b strings.Builder
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
