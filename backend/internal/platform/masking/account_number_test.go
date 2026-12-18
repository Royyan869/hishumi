package masking

import "testing"

func TestMaskAccountNumber(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "long account", raw: "1234567890", want: "******7890"},
		{name: "five digits", raw: "12345", want: "*2345"},
		{name: "four digits fully masked", raw: "1234", want: "****"},
		{name: "three digits fully masked", raw: "123", want: "***"},
		{name: "digit separators dropped", raw: "1234-5678-9012", want: "********9012"},
		{name: "spaces around", raw: "  987654  ", want: "**7654"},
		{name: "non-digits around digits", raw: "AB12CD3456", want: "**3456"},
		{name: "no digits fully masked", raw: "ABCD", want: "****"},
		{name: "empty", raw: "", want: ""},
		{name: "whitespace only", raw: "   ", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MaskAccountNumber(tc.raw); got != tc.want {
				t.Fatalf("MaskAccountNumber(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}
