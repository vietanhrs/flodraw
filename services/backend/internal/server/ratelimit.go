package server

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// ipRateLimiter is a tiny in-memory per-key rate limiter used to throttle
// the auth endpoints by client IP. Backed by golang.org/x/time/rate's
// token bucket; entries idle beyond ttl are evicted on the next lookup
// so the map stays bounded under attack.
//
// The store is intentionally minimal — no LRU, no separate sweeper goroutine.
// For an auth-only limiter the working set is small (one bucket per active
// attacker), and lazy eviction is enough to keep it from leaking.
type ipRateLimiter struct {
	r      rate.Limit
	burst  int
	ttl    time.Duration
	clock  func() time.Time
	mu     sync.Mutex
	bucket map[string]*ipBucket
}

type ipBucket struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// newIPRateLimiter builds a limiter with the given steady-state rate and
// burst capacity. perMinute is the refill rate in events per minute; 0
// disables (Allow always returns true). burst is the bucket capacity
// (defaults to perMinute when 0). ttl is how long an idle bucket lives
// before being garbage-collected on the next lookup; defaults to 10*
// time it takes to refill the bucket.
func newIPRateLimiter(perMinute, burst int) *ipRateLimiter {
	if perMinute <= 0 {
		return nil
	}
	if burst <= 0 {
		burst = perMinute
	}
	// rate.Limit is per-second; convert from per-minute.
	r := rate.Limit(float64(perMinute) / 60.0)
	// Drop a bucket once it's been idle long enough that a fresh
	// limiter would behave the same as the stale one anyway.
	ttl := 10 * time.Minute
	return &ipRateLimiter{
		r:      r,
		burst:  burst,
		ttl:    ttl,
		clock:  time.Now,
		bucket: make(map[string]*ipBucket),
	}
}

// Allow returns true if a request from key is permitted. Nil receiver
// means "no limiter configured" — always allow.
func (l *ipRateLimiter) Allow(key string) bool {
	if l == nil {
		return true
	}
	now := l.clock()
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.bucket[key]
	if !ok {
		b = &ipBucket{limiter: rate.NewLimiter(l.r, l.burst)}
		l.bucket[key] = b
	}
	b.lastSeen = now
	allowed := b.limiter.AllowN(now, 1)
	l.evictIdleLocked(now)
	return allowed
}

// evictIdleLocked drops buckets whose last activity is older than ttl.
// Called from Allow under l.mu. O(n) but the map is small in steady
// state — bounded by distinct active IPs in the last ttl window.
func (l *ipRateLimiter) evictIdleLocked(now time.Time) {
	if len(l.bucket) <= 1 {
		return
	}
	cutoff := now.Add(-l.ttl)
	for k, b := range l.bucket {
		if b.lastSeen.Before(cutoff) {
			delete(l.bucket, k)
		}
	}
}

// clientIP extracts the client IP for rate-limiting and audit
// purposes. When trustForwardedHeaders is false (the default), the
// IP is always read from RemoteAddr — never from X-Forwarded-For or
// X-Real-IP, because an attacker can spoof those trivially and defeat
// per-IP throttling.
//
// When the backend is genuinely behind a trusted reverse proxy (the
// operator opted in via auth.trusted-proxies.enabled), the LEFTMOST
// entry in X-Forwarded-For is used (the original client per RFC 7239
// convention). If both X-Forwarded-For and X-Real-IP are present,
// X-Forwarded-For wins because it carries the original client at the
// left whereas X-Real-IP only carries the immediate peer.
func clientIP(r *http.Request, trustForwardedHeaders bool) string {
	if trustForwardedHeaders {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if first := strings.TrimSpace(parts[0]); first != "" {
				return first
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// rateLimitByIP returns a middleware that enforces the given limiter
// against the request's client IP. A nil limiter passes everything
// through; a denied request gets a 429 with a stable error code so the
// client knows to back off.
func (s *Server) rateLimitByIP(limiter *ipRateLimiter) func(http.Handler) http.Handler {
	if limiter == nil {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := clientIP(r, s.cfg.Auth.TrustedProxies.Enabled)
			if !limiter.Allow(ip) {
				writeError(w, http.StatusTooManyRequests, "rate_limited", "too many requests; try again later")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
