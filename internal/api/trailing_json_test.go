package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/soroworks/soroforge/internal/deploy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// postRawBody sends body to path with the test token, without re-encoding it.
func postRawBody(t *testing.T, router http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestRequestBodiesRejectTrailingJSON(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"second object", `{"alias":"counter"}{"alias":"other"}`},
		{"second array", `{"alias":"counter"}[1]`},
		{"trailing null", `{"alias":"counter"}null`},
		{"trailing garbage", `{"alias":"counter"} not-json`},
	}
	routes := []struct {
		name string
		path string
	}{
		{"deploy", "/v1/deploy"},
		{"upgrade", "/v1/upgrade"},
		{"track", "/v1/track"},
	}

	for _, route := range routes {
		for _, tt := range tests {
			t.Run(route.name+"/"+tt.name, func(t *testing.T) {
				svc := &fakeService{
					deployResult:  &deploy.DeployResult{Alias: "counter"},
					upgradeResult: &deploy.UpgradeResult{Alias: "counter"},
				}
				router := newTestRouter(t, svc)

				// Every route requires alias and track requires contract_id, but
				// the body shape does not matter here: trailing data must be
				// rejected before the request reaches the service.
				body := tt.body
				if route.name == "track" {
					body = strings.Replace(body, `{"alias":"counter"}`, `{"alias":"counter","contract_id":"C123"}`, 1)
				}

				rec := postRawBody(t, router, route.path, body)

				assert.Equal(t, http.StatusBadRequest, rec.Code)
				assert.Zero(t, svc.calls, "a body with trailing data must not reach the service")

				var payload map[string]string
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
				assert.Contains(t, payload["error"], "invalid request body")
			})
		}
	}
}

func TestRequestBodiesAllowWhitespaceAfterJSON(t *testing.T) {
	svc := &fakeService{
		deployResult:  &deploy.DeployResult{Alias: "counter"},
		upgradeResult: &deploy.UpgradeResult{Alias: "counter"},
	}
	router := newTestRouter(t, svc)

	rec := postRawBody(t, router, "/v1/deploy", `{"alias":"counter"}`+" \n\t\r")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, 1, svc.calls)
}
