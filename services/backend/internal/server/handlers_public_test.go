package server

import (
	"strings"
	"testing"
)

// TestValidPublicSlug locks the S7 charset/length check down. The
// regression for parameterized SQL is defence in depth — even garbage
// is safe because the DB layer uses placeholders — but bouncing the
// obvious-junk cases avoids a needless roundtrip and keeps the
// reader-side contract explicit.
func TestValidPublicSlug(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   string
		want bool
	}{
		{"hello-world", true},
		{"x", true},
		{"123", true},
		{"a-b-c-123", true},

		{"", false},
		{"Hello", false},                  // uppercase not allowed
		{"hello_world", false},            // underscore not allowed
		{"hello world", false},            // space not allowed
		{"hello/world", false},            // slash not allowed
		{"hello.html", false},             // dot not allowed
		{"évidence", false},               // non-ASCII not allowed
		{"hello\nworld", false},           // newline not allowed
		{strings.Repeat("a", 101), false}, // > maxPublicSlugLen
	}

	for _, tc := range cases {
		if got := validPublicSlug(tc.in); got != tc.want {
			t.Errorf("validPublicSlug(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
