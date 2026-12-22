package deploy

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewHTTPWebhookSender(t *testing.T) {
	tests := []struct {
		name         string
		client       *http.Client
		wantTimeout  time.Duration
		wantProvided bool
	}{
		{
			name:        "nil client gets timeout",
			wantTimeout: DefaultWebhookTimeout,
		},
		{
			name:         "provided client used as-is",
			client:       &http.Client{},
			wantProvided: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sender := NewHTTPWebhookSender(tc.client)
			require.NotNil(t, sender)
			if tc.wantProvided {
				assert.Same(t, tc.client, sender.client)
			} else {
				require.NotNil(t, sender.client)
				assert.Equal(t, tc.wantTimeout, sender.client.Timeout)
			}
		})
	}
}

func TestRedactWebhookURL(t *testing.T) {
	cases := map[string]string{
		"https://hooks.example.com/services/T0/B0/secret": "https://hooks.example.com",
		"https://example.com:8443/hook?token=secret#frag": "https://example.com:8443",
		"https://user:pass@example.com/hook":              "https://example.com",
		"not a url":                                       "<redacted webhook URL>",
		"://missing-scheme/secret":                        "<redacted webhook URL>",
	}
	for raw, want := range cases {
		t.Run(raw, func(t *testing.T) {
			assert.Equal(t, want, redactWebhookURL(raw))
		})
	}
}
