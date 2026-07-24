package hashutil

import "testing"

func TestEncryptDecryptPhoneRoundTrip(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	ciphertext, err := EncryptPhone("+91 98765 43210", key)
	if err != nil {
		t.Fatalf("EncryptPhone: %v", err)
	}

	got, err := DecryptPhone(ciphertext, key)
	if err != nil {
		t.Fatalf("DecryptPhone: %v", err)
	}

	want := "919876543210" // normalized: digits only
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDecryptPhoneWrongKeyFails(t *testing.T) {
	key1 := make([]byte, 32)
	key2 := make([]byte, 32)
	key2[0] = 1

	ciphertext, err := EncryptPhone("9876543210", key1)
	if err != nil {
		t.Fatalf("EncryptPhone: %v", err)
	}

	if _, err := DecryptPhone(ciphertext, key2); err == nil {
		t.Error("expected decryption with wrong key to fail")
	}
}

func TestHashPhoneNormalizesFormatting(t *testing.T) {
	h1 := HashPhone("+91 98765 43210", "salt")
	h2 := HashPhone("919876543210", "salt")
	if h1 != h2 {
		t.Errorf("expected equal hashes for equivalent numbers, got %q and %q", h1, h2)
	}
}
