package midtrans

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIrisSignature_RoundTrip(t *testing.T) {
	payload := []byte(`{"reference_no":"REF-1","status":"completed"}`)
	key := "test-merchant-key"

	sig := GenerateIrisSignature(payload, key)
	assert.Len(t, sig, 128, "SHA-512 hex digest must be 128 characters")
	assert.True(t, VerifyIrisSignature(payload, sig, key))
	assert.True(t, VerifyIrisSignature(payload, strings.ToUpper(sig), key),
		"header hex should be compared case-insensitively")
}

func TestIrisSignature_RejectsWrongKeyOrPayload(t *testing.T) {
	payload := []byte(`{"reference_no":"REF-1","status":"completed"}`)
	key := "test-merchant-key"
	sig := GenerateIrisSignature(payload, key)

	assert.False(t, VerifyIrisSignature(payload, sig, "wrong-key"))
	assert.False(t, VerifyIrisSignature([]byte(`{"reference_no":"REF-1","status":"failed"}`), sig, key))
	assert.False(t, VerifyIrisSignature(payload, "", key))
	assert.False(t, VerifyIrisSignature(payload, sig, ""))
	assert.False(t, VerifyIrisSignature(payload, "sha512="+sig, key),
		"documented Iris header is the bare hex digest, not a prefixed value")
}
