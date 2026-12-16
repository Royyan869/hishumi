package config

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func kycTestKey(fill byte) string {
	key := make([]byte, 32)
	for i := range key {
		key[i] = fill + byte(i)
	}
	return base64.StdEncoding.EncodeToString(key)
}

func TestKYCConfig_Validate(t *testing.T) {
	valid := KYCConfig{
		NIKEncryptionKey:  kycTestKey(1),
		NIKFingerprintKey: kycTestKey(101),
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid keys rejected: %v", err)
	}

	short := base64.StdEncoding.EncodeToString([]byte("short"))
	same := kycTestKey(1)
	repeated := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	cases := []struct {
		name string
		cfg  KYCConfig
		want string
	}{
		{"missing encryption", KYCConfig{NIKFingerprintKey: valid.NIKFingerprintKey}, "KYC_NIK_ENCRYPTION_KEY"},
		{"missing fingerprint", KYCConfig{NIKEncryptionKey: valid.NIKEncryptionKey}, "KYC_NIK_FINGERPRINT_KEY"},
		{"bad base64", KYCConfig{NIKEncryptionKey: "not-base64", NIKFingerprintKey: valid.NIKFingerprintKey}, "base64"},
		{"short", KYCConfig{NIKEncryptionKey: short, NIKFingerprintKey: valid.NIKFingerprintKey}, "32 bytes"},
		{"same", KYCConfig{NIKEncryptionKey: same, NIKFingerprintKey: same}, "must differ"},
		{"repeated", KYCConfig{NIKEncryptionKey: repeated, NIKFingerprintKey: valid.NIKFingerprintKey}, "high-entropy"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want mention %q", err, tc.want)
			}
			if strings.Contains(err.Error(), tc.cfg.NIKEncryptionKey) && tc.cfg.NIKEncryptionKey != "" {
				t.Fatal("error must not contain key material")
			}
		})
	}
}
