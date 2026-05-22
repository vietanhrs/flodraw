package server

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestIPRateLimiter_AllowsUpToBurstThenDenies pins down the basic
// behaviour: a fresh limiter with burst=3 should allow exactly 3
// requests from one IP then deny.
func TestIPRateLimiter_AllowsUpToBurstThenDenies(t *testing.T) {
	t.Parallel()

	// 60/min so refill is ~1/s — slow enough that the bucket only
	// holds `burst` tokens during the test loop.
	limiter := newIPRateLimiter(60, 3)
	require.NotNil(t, limiter)

	for i := 0; i < 3; i++ {
		require.True(t, limiter.Allow("1.2.3.4"), "request %d should be allowed within burst", i+1)
	}
	require.False(t, limiter.Allow("1.2.3.4"), "request beyond burst should be denied")

	// A different IP gets its own bucket.
	require.True(t, limiter.Allow("9.9.9.9"), "second IP must not share the first IP's bucket")
}

// TestIPRateLimiter_NilSafe — perMinute=0 (or burst=0) disables the
// limiter; Allow on a nil receiver should pass everything through so
// the middleware can be wired without a config gate.
func TestIPRateLimiter_NilSafe(t *testing.T) {
	t.Parallel()

	require.Nil(t, newIPRateLimiter(0, 5), "perMinute=0 must produce nil limiter")
	var nilLimiter *ipRateLimiter
	require.True(t, nilLimiter.Allow("1.2.3.4"))
}

// TestClientIP_DefaultsToRemoteAddr — without TrustedProxies.Enabled,
// the X-Forwarded-For header is ignored so an attacker can't spoof a
// fresh per-IP rate-limit bucket by setting their own forwarded header.
func TestClientIP_DefaultsToRemoteAddr(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest("POST", "/v1/auth/login", nil)
	req.RemoteAddr = "10.0.0.1:5555"
	req.Header.Set("X-Forwarded-For", "203.0.113.1")
	req.Header.Set("X-Real-IP", "203.0.113.2")

	require.Equal(t, "10.0.0.1", clientIP(req, false),
		"untrusted forwarded headers must be ignored — XFF spoofing would defeat per-IP rate limiting")
}

// TestClientIP_TrustedProxyHonorsForwardedHeader — when the operator
// opts in (auth.trusted-proxies.enabled=true), the leftmost
// X-Forwarded-For entry is honored.
func TestClientIP_TrustedProxyHonorsForwardedHeader(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest("POST", "/v1/auth/login", nil)
	req.RemoteAddr = "10.0.0.1:5555"
	req.Header.Set("X-Forwarded-For", "203.0.113.1, 10.0.0.99")

	require.Equal(t, "203.0.113.1", clientIP(req, true))
}
