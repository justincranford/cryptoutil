// Copyright (c) 2025-2026 Justin Cranford.
//
//

package businesslogic

import (
	"context"
	"testing"
	"time"

	googleUuid "github.com/google/uuid"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite" // CGO-free SQLite driver

	cryptoutilAppsFrameworkServiceConfig "cryptoutil/internal/apps-framework/service/config"
	cryptoutilAppsFrameworkServiceServerRepository "cryptoutil/internal/apps-framework/service/server/repository"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

func TestSessionManager_StartCleanupTask_CleansExpiredSessions(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	config := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		BrowserSessionAlgorithm:  string(cryptoutilSharedMagic.SessionAlgorithmOPAQUE),
		ServiceSessionAlgorithm:  string(cryptoutilSharedMagic.SessionAlgorithmOPAQUE),
		BrowserSessionExpiration: cryptoutilSharedMagic.HoursPerDay * time.Hour,
		ServiceSessionExpiration: cryptoutilSharedMagic.GitRecentActivityDays * cryptoutilSharedMagic.HoursPerDay * time.Hour,
		SessionIdleTimeout:       2 * time.Hour,
		SessionCleanupInterval:   cryptoutilSharedMagic.JoseJAMaxMaterials * time.Millisecond, // Very short for testing
	}

	sm := newSessionManagerForTest(db, nil, config)
	err := sm.Initialize(context.Background())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())

	// Issue an expired session
	userID := googleUuid.Must(googleUuid.NewV7()).String()
	tenantID := googleUuid.Must(googleUuid.NewV7())
	realmID := googleUuid.Must(googleUuid.NewV7())

	token, err := sm.IssueBrowserSession(ctx, userID, tenantID, realmID)
	require.NoError(t, err)
	require.NotEmpty(t, token)

	// Expire the session immediately
	expiredTime := time.Now().UTC().Add(-1 * time.Hour)
	updateErr := sm.db.Model(&cryptoutilAppsFrameworkServiceServerRepository.BrowserSession{}).
		Where("user_id = ?", userID).
		Update("expiration", expiredTime).
		Error
	require.NoError(t, updateErr)

	// Start cleanup task in background
	go sm.StartCleanupTask(ctx)

	// Poll until the cleanup task removes the expired session (robust under parallel load).
	require.Eventually(t, func() bool {
		var count int64
		sm.db.Model(&cryptoutilAppsFrameworkServiceServerRepository.BrowserSession{}).
			Where("user_id = ?", userID).
			Count(&count)

		return count == 0
	}, cryptoutilSharedMagic.TLSTestEndEntityCertValidity30Days*time.Second, cryptoutilSharedMagic.JoseJAMaxMaterials*time.Millisecond, "Expired session should be cleaned up by background task")

	// Cancel context to stop the task.
	cancel()
}

// TestSessionManager_ServiceSession_JWS_FullCycle tests service session JWS full lifecycle.
func TestSessionManager_ServiceSession_JWS_FullCycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		jwsAlg string
	}{
		{cryptoutilSharedMagic.DefaultBrowserSessionJWSAlgorithm, cryptoutilSharedMagic.SessionJWSAlgorithmRS256},
		{cryptoutilSharedMagic.JoseAlgRS384, cryptoutilSharedMagic.SessionJWSAlgorithmRS384},
		{cryptoutilSharedMagic.JoseAlgRS512, cryptoutilSharedMagic.SessionJWSAlgorithmRS512},
		{cryptoutilSharedMagic.JoseAlgES256, cryptoutilSharedMagic.SessionJWSAlgorithmES256},
		{cryptoutilSharedMagic.JoseAlgES384, cryptoutilSharedMagic.SessionJWSAlgorithmES384},
		{cryptoutilSharedMagic.JoseAlgES512, cryptoutilSharedMagic.SessionJWSAlgorithmES512},
		{cryptoutilSharedMagic.JoseAlgEdDSA, cryptoutilSharedMagic.SessionJWSAlgorithmEdDSA},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := setupTestDB(t)
			config := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
				BrowserSessionAlgorithm:    string(cryptoutilSharedMagic.SessionAlgorithmOPAQUE),
				ServiceSessionAlgorithm:    string(cryptoutilSharedMagic.SessionAlgorithmJWS),
				BrowserSessionExpiration:   cryptoutilSharedMagic.HoursPerDay * time.Hour,
				ServiceSessionExpiration:   cryptoutilSharedMagic.GitRecentActivityDays * cryptoutilSharedMagic.HoursPerDay * time.Hour,
				SessionIdleTimeout:         2 * time.Hour,
				SessionCleanupInterval:     time.Hour,
				ServiceSessionJWSAlgorithm: tt.jwsAlg,
			}

			sm := newSessionManagerForTest(db, nil, config)
			err := sm.Initialize(context.Background())
			require.NoError(t, err)

			ctx := context.Background()
			clientID := googleUuid.Must(googleUuid.NewV7()).String()
			tenantID := googleUuid.Must(googleUuid.NewV7())
			realmID := googleUuid.Must(googleUuid.NewV7())

			// Issue
			token, err := sm.IssueServiceSession(ctx, clientID, tenantID, realmID)
			require.NoError(t, err)
			require.NotEmpty(t, token)

			// Validate
			session, err := sm.ValidateServiceSession(ctx, token)
			require.NoError(t, err)
			require.NotNil(t, session)

			// Validate again (should update last_activity)
			session2, err := sm.ValidateServiceSession(ctx, token)
			require.NoError(t, err)
			require.NotNil(t, session2)
		})
	}
}

