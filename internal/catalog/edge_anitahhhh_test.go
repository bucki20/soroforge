package catalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSoroVaultVersionsEdgeCases(t *testing.T) {
	tests := []struct {
		name      string
		handler   http.HandlerFunc
		ctx       func() context.Context
		wantErr   string
		wantCount int
	}{
		{
			name: "empty versions list",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"versions":[]}`))
			},
			ctx:       context.Background,
			wantCount: 0,
		},
		{
			name: "not found response",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"detail":"contract not found"}`))
			},
			ctx:     context.Background,
			wantErr: "404 Not Found",
		},
		{
			name: "invalid json response",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"versions":`))
			},
			ctx:     context.Background,
			wantErr: "decoding response",
		},
		{
			name: "canceled context",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"versions":[]}`))
			},
			ctx: func() context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx
			},
			wantErr: "sorovault:",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			t.Cleanup(srv.Close)

			versions, err := NewSoroVault(nil).Versions(tt.ctx(), srv.URL, "testnet", readerContractID)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, tt.wantErr)
				assert.Nil(t, versions)
				return
			}
			require.NoError(t, err)
			assert.Len(t, versions, tt.wantCount)
		})
	}
}
