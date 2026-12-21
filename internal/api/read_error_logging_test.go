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

func TestReadEndpointsLogServerErrorsWithRequestID(t *testing.T) {
	cases := []struct {
		name    string
		path    string
		wantMsg string
	}{
		{"list contracts", "/v1/contracts", "list contracts failed"},
		{"history", "/v1/contracts/testnet/counter/history", "history failed"},
		{"status", "/v1/contracts/testnet/counter/status", "status failed"},
		{"status all", "/v1/contracts/testnet/status", "status all failed"},
		{"get deployment", "/v1/deployments/1", "get deployment failed"},
	}
	serverErr := errors.New("connect to testnet: dial tcp: connection refused")

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			router := newTestRouterWith(t, &fakeService{err: serverErr}, healthyReadiness{}, &buf)

			rec := do(t, router, http.MethodGet, tc.path, nil, nil)
			require.Equal(t, http.StatusInternalServerError, rec.Code)

			var errEntry, accessEntry map[string]any
			for _, entry := range logEntries(t, &buf) {
				if entry["level"] == "ERROR" {
					errEntry = entry
				}
				if entry["msg"] == "http request" {
					accessEntry = entry
				}
			}

			require.NotNil(t, errEntry, "a 500 must produce an error log line")
			require.NotNil(t, accessEntry, "a request must produce an access log line")
			assert.Equal(t, tc.wantMsg, errEntry["msg"])
			assert.Equal(t, serverErr.Error(), errEntry["error"])
			assert.NotEmpty(t, errEntry["request_id"])
			assert.Equal(t, accessEntry["request_id"], errEntry["request_id"],
				"the error log must share the access log's request ID")
		})
	}
}

func TestReadEndpointsDoNotLogClientErrorsAsServerErrors(t *testing.T) {
	paths := []string{
		"/v1/contracts",
		"/v1/contracts/testnet/counter/history",
		"/v1/contracts/testnet/counter/status",
		"/v1/contracts/testnet/status",
		"/v1/deployments/1",
	}
	clientErr := errors.New("contract counter is not tracked")

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			var buf bytes.Buffer
			router := newTestRouterWith(t, &fakeService{err: clientErr}, healthyReadiness{}, &buf)

			rec := do(t, router, http.MethodGet, path, nil, nil)
			require.Equal(t, http.StatusBadRequest, rec.Code)

			for _, entry := range logEntries(t, &buf) {
				assert.NotEqual(t, "ERROR", entry["level"],
					"a 4xx client error must not produce a server-error log line")
			}
		})
	}
}

// logEntries decodes every JSON line written to buf.
func logEntries(t *testing.T, buf *bytes.Buffer) []map[string]any {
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
