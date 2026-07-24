package hashutil

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
)

// EncryptPhone and DecryptPhone provide reversible, symmetric-key storage
// for phone numbers, kept separate from HashPhone's one-way digest.
//
// The hash alone cannot support Phase 4's dispatch broadcast, which must
// message a real user back later from nothing but their stored user_id —
// a one-way hash cannot be reversed to a phone number by design. Storing
// an AES-GCM ciphertext alongside the hash keeps the same protection
// against a raw database leak (the plaintext number is never at rest)
// while still letting the system, and only the system holding the key,
// recover the number when it needs to send a message.
func EncryptPhone(phone string, key []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	ciphertext := gcm.Seal(nonce, nonce, []byte(normalize(phone)), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

func DecryptPhone(encoded string, key []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	if len(data) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}

	nonce, ciphertext := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}