// TestSessionManager_ServiceSession_JWE_FullCycle tests service session JWE full lifecycle.
func TestSessionManager_ServiceSession_JWE_FullCycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		jweAlg string
	}{
		{testDirA256GCM, cryptoutilSharedMagic.SessionJWEAlgorithmDirA256GCM},
		{"A256GCMKW", cryptoutilSharedMagic.SessionJWEAlgorithmA256GCMKWA256GCM},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := setupTestDB(t)
			config := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
				BrowserSessionAlgorithm:    string(cryptoutilSharedMagic.SessionAlgorithmOPAQUE),
				ServiceSessionAlgorithm:    string(cryptoutilSharedMagic.SessionAlgorithmJWE),
				BrowserSessionExpiration:   cryptoutilSharedMagic.HoursPerDay * time.Hour,
				ServiceSessionExpiration:   cryptoutilSharedMagic.GitRecentActivityDays * cryptoutilSharedMagic.HoursPerDay * time.Hour,
				SessionIdleTimeout:         2 * time.Hour,
				SessionCleanupInterval:     time.Hour,
				ServiceSessionJWEAlgorithm: tt.jweAlg,
			}

			sm := newSessionManagerForTest(db, nil, config)
			err := sm.Initialize(context.Background())
			require.NoError(t, err)

			ctx := context.Background()
			clientID := googleUuid.Must(googleUuid.NewV7()).String()
			tenantID := googleUuid.Must(googleUuid.NewV7())
			realmID := googleUuid.Must(googleUuid.NewV7())

			// Issue
			token, err := sm.IssueServiceSession(ctx, clientID, tenantID, realmID)
			require.NoError(t, err)
			require.NotEmpty(t, token)

			// Validate
			session, err := sm.ValidateServiceSession(ctx, token)
			require.NoError(t, err)
			require.NotNil(t, session)
		})
	}
}

// TestSessionManager_CleanupServiceSessions tests cleanup of expired service sessions.
func TestSessionManager_CleanupServiceSessions(t *testing.T) {
	t.Parallel()

	db := setupTestDB(t)
	config := &cryptoutilAppsFrameworkServiceConfig.ServiceFrameworkServerSettings{
		BrowserSessionAlgorithm:  string(cryptoutilSharedMagic.SessionAlgorithmOPAQUE),
		ServiceSessionAlgorithm:  string(cryptoutilSharedMagic.SessionAlgorithmOPAQUE),
		BrowserSessionExpiration: cryptoutilSharedMagic.HoursPerDay * time.Hour,
		ServiceSessionExpiration: cryptoutilSharedMagic.GitRecentActivityDays * cryptoutilSharedMagic.HoursPerDay * time.Hour,
		SessionIdleTimeout:       2 * time.Hour,
		SessionCleanupInterval:   time.Hour,
	}

	sm := newSessionManagerForTest(db, nil, config)
	err := sm.Initialize(context.Background())
	require.NoError(t, err)

	ctx := context.Background()

	// Issue service session
	clientID := googleUuid.Must(googleUuid.NewV7()).String()
	tenantID := googleUuid.Must(googleUuid.NewV7())
	realmID := googleUuid.Must(googleUuid.NewV7())

	token, err := sm.IssueServiceSession(ctx, clientID, tenantID, realmID)
	require.NoError(t, err)
	require.NotEmpty(t, token)

	// Manually expire the session
	expiredTime := time.Now().UTC().Add(-1 * time.Hour)
	updateErr := sm.db.Model(&cryptoutilAppsFrameworkServiceServerRepository.ServiceSession{}).
		Where("client_id = ?", clientID).
		Update("expiration", expiredTime).
		Error
	require.NoError(t, updateErr)

	// Run cleanup
	cleanupErr := sm.CleanupExpiredSessions(ctx)
	require.NoError(t, cleanupErr)

	// Session should be cleaned up
	var count int64
	sm.db.Model(&cryptoutilAppsFrameworkServiceServerRepository.ServiceSession{}).
		Where("client_id = ?", clientID).
		Count(&count)
	require.Equal(t, int64(0), count, "Expired service session should be cleaned up")
}
