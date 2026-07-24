package whatsapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// VerifySignature checks the X-Hub-Signature-256 header Meta attaches to
// every webhook delivery, proving the payload originated from Meta and was
// not tampered with in transit. appSecret is the WhatsApp app's secret
// (never the access token).
func VerifySignature(payload []byte, header, appSecret string) bool {
	const prefix = "sha256="
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	expectedHex := strings.TrimPrefix(header, prefix)
	expected, err := hex.DecodeString(expectedHex)
	if err != nil {
		return false
	}

	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write(payload)
	actual := mac.Sum(nil)

	return hmac.Equal(actual, expected)
}
