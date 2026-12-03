//go:build !integration

// Copyright (c) 2025-2026 Justin Cranford.
package server

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestAuthzServer_SharedLifecycle verifies the TestMain server is started on both listeners.
func TestAuthzServer_SharedLifecycle(t *testing.T) {
	t.Parallel()

	requireTestSetup(t)
	require.NotNil(t, testIntegrationServer)
	require.Greater(t, testServer.PublicPort(), 0, "public port should be bound")
	require.Greater(t, testServer.AdminPort(), 0, "admin port should be bound")
}
