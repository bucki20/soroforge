package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHistoryRejectsUnknownFormat(t *testing.T) {
	_, configPath := migratedListHistoryStore(t)

	for _, args := range [][]string{
		{"history", "counter", "--config", configPath, "--format", "cvs"},
		{"history", "counter", "--config", configPath, "--failures", "--format", "cvs"},
	} {
		err := runHistoryIOCommandExpectError(t, args...)
		require.Error(t, err, "args %v", args)
		assert.Contains(t, err.Error(), "invalid --format value \"cvs\": expected table, csv, or json")
	}
}

func TestHistoryAcceptsKnownFormats(t *testing.T) {
	st, configPath := migratedListHistoryStore(t)
	seedListHistoryStore(t, st)

	for _, format := range []string{"table", "csv", "json"} {
		for _, failures := range []bool{false, true} {
			args := []string{"history", "counter", "--config", configPath, "--format", format}
			if failures {
				args = append(args, "--failures")
			}
			err := runHistoryIOCommandExpectError(t, args...)
			assert.NoError(t, err, "args %v", args)
		}
	}
}
