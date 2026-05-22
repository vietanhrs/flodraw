package realtime

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseOriginHost_AcceptsValidOrigins — well-formed full URL
// origins pass and return the host string.
func TestParseOriginHost_AcceptsValidOrigins(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"http://localhost:5173":       "localhost:5173",
		"https://app.flodraw.com":     "app.flodraw.com",
		"https://app.flodraw.com/":    "app.flodraw.com",
		"https://app.flodraw.com:443": "app.flodraw.com:443",
	}
	for in, want := range cases {
		got, err := parseOriginHost(in)
		require.NoError(t, err, "input: %q", in)
		require.Equal(t, want, got, "input: %q", in)
	}
}

// TestParseOriginHost_RejectsBadInput — this is the S3 regression set.
// Each entry used to slip past the old code (which fell back to "raw
// host" on parse failure) and could be interpreted by coder/websocket
// as an over-permissive pattern.
func TestParseOriginHost_RejectsBadInput(t *testing.T) {
	t.Parallel()
	bad := []string{
		"",                        // empty
		"localhost:5173",          // no scheme (used to pass — now rejected)
		"app.flodraw.local:5173",  // no scheme (used to pass — now rejected)
		"ftp://x.example",         // unsupported scheme
		"https://",                // empty host
		"https://example.com/a",   // path leaks
		"https://example.com?q=1", // query
		"https://example.com#h",   // fragment
		"https://*.example.com",   // wildcard
		"*.example.com",           // wildcard, no scheme
		"://x.example",            // missing scheme
	}
	for _, in := range bad {
		_, err := parseOriginHost(in)
		require.Error(t, err, "%q should be rejected", in)
	}
}

// TestValidatePublicOrigins_AggregatesEntries — the comma-separated
// list is split and each entry validated; one bad entry rejects the
// whole list so a misconfigured public-origin fails startup.
func TestValidatePublicOrigins_AggregatesEntries(t *testing.T) {
	t.Parallel()

	require.NoError(t,
		ValidatePublicOrigins("http://localhost:5173,https://app.flodraw.com"))
	require.NoError(t, ValidatePublicOrigins("  "), "blank list should pass (other validation catches empty PublicOrigin)")

	err := ValidatePublicOrigins("http://localhost:5173,*.evil.com")
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "evil"),
		"error should identify the offending entry, got: %v", err)
}

// TestOriginPatterns_DropsBadEntries — defence in depth: even if
// startup validation is skipped (e.g. future refactor), originPatterns
// itself silently drops anything that fails the strict parser instead
// of passing it through as a raw pattern.
func TestOriginPatterns_DropsBadEntries(t *testing.T) {
	t.Parallel()
	got := originPatterns([]string{
		"http://localhost:5173",
		"*.evil.com", // would have been admitted by the old code
		"https://app.flodraw.com",
		"  ",
	})
	assert.Equal(t, []string{"localhost:5173", "app.flodraw.com"}, got)
}

func TestOriginPatternsNilForEmptyInput(t *testing.T) {
	t.Parallel()
	assert.Nil(t, originPatterns(nil))
	assert.Nil(t, originPatterns([]string{}))
}
