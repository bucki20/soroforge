package catalog_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/soroworks/soroforge/internal/catalog"
)

const contractID = "CCLV77FYLRJMBGTILTKVIM76SI6JY56H7KTT47HE26UF4F265UYRDSR4"

// A nil client uses DefaultTimeout; passing one lets a deploy reuse its own.
func ExampleNewSoroVault() {
	vault := catalog.NewSoroVault(nil)
	var registrar catalog.Registrar = vault
	fmt.Println(registrar == vault)
	// Output: true
}

func TestRegister(t *testing.T) {
	t.Parallel()

	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/contracts", r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))

		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{
		  "contract": {"contract_id": "` + contractID + `", "network": "testnet"},
		  "interface": {"functions": [{"name": "increment"}, {"name": "get"}]},
		  "created": true, "changed": true
		}`))
	}))
	defer srv.Close()

	got, err := catalog.NewSoroVault(nil).Register(context.Background(), srv.URL+"/", contractID)
	require.NoError(t, err)

	assert.Equal(t, map[string]any{"contract_id": contractID}, gotBody)
	assert.Equal(t, &catalog.Result{
		URL:       srv.URL + "/api/contracts/" + contractID + "?network=testnet",
		Created:   true,
		Changed:   true,
		Functions: 2,
	}, got)
}

func TestRegisterAlreadyKnownIs200(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"contract": {"network": "testnet"}, "interface": {"functions": []}}`))
	}))
	defer srv.Close()

	got, err := catalog.NewSoroVault(nil).Register(context.Background(), srv.URL, contractID)
	require.NoError(t, err)
	assert.False(t, got.Created)
	assert.False(t, got.Changed)
}

func TestRegisterSurfacesRegistryErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		status   int
		body     string
		contains string
	}{
		{"json error body", http.StatusNotFound, `{"error":"stellar: contract not found"}`, "contract not found"},
		{"no interface", http.StatusUnprocessableEntity, `{"error":"spec: no contractspecv0 section"}`, "contractspecv0"},
		{"opaque body", http.StatusBadGateway, `<html>`, "502"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			_, err := catalog.NewSoroVault(nil).Register(context.Background(), srv.URL, contractID)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.contains)
		})
	}
}

func TestRegisterUnreachable(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()

	_, err := catalog.NewSoroVault(nil).Register(context.Background(), url, contractID)
	assert.ErrorContains(t, err, "sorovault")
}

func TestResultJSONRoundTrip(t *testing.T) {
	t.Parallel()
	orig := catalog.Result{
		URL:       "https://sorovault.example/api/contracts/CCLV77FYLRJMBGTILTKVIM76SI6JY56H7KTT47HE26UF4F265UYRDSR4",
		Created:   true,
		Changed:   false,
		Functions: 5,
	}
	b, err := json.Marshal(orig)
	require.NoError(t, err)
	var got catalog.Result
	require.NoError(t, json.Unmarshal(b, &got))
	assert.Equal(t, orig, got)
}

func TestNewSoroVaultEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("nil client uses default and registers successfully", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"created":true,"changed":false,"interface":{"functions":[{}]}}`))
		}))
		defer srv.Close()

		sv := catalog.NewSoroVault(nil)
		require.NotNil(t, sv)
		res, err := sv.Register(context.Background(), srv.URL, contractID)
		require.NoError(t, err)
		assert.True(t, res.Created)
		assert.Equal(t, 1, res.Functions)
	})

	t.Run("custom client is used for requests", func(t *testing.T) {
		t.Parallel()
		var usedCustom bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "yes", r.Header.Get("X-Custom-Client"))
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"created":false,"changed":false,"interface":{"functions":[{},{}]}}`))
		}))
		defer srv.Close()

		customClient := &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				usedCustom = true
				clone := req.Clone(req.Context())
				clone.Header.Set("X-Custom-Client", "yes")
				return http.DefaultTransport.RoundTrip(clone)
			}),
		}
		res, err := catalog.NewSoroVault(customClient).Register(context.Background(), srv.URL, contractID)
		require.NoError(t, err)
		assert.True(t, usedCustom)
		assert.Equal(t, 2, res.Functions)
	})

	invalidCases := []struct {
		name        string
		registryURL string
		contractID  string
	}{
		{name: "empty registry URL", registryURL: "", contractID: contractID},
		{name: "malformed registry URL", registryURL: "://bad-url", contractID: contractID},
		{name: "empty contract ID", registryURL: "http://127.0.0.1:1", contractID: ""},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := catalog.NewSoroVault(nil).Register(context.Background(), tc.registryURL, tc.contractID)
			require.Error(t, err)
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
