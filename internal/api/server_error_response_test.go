package api_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestServerErrorsDoNotLeakInternalDetails proves that a 5xx response never
// carries the underlying error text — database or RPC details belong in the
// server log, matched to the response by its request ID.
func TestServerErrorsDoNotLeakInternalDetails(t *testing.T) {
	internalErr := errors.New("connect to testnet: dial tcp 10.0.0.5:8000: connection refused")
	cases := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"deploy", http.MethodPost, "/v1/deploy", map[string]any{"alias": "counter"}},
		{"upgrade", http.MethodPost, "/v1/upgrade", map[string]any{"alias": "counter"}},
		{"track", http.MethodPost, "/v1/track", map[string]any{"alias": "counter", "contract_id": "C123"}},
		{"list contracts", http.MethodGet, "/v1/contracts", nil},
		{"history", http.MethodGet, "/v1/contracts/testnet/counter/history", nil},
		{"status", http.MethodGet, "/v1/contracts/testnet/counter/status", nil},
		{"status all", http.MethodGet, "/v1/contracts/testnet/status", nil},
		{"get deployment", http.MethodGet, "/v1/deployments/1", nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			router := newTestRouterWith(t, &fakeService{err: internalErr}, healthyReadiness{}, &buf)

			rec := do(t, router, tc.method, tc.path, tc.body, nil)
			require.Equal(t, http.StatusInternalServerError, rec.Code)

			var body map[string]string
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			message := body["error"]
			assert.Contains(t, message, "internal server error")
			assert.NotContains(t, message, internalErr.Error())
			assert.NotContains(t, message, "10.0.0.5")
			assert.NotContains(t, message, "connection refused")

			var errEntry, accessEntry map[string]any
			for _, entry := range decodeServerErrorLogEntries(t, &buf) {
				if entry["level"] == "ERROR" {
					errEntry = entry
				}
				if entry["msg"] == "http request" {
					accessEntry = entry
				}
			}

			require.NotNil(t, errEntry, "a 500 must log the full error")
			require.NotNil(t, accessEntry, "a request must produce an access log line")
			assert.Equal(t, internalErr.Error(), errEntry["error"])
			reqID, _ := errEntry["request_id"].(string)
			require.NotEmpty(t, reqID)
			assert.Equal(t, accessEntry["request_id"], reqID,
				"the error log must share the access log's request ID")
			assert.Contains(t, message, reqID,
				"the response must include the request ID to correlate with the log")
		})
	}
}

// TestClientErrorsStillReturnTheirDetail guards the other side of the split:
// a 4xx is the caller's fault and keeps the message that explains it.
func TestClientErrorsStillReturnTheirDetail(t *testing.T) {
	clientErr := errors.New(`unknown network "staging"`)
	cases := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"deploy", http.MethodPost, "/v1/deploy", map[string]any{"alias": "counter"}},
		{"upgrade", http.MethodPost, "/v1/upgrade", map[string]any{"alias": "counter"}},
		{"track", http.MethodPost, "/v1/track", map[string]any{"alias": "counter", "contract_id": "C123"}},
		{"list contracts", http.MethodGet, "/v1/contracts", nil},
		{"history", http.MethodGet, "/v1/contracts/testnet/counter/history", nil},
		{"status", http.MethodGet, "/v1/contracts/testnet/counter/status", nil},
		{"status all", http.MethodGet, "/v1/contracts/testnet/status", nil},
		{"get deployment", http.MethodGet, "/v1/deployments/1", nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := newTestRouter(t, &fakeService{err: clientErr})

			rec := do(t, router, tc.method, tc.path, tc.body, nil)
			require.Equal(t, http.StatusBadRequest, rec.Code)

			var body map[string]string
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, clientErr.Error(), body["error"])
		})
	}
}

func decodeServerErrorLogEntries(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()

	raw := strings.TrimSpace(buf.String())
	if raw == "" {
		return nil
	}
	lines := strings.Split(raw, "\n")
	entries := make([]map[string]any, 0, len(lines))
	for _, line := range lines {
		var entry map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &entry),
			"log line is not JSON: %s", line)
		entries = append(entries, entry)
	}
	return entries
}
