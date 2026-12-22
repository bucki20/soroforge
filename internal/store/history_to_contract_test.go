package store_test

import (
	"testing"
	"time"

	"github.com/soroworks/soroforge/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSnapshotContractToContract covers the snapshot-to-live conversion
// directly: every field must carry through unchanged (ids and timestamps
// included), and an incomplete record must surface through Validate on the
// converted contract rather than being silently repaired.
func TestSnapshotContractToContract(t *testing.T) {
	created := time.Date(2026, 2, 1, 9, 0, 0, 0, time.UTC)
	updated := created.Add(2 * time.Hour)

	tests := []struct {
		name    string
		in      store.SnapshotContract
		want    store.Contract
		wantErr string
	}{
		{
			name: "happy path preserves every field",
			in: store.SnapshotContract{
				ID:              7,
				Alias:           "counter",
				Network:         "testnet",
				ContractID:      "CTEST",
				CurrentWasmHash: "aaaa",
				CreatedAt:       created,
				UpdatedAt:       updated,
			},
			want: store.Contract{
				ID:              7,
				Alias:           "counter",
				Network:         "testnet",
				ContractID:      "CTEST",
				CurrentWasmHash: "aaaa",
				CreatedAt:       created,
				UpdatedAt:       updated,
			},
		},
		{
			name:    "zero value converts to zero contract and fails validation",
			in:      store.SnapshotContract{},
			want:    store.Contract{},
			wantErr: "alias is required",
		},
		{
			name: "missing contract id fails validation",
			in: store.SnapshotContract{
				ID:              8,
				Alias:           "token",
				Network:         "mainnet",
				CurrentWasmHash: "bbbb",
				CreatedAt:       created,
				UpdatedAt:       updated,
			},
			want: store.Contract{
				ID:              8,
				Alias:           "token",
				Network:         "mainnet",
				CurrentWasmHash: "bbbb",
				CreatedAt:       created,
				UpdatedAt:       updated,
			},
			wantErr: "contract_id is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.in.ToContract()
			assert.Equal(t, tt.want, got)
			assert.Nil(t, got.UntrackedAt)
			if tt.wantErr == "" {
				require.NoError(t, got.Validate())
			} else {
				require.ErrorContains(t, got.Validate(), tt.wantErr)
			}
		})
	}
}
