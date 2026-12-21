package api_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/soroworks/soroforge/internal/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAsyncJobsOnDifferentNetworksDoNotBlockEachOther proves the job lock is
// keyed by network as well as alias: the same alias on two networks is two
// different contracts and may upgrade at the same time.
func TestAsyncJobsOnDifferentNetworksDoNotBlockEachOther(t *testing.T) {
	svc := newGatedService()
	router := newTestRouter(t, svc)

	first := submitAsync(t, router, "/v1/upgrade",
		map[string]any{"alias": "counter", "network": "testnet"})
	select {
	case <-svc.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the first job never reached the service")
	}

	second := submitAsync(t, router, "/v1/upgrade",
		map[string]any{"alias": "counter", "network": "mainnet"})

	// The second job is for a different network, so it must start without
	// waiting for the first to release its lock.
	select {
	case <-svc.started:
	case <-time.After(5 * time.Second):
		t.Fatal("a job for another network was blocked by the first job")
	}

	svc.release <- struct{}{}
	svc.release <- struct{}{}

	require.Equal(t, api.JobSucceeded, waitForJob(t, router, first.ID).State)
	require.Equal(t, api.JobSucceeded, waitForJob(t, router, second.ID).State)
	assert.Equal(t, 2, svc.maxConcurrent())
}

// TestAsyncEmptyNetworkUsesDefaultNetworkForLock proves an omitted network is
// resolved to the default before the lock key is built: a job that omits the
// network and one that names the default network target the same contract and
// must not overlap.
func TestAsyncEmptyNetworkUsesDefaultNetworkForLock(t *testing.T) {
	svc := newGatedService()
	router := newTestRouter(t, svc) // default network is testnet in tests

	first := submitAsync(t, router, "/v1/upgrade", map[string]any{"alias": "counter"})
	select {
	case <-svc.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the first job never reached the service")
	}

	second := submitAsync(t, router, "/v1/upgrade",
		map[string]any{"alias": "counter", "network": "testnet"})

	select {
	case <-svc.started:
		t.Fatal("the default-network job started while the first still held the lock")
	case <-time.After(100 * time.Millisecond):
	}

	queued := do(t, router, http.MethodGet, "/v1/jobs/"+second.ID, nil, nil)
	require.Equal(t, http.StatusOK, queued.Code)
	var body jobBody
	require.NoError(t, json.Unmarshal(queued.Body.Bytes(), &body))
	assert.Equal(t, api.JobQueued, body.State)

	svc.release <- struct{}{}
	select {
	case <-svc.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the queued job never started after the first finished")
	}
	svc.release <- struct{}{}

	require.Equal(t, api.JobSucceeded, waitForJob(t, router, first.ID).State)
	require.Equal(t, api.JobSucceeded, waitForJob(t, router, second.ID).State)
	assert.Equal(t, 1, svc.maxConcurrent())
}
