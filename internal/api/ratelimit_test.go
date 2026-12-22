package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/soroworks/soroforge/internal/netcheck"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

type rateLimitTestService struct{ Service }

func (rateLimitTestService) CheckNetworks(context.Context) []netcheck.Result {
	return nil
}

func TestClientLimitersEvictIdleEntries(t *testing.T) {
	// A stream of distinct clients must not grow the map without bound.
	now := time.Unix(0, 0)
	limiters := newClientLimiters(rate.Limit(1), 1, func() time.Time { return now })

	for _, key := range []string{"a", "b", "c"} {
		allowed, _ := limiters.allow(key)
		require.True(t, allowed)
	}
	require.Len(t, limiters.limiters, 3)

	// Past the TTL, the next request triggers a sweep and every idle entry is
	// dropped before the map is consulted again.
	now = now.Add(limiterTTL + time.Minute)
	allowed, _ := limiters.allow("a")
	require.True(t, allowed)

	assert.Len(t, limiters.limiters, 1, "idle clients should have been evicted")
}

func TestClientLimitersDoesNotSweepOnEveryRequest(t *testing.T) {
	now := time.Unix(0, 0)
	limiters := newClientLimiters(rate.Limit(1), 1, func() time.Time { return now })

	allowed, _ := limiters.allow("a")
	require.True(t, allowed)

	// Just inside the sweep interval, an idle entry survives: walking the map
	// on every request would make the common path O(clients).
	now = now.Add(limiterSweepInterval - time.Second)
	limiters.allow("b")
	assert.Len(t, limiters.limiters, 2)
}

func TestClientLimitersDeniedRequestDoesNotConsumeFutureTokens(t *testing.T) {
	// Repeated over-limit requests must not push a client further into debt:
	// once the wait has passed, exactly one token is available again.
	limiters := newClientLimiters(rate.Limit(20), 1, time.Now)

	allowed, _ := limiters.allow("key")
	require.True(t, allowed)

	for i := 0; i < 5; i++ {
		denied, retryAfter := limiters.allow("key")
		require.False(t, denied)
		assert.Positive(t, retryAfter)
	}

	time.Sleep(75 * time.Millisecond)

	allowed, _ = limiters.allow("key")
	assert.True(t, allowed, "one refilled token should be enough after the bucket's debt was cancelled")
}

func TestClientKey(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		xff        []string
		trustProxy bool
		want       string
	}{
		{
			name:       "trust off ignores single XFF",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"203.0.113.9"},
			trustProxy: false,
			want:       "192.0.2.1",
		},
		{
			name:       "trust off ignores multi-hop XFF",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"1.1.1.1, 2.2.2.2"},
			trustProxy: false,
			want:       "192.0.2.1",
		},
		{
			name:       "trust on single XFF",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"203.0.113.9"},
			trustProxy: true,
			want:       "203.0.113.9",
		},
		{
			name:       "trust on uses rightmost over spoofed leftmost",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"1.1.1.1, 2.2.2.2"},
			trustProxy: true,
			want:       "2.2.2.2",
		},
		{
			name:       "trust on uses rightmost in three-entry list",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"203.0.113.9, 10.0.0.1, 10.0.0.2"},
			trustProxy: true,
			want:       "10.0.0.2",
		},
		{
			name:       "multiple XFF header lines use last line rightmost",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"1.1.1.1", "2.2.2.2, 3.3.3.3"},
			trustProxy: true,
			want:       "3.3.3.3",
		},
		{
			name:       "multiple XFF header lines skip trailing empty line",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"1.1.1.1, 2.2.2.2", " , \t "},
			trustProxy: true,
			want:       "2.2.2.2",
		},
		{
			name:       "multiple XFF header lines invalid rightmost falls back to RemoteAddr",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"1.1.1.1", "evil"},
			trustProxy: true,
			want:       "192.0.2.1",
		},
		{
			name:       "whitespace and empty entries ignored",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{" 1.1.1.1 , , \t 2.2.2.2 \t , "},
			trustProxy: true,
			want:       "2.2.2.2",
		},
		{
			name:       "missing XFF falls back to RemoteAddr",
			remoteAddr: "192.0.2.1:5555",
			xff:        nil,
			trustProxy: true,
			want:       "192.0.2.1",
		},
		{
			name:       "all-empty XFF falls back to RemoteAddr",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{" , \t , "},
			trustProxy: true,
			want:       "192.0.2.1",
		},
		{
			name:       "invalid rightmost falls back to RemoteAddr not leftmost",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"1.2.3.4, evil"},
			trustProxy: true,
			want:       "192.0.2.1",
		},
		{
			name:       "unknown token falls back to RemoteAddr",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"1.2.3.4, unknown"},
			trustProxy: true,
			want:       "192.0.2.1",
		},
		{
			name:       "hostname falls back to RemoteAddr",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"1.2.3.4, proxy.example.com"},
			trustProxy: true,
			want:       "192.0.2.1",
		},
		{
			name:       "invalid port falls back to RemoteAddr",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"1.2.3.4:99999"},
			trustProxy: true,
			want:       "192.0.2.1",
		},
		{
			name:       "bracketed IPv4 rejected and falls back to RemoteAddr",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"[1.2.3.4]"},
			trustProxy: true,
			want:       "192.0.2.1",
		},
		{
			name:       "control character in entry falls back to RemoteAddr",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"1.2.3.4, 2.2.2.2\x00"},
			trustProxy: true,
			want:       "192.0.2.1",
		},
		{
			name:       "newline in entry falls back to RemoteAddr",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"1.2.3.4, 2.2.2.2\n"},
			trustProxy: true,
			want:       "192.0.2.1",
		},
		{
			name:       "control character in IPv6 zone falls back to RemoteAddr",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"fe80::1%\x1b"},
			trustProxy: true,
			want:       "192.0.2.1",
		},
		{
			name:       "over-long entry falls back to RemoteAddr",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"fe80::1%" + strings.Repeat("a", 200)},
			trustProxy: true,
			want:       "192.0.2.1",
		},
		{
			name:       "ported IPv4 strips port",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"1.2.3.4:5678"},
			trustProxy: true,
			want:       "1.2.3.4",
		},
		{
			name:       "IPv6 bare",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"2001:0db8:0000:0000::1"},
			trustProxy: true,
			want:       "2001:db8::1",
		},
		{
			name:       "IPv6 bracketed without port",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"[2001:DB8::1]"},
			trustProxy: true,
			want:       "2001:db8::1",
		},
		{
			name:       "IPv6 bracketed with port",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"[::1]:1234"},
			trustProxy: true,
			want:       "::1",
		},
		{
			name:       "IPv4-mapped IPv6 unmaps to IPv4",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"::ffff:1.2.3.4"},
			trustProxy: true,
			want:       "1.2.3.4",
		},
		{
			name:       "IPv4-mapped IPv6 uppercase hex and port unmaps to IPv4",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"[::FFFF:0102:0304]:8080"},
			trustProxy: true,
			want:       "1.2.3.4",
		},
		{
			name:       "IPv6 zone identifier is stripped consistently",
			remoteAddr: "192.0.2.1:5555",
			xff:        []string{"[fe80::1%eth0]:1234"},
			trustProxy: true,
			want:       "fe80::1",
		},
		{
			name:       "bare RemoteAddr without port",
			remoteAddr: "192.0.2.2",
			trustProxy: false,
			want:       "192.0.2.2",
		},
		{
			name:       "IPv4-mapped IPv6 RemoteAddr normalizes to IPv4",
			remoteAddr: "[::ffff:192.0.2.1]:5555",
			trustProxy: false,
			want:       "192.0.2.1",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remoteAddr
			for _, v := range tc.xff {
				req.Header.Add("X-Forwarded-For", v)
			}
			assert.Equal(t, tc.want, clientKey(req, tc.trustProxy))
		})
	}

	// Ports on RemoteAddr are not part of the key: one client, one bucket.
	a := httptest.NewRequest(http.MethodGet, "/", nil)
	a.RemoteAddr = "192.0.2.2:1234"
	b := httptest.NewRequest(http.MethodGet, "/", nil)
	b.RemoteAddr = "192.0.2.2:9876"
	assert.Equal(t, clientKey(a, false), clientKey(b, false))
}

