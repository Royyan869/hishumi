package midtrans

import (
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"strings"
)

// IrisSignatureHeader is the header Iris uses for payout notifications.
const IrisSignatureHeader = "Iris-Signature"

// GenerateIrisSignature returns the hex-encoded SHA-512 of the raw notification
// payload followed by the Iris Merchant Key.
//
// This matches the documented Iris sample:
//
//	signature = SHA512(payload + merchant_key)
func GenerateIrisSignature(payload []byte, merchantKey string) string {
	h := sha512.New()
	_, _ = h.Write(payload)
	_, _ = h.Write([]byte(merchantKey))
	return hex.EncodeToString(h.Sum(nil))
}

// VerifyIrisSignature verifies an Iris-Signature header value in constant time.
//
// It returns false when the merchant key or signature is empty. It does not
// accept a "sha512=" prefix: the documented Iris header carries the hex digest.
func VerifyIrisSignature(payload []byte, signature, merchantKey string) bool {
	if merchantKey == "" {
		return false
	}
	sig := strings.ToLower(strings.TrimSpace(signature))
	if sig == "" {
		return false
	}
	expected := GenerateIrisSignature(payload, merchantKey)
	return subtle.ConstantTimeCompare([]byte(sig), []byte(expected)) == 1
}
