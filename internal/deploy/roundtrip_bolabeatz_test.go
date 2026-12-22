package deploy_test

import (
	"encoding/json"
	"testing"

	"github.com/soroworks/soroforge/internal/deploy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNetworkStatusJSONRoundTrip(t *testing.T) {
	original := deploy.NetworkStatus{
		Network: "testnet",
		InSync:  true,
		Contracts: []deploy.StatusResult{{
			Alias:            "counter",
			Network:          "testnet",
			ContractID:       "C1",
			State:            deploy.StateInSync,
			ExpectedWasmHash: "aaa",
			ActualWasmHash:   "aaa",
			Detail:           "matches the ledger",
		}},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var got deploy.NetworkStatus
	require.NoError(t, json.Unmarshal(data, &got))
	assert.Equal(t, original, got)
}

func TestProgressEventJSONRoundTrip(t *testing.T) {
	original := deploy.ProgressEvent{
		Alias:   "counter",
		Network: "testnet",
		Step:    "create",
		Phase:   deploy.ProgressConfirmed,
		Hash:    "abc123",
		Ledger:  99,
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var got deploy.ProgressEvent
	require.NoError(t, json.Unmarshal(data, &got))
	assert.Equal(t, original, got)
}

func TestRestoreRequestJSONRoundTrip(t *testing.T) {
	original := deploy.RestoreRequest{
		Alias:   "counter",
		Network: "testnet",
		Notes:   "restore archived entries",
		DryRun:  true,
		Actor:   "cli",
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var got deploy.RestoreRequest
	require.NoError(t, json.Unmarshal(data, &got))
	want := original
	want.Actor = ""
	assert.Equal(t, want, got)
}

func TestTrackRequestJSONRoundTrip(t *testing.T) {
	original := deploy.TrackRequest{
		Alias:      "counter",
		Network:    "testnet",
		ContractID: "C1",
		Notes:      "adopt existing contract",
		DryRun:     true,
		GitCommit:  "abc1234",
		Actor:      "ci",
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var got deploy.TrackRequest
	require.NoError(t, json.Unmarshal(data, &got))
	want := original
	want.Actor = ""
	assert.Equal(t, want, got)
}
