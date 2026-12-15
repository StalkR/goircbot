package truncate

import (
	"testing"
	"unicode/utf8"
)

func TestString(t *testing.T) {
	tests := []struct {
		name string
		s    string
		max  int
		want string
	}{
		{name: "shorter than max", s: "hello", max: 10, want: "hello"},
		{name: "exact max", s: "hello", max: 5, want: "hello"},
		{name: "truncated", s: "hello world", max: 8, want: "hello..."},
		{name: "utf8 safe", s: "héllo wörld", max: 8, want: "héllo..."},
		{name: "small max", s: "hello", max: 3, want: "hel"},
		{name: "zero max", s: "hello", max: 0, want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := String(tc.s, tc.max)
			if got != tc.want {
				t.Errorf("String(%q, %d) = %q, want %q", tc.s, tc.max, got, tc.want)
			}
			if !utf8.ValidString(got) {
				t.Errorf("String(%q, %d) produced invalid UTF-8: %q", tc.s, tc.max, got)
			}
		})
	}
}