func TestRateLimitEndToEndSpoofedLeftmostXFFCannotBypass(t *testing.T) {
	router, err := NewRouter(Options{
		Service:   rateLimitTestService{},
		Tokens:    []Token{NewToken("ci", "0123456789abcdef", false)},
		Readiness: stubReadiness{},
		RateLimit: RateLimitOptions{
			RequestsPerSecond: 1,
			Burst:             2,
			TrustProxyHeaders: true,
		},
	})
	require.NoError(t, err)

	send := func(remoteAddr, xff string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/v1/networks", nil)
		req.RemoteAddr = remoteAddr
		if xff != "" {
			req.Header.Set("X-Forwarded-For", xff)
		}
		req.Header.Set("Authorization", "Bearer 0123456789abcdef")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// Client A rotates the left-most (client-controlled) XFF hop; the trusted
	// right-most hop stays 203.0.113.10 so all requests share one bucket.
	assert.Equal(t, http.StatusOK, send("10.0.0.1:1001", "198.51.100.1, 203.0.113.10").Code)
	assert.Equal(t, http.StatusOK, send("10.0.0.1:1002", "198.51.100.2, 203.0.113.10").Code)

	throttled := send("10.0.0.1:1003", "198.51.100.3, 203.0.113.10")
	assert.Equal(t, http.StatusTooManyRequests, throttled.Code)
	assert.NotEmpty(t, throttled.Header().Get("Retry-After"))

	// Equivalent IPv4-mapped IPv6 form maps to the same throttled bucket.
	mapped := send("10.0.0.1:1004", "198.51.100.4, ::ffff:203.0.113.10")
	assert.Equal(t, http.StatusTooManyRequests, mapped.Code)

	// Client B behind the same proxy has a different right-most XFF hop and
	// gets its own bucket.
	assert.Equal(t, http.StatusOK, send("10.0.0.1:1005", "198.51.100.1, 203.0.113.11").Code)
}

func TestRateLimitEndToEndTrustOffIgnoresXFF(t *testing.T) {
	router, err := NewRouter(Options{
		Service:   rateLimitTestService{},
		Tokens:    []Token{NewToken("ci", "0123456789abcdef", false)},
		Readiness: stubReadiness{},
		RateLimit: RateLimitOptions{
			RequestsPerSecond: 1,
			Burst:             1,
			TrustProxyHeaders: false,
		},
	})
	require.NoError(t, err)

	send := func(remoteAddr, xff string) int {
		req := httptest.NewRequest(http.MethodGet, "/v1/networks", nil)
		req.RemoteAddr = remoteAddr
		req.Header.Set("X-Forwarded-For", xff)
		req.Header.Set("Authorization", "Bearer 0123456789abcdef")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code
	}

	assert.Equal(t, http.StatusOK, send("192.0.2.50:1001", "198.51.100.1"))
	assert.Equal(t, http.StatusTooManyRequests, send("192.0.2.50:1002", "198.51.100.2"))
	assert.Equal(t, http.StatusOK, send("192.0.2.51:1001", "198.51.100.1"))
}
