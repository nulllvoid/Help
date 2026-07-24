// Package payments verifies Razorpay webhook signatures. It intentionally
// does not wrap the Razorpay Orders/Payments API — only the webhook
// verification needed to trust an incoming "payment captured" event.
// Wire in the official Razorpay Go SDK for creating orders/checkout
// sessions when a live Razorpay account is available.
package payments

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
)

// VerifyRazorpaySignature checks the X-Razorpay-Signature header per
// https://razorpay.com/docs/webhooks/validate-test/#validate-webhook-signature-manually
func VerifyRazorpaySignature(payload []byte, signatureHex, webhookSecret string) bool {
	expected, err := hex.DecodeString(signatureHex)
	if err != nil {
		return false
	}

	mac := hmac.New(sha256.New, []byte(webhookSecret))
	mac.Write(payload)
	actual := mac.Sum(nil)

	return subtle.ConstantTimeCompare(actual, expected) == 1
}
