package main

import (
	"os"
	"testing"
	"time"

	"github.com/soroworks/soroforge/internal/store"
	"github.com/stretchr/testify/require"
)

func withClosedStdout(t *testing.T) {
	t.Helper()
	r, w, err := os.Pipe()
	require.NoError(t, err)
	require.NoError(t, r.Close())
	require.NoError(t, w.Close())

	orig := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = orig })
}

func TestPrintHistoryCSVReturnsFlushError(t *testing.T) {
	withClosedStdout(t)
	err := printHistoryCSV("counter", "testnet", []store.Deployment{
		{
			CreatedAt:      time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
			Action:         store.ActionDeploy,
			WasmHash:       "deadbeef",
			DeployerPubkey: "GABC",
			Ledger:         42,
			TxHash:         "tx1",
			Notes:          "initial",
		},
	})
	require.Error(t, err)
}

func TestPrintFailuresCSVReturnsFlushError(t *testing.T) {
	withClosedStdout(t)
	err := printFailuresCSV("counter", "testnet", []store.Attempt{
		{
			CreatedAt: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
			Action:    store.ActionDeploy,
			Stage:     store.AttemptSubmit,
			TxHash:    "tx1",
			Error:     "failed",
		},
	})
	require.Error(t, err)
}
