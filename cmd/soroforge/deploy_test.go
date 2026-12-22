// Copyright 2026 SoroForge contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunBuildKeepsStdoutForDeployResult(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("build commands require sh")
	}

	for _, tc := range []struct {
		name    string
		command string
		wantErr bool
	}{
		{"success", "echo compiling; echo warning >&2", false},
		{"failure", "echo compiling; echo warning >&2; exit 1", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := newDeployCmd()
			cmd.SetContext(t.Context())
			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)

			err := runBuild(cmd, t.TempDir(), "counter", tc.command)
			if tc.wantErr {
				require.ErrorContains(t, err, "build counter")
			} else {
				require.NoError(t, err)
			}
			assert.Empty(t, stdout.String(), "build logs would corrupt deploy --json")
			assert.Contains(t, stderr.String(), "compiling")
			assert.Contains(t, stderr.String(), "warning")
		})
	}
}
