package nikcrypto

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func testKey(t *testing.T, fill byte) string {
	t.Helper()
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = fill + byte(i)
	}
	return base64.StdEncoding.EncodeToString(key)
}

func validCipher(t *testing.T) *Cipher {
	t.Helper()
	c, err := New(testKey(t, 1), testKey(t, 101))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func TestNew_RejectsMissingAndInvalidKeys(t *testing.T) {
	valid := testKey(t, 1)

	cases := []struct {
		name string
		enc  string
		fp   string
	}{
		{"missing encryption", "", valid},
		{"missing fingerprint", valid, ""},
		{"invalid base64", "not-base64", valid},
		{"short key", base64.StdEncoding.EncodeToString([]byte("short")), valid},
		{"same keys", valid, valid},
		{"repeated-byte key", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, KeySize)), valid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := New(tc.enc, tc.fp); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestNormalizeNIK(t *testing.T) {
	valid := "1234567890123456"
	got, err := NormalizeNIK("  " + valid + " ")
	if err != nil || got != valid {
		t.Fatalf("NormalizeNIK(%q) = %q, %v; want %q, nil", "  "+valid+" ", got, err, valid)
	}

	for _, raw := range []string{"", "123", "12345678901234567", "1234-5678-9012-3456", "abcdefghijklmnop"} {
		if _, err := NormalizeNIK(raw); err == nil {
			t.Fatalf("NormalizeNIK(%q) must fail", raw)
		}
	}
}

func TestFingerprint_DeterministicAndKeyed(t *testing.T) {
	c := validCipher(t)
	nik := "1234567890123456"

	fp1 := c.Fingerprint(nik)
	fp2 := c.Fingerprint(nik)
	if fp1 != fp2 {
		t.Fatal("fingerprint must be deterministic")
	}
	if len(fp1) != 64 {
		t.Fatalf("fingerprint length = %d, want 64", len(fp1))
	}
	if strings.Contains(fp1, nik) {
		t.Fatal("fingerprint must not contain plaintext NIK")
	}
	if c.Fingerprint("1234567890123457") == fp1 {
		t.Fatal("different NIK must produce a different fingerprint")
	}

	other, err := New(testKey(t, 2), testKey(t, 102))
	if err != nil {
		t.Fatalf("New other: %v", err)
	}
	if other.Fingerprint(nik) == fp1 {
		t.Fatal("different fingerprint key must produce a different fingerprint")
	}
}

func TestEncryptDecrypt_RoundTripAndNoPlaintext(t *testing.T) {
	c := validCipher(t)
	nik := "1234567890123456"

	ciphertext, nonce, err := c.EncryptNIK(nik)
	if err != nil {
		t.Fatalf("EncryptNIK: %v", err)
	}
	if len(nonce) != nonceSize {
		t.Fatalf("nonce length = %d, want %d", len(nonce), nonceSize)
	}
	if bytes.Contains(ciphertext, []byte(nik)) {
		t.Fatal("ciphertext must not contain plaintext NIK")
	}

	got, err := c.DecryptNIK(ciphertext, nonce)
	if err != nil {
		t.Fatalf("DecryptNIK: %v", err)
	}
	if got != nik {
		t.Fatalf("DecryptNIK = %q, want %q", got, nik)
	}

	tampered := append([]byte(nil), ciphertext...)
	tampered[0] ^= 0xff
	if _, err := c.DecryptNIK(tampered, nonce); err == nil {
		t.Fatal("tampered ciphertext must fail")
	}
}

func TestEncrypt_UsesRandomNonce(t *testing.T) {
	c := validCipher(t)
	nik := "1234567890123456"
	_, n1, err := c.EncryptNIK(nik)
	if err != nil {
		t.Fatal(err)
	}
	_, n2, err := c.EncryptNIK(nik)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(n1, n2) {
		t.Fatal("nonce must be random per encryption")
	}
}

func TestLast4(t *testing.T) {
	if got := Last4("1234567890123456"); got != "3456" {
		t.Fatalf("Last4 = %q, want 3456", got)
	}
}
