package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/soroworks/soroforge/internal/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokenAllowsEdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		readOnly bool
		required api.Scope
		want     bool
	}{
		{name: "empty scope rejected", readOnly: false, required: "", want: false},
		{name: "uppercase read scope rejected", readOnly: false, required: "READ", want: false},
		{name: "trailing space write scope rejected", readOnly: false, required: "write ", want: false},
		{name: "public scope allowed for read-only token", readOnly: true, required: api.ScopePublic, want: true},
		{name: "read scope allowed for read-only token", readOnly: true, required: api.ScopeRead, want: true},
		{name: "write scope rejected for read-only token", readOnly: true, required: api.ScopeWrite, want: false},
		{name: "write scope allowed for read-write token", readOnly: false, required: api.ScopeWrite, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := api.NewToken("ci", "example-token-long-enough", tt.readOnly)
			assert.Equal(t, tt.want, token.Allows(tt.required))
		})
	}

	t.Run("zero token is read-write but rejects unknown scope", func(t *testing.T) {
		var zero api.Token
		assert.True(t, zero.Allows(api.ScopeWrite))
		assert.False(t, zero.Allows(""))
	})
}

func TestRateLimitEdgeCases(t *testing.T) {
	tests := []struct {
		name   string
		opts   api.RateLimitOptions
		calls  int
		status []int
	}{
		{
			name:   "zero rate disables limiting",
			opts:   api.RateLimitOptions{RequestsPerSecond: 0},
			calls:  2,
			status: []int{http.StatusOK, http.StatusOK},
		},
		{
			name:   "negative rate disables limiting",
			opts:   api.RateLimitOptions{RequestsPerSecond: -1},
			calls:  2,
			status: []int{http.StatusOK, http.StatusOK},
		},
		{
			name:   "non-positive burst uses default burst",
			opts:   api.RateLimitOptions{RequestsPerSecond: 0.000001, Burst: 0},
			calls:  2,
			status: []int{http.StatusOK, http.StatusOK},
		},
		{
			name:   "burst of one rejects the second request",
			opts:   api.RateLimitOptions{RequestsPerSecond: 0.000001, Burst: 1},
			calls:  2,
			status: []int{http.StatusOK, http.StatusTooManyRequests},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := api.RateLimit(tt.opts)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			}))

			for i := 0; i < tt.calls; i++ {
				req := httptest.NewRequest(http.MethodGet, "/v1/contracts", nil)
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)
				require.Equal(t, tt.status[i], rec.Code, "call %d", i+1)
				if tt.status[i] == http.StatusTooManyRequests {
					assert.NotEmpty(t, rec.Header().Get("Retry-After"))
				}
			}
		})
	}
}
