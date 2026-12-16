package repository

// UNIT — trigram partial-word helpers for Posts Search: word gating and
// LIKE-pattern escaping. Pure functions, no database needed.

import (
	"testing"
)

func TestTrigramSearchWords_LengthGate(t *testing.T) {
	cases := []struct {
		query string
		want  []string
	}{
		{"", nil},
		{"k", nil},
		{"ko", nil},
		{"koh", []string{"koh"}},
		{"kohaku", []string{"kohaku"}},
		{"koi koh", []string{"koi", "koh"}},
		{"koi ko", []string{"koi"}},
		{"  humi  ", []string{"humi"}},
		{"a bb ccc dddd", []string{"ccc", "dddd"}},
	}
	for _, tc := range cases {
		got := trigramSearchWords(tc.query)
		if len(got) != len(tc.want) {
			t.Errorf("trigramSearchWords(%q) = %v; want %v", tc.query, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("trigramSearchWords(%q) = %v; want %v", tc.query, got, tc.want)
				break
			}
		}
	}
}

func TestEscapeLikePattern_LiteralMatch(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"kohaku", "kohaku"},
		{"100%", `100\%`},
		{"a_b", `a\_b`},
		{`a\b`, `a\\b`},
		{"koi koh", "koi koh"},
	}
	for _, tc := range cases {
		if got := escapeLikePattern(tc.in); got != tc.want {
			t.Errorf("escapeLikePattern(%q) = %q; want %q", tc.in, got, tc.want)
		}
	}
}
