// Copyright (c) 2025-2026 Justin Cranford.
package e2e

import (
	"context"
	"sync"
	"testing"
	"time"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	googleUuid "github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	cryptoutilIdentityDomain "cryptoutil/internal/apps/identity/domain"
	cryptoutilIdentityJobs "cryptoutil/internal/apps/identity/jobs"
	cryptoutilIdentityRotation "cryptoutil/internal/apps/identity/rotation"
)

var rotationCleanupMu sync.Mutex

// TestCompleteRotationLifecycle verifies end-to-end rotation flow:
// 1. Create client with version 1 secret
// 2. Rotate to version 2 (24h grace period)
// 3. Wait for expiration + cleanup
// 4. Rotate to version 3 (24h grace period)
// 5. Verify versions 1 (expired), 2 (active), 3 (active).
func TestCompleteRotationLifecycle(t *testing.T) {
	t.Parallel()

	rotationCleanupMu.Lock()
	defer rotationCleanupMu.Unlock()

	ctx := context.Background()
	db := setupTestDB(t)
	rotationService := cryptoutilIdentityRotation.NewSecretRotationService(db)
	gracePeriod := cryptoutilSharedMagic.HoursPerDay * time.Hour

	// Step 1: Create client with version 1 secret
	client := createTestClient(t, db, "lifecycle-client")
	_ = createTestSecret(t, db, client.ID, 1, time.Now().UTC().Add(cryptoutilSharedMagic.HMACSHA384KeySize*time.Hour))

	// Verify: 1 active secret (version 1)
	activeSecrets, err := rotationService.GetActiveSecretVersions(ctx, client.ID)
	require.NoError(t, err)
	require.Len(t, activeSecrets, 1)
	require.Equal(t, 1, activeSecrets[0].Version)

	// Step 2: Rotate to version 2 (24h grace period)
	result, err := rotationService.RotateClientSecret(ctx, client.ID, gracePeriod, "admin", "manual rotation")
	require.NoError(t, err)
	require.NotNil(t, result)

	// Verify: 2 active secrets (version 1 + version 2)
	activeSecrets, err = rotationService.GetActiveSecretVersions(ctx, client.ID)
	require.NoError(t, err)
	require.Len(t, activeSecrets, 2)
	require.Equal(t, 2, activeSecrets[0].Version) // DESC order (highest first)
	require.Equal(t, 1, activeSecrets[1].Version)

	// Step 3: Simulate expiration by setting version 1 expires_at in past
	// Re-query secret1 to get current database state before updating
	var secret1Fresh cryptoutilIdentityDomain.ClientSecretVersion

	err = db.Where("client_id = ? AND version = ?", client.ID, 1).First(&secret1Fresh).Error
	require.NoError(t, err)

	secret1Fresh.ExpiresAt = timePtr(time.Now().UTC().Add(-1 * time.Hour))
	err = db.Save(&secret1Fresh).Error
	require.NoError(t, err)

	// Run cleanup job (should revoke version 1)
	revokedCount, err := cryptoutilIdentityJobs.CleanupExpiredSecrets(ctx, db)
	require.NoError(t, err)
	require.EqualValues(t, 1, revokedCount)

	// Verify: 1 active secret (version 2), 1 revoked (version 1)
	activeSecrets, err = rotationService.GetActiveSecretVersions(ctx, client.ID)
	require.NoError(t, err)
	require.Len(t, activeSecrets, 1)
	require.Equal(t, 2, activeSecrets[0].Version)

	// Verify version 1 status is expired (not revoked - cleanup marks as expired)
	var expiredSecret cryptoutilIdentityDomain.ClientSecretVersion

	err = db.Where("client_id = ? AND version = ?", client.ID, 1).First(&expiredSecret).Error
	require.NoError(t, err)
	require.Equal(t, cryptoutilIdentityDomain.SecretStatusExpired, expiredSecret.Status)

	// Step 4: Rotate to version 3 (24h grace period)
	result, err = rotationService.RotateClientSecret(ctx, client.ID, gracePeriod, "admin", "second rotation")
	require.NoError(t, err)
	require.NotNil(t, result)

	// Verify: 2 active secrets (version 2 + version 3), 1 revoked (version 1)
	activeSecrets, err = rotationService.GetActiveSecretVersions(ctx, client.ID)
	require.NoError(t, err)
	require.Len(t, activeSecrets, 2)
	require.Equal(t, 3, activeSecrets[0].Version)
	require.Equal(t, 2, activeSecrets[1].Version)
}

// TestMultiClientConcurrentRotation verifies no race conditions when rotating multiple clients concurrently:
// 1. Create 5 clients concurrently
// 2. Rotate all 5 concurrently
// 3. Verify each client has 2 active secrets
// 4. Verify no race conditions.
func TestMultiClientConcurrentRotation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := setupTestDB(t)
	rotationService := cryptoutilIdentityRotation.NewSecretRotationService(db)
	gracePeriod := cryptoutilSharedMagic.HoursPerDay * time.Hour
	clientCount := cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries

	// Step 1: Create 5 clients concurrently
	clients := make([]*cryptoutilIdentityDomain.Client, clientCount)
	for i := 0; i < clientCount; i++ {
		clients[i] = createTestClient(t, db, googleUuid.NewString())
		createTestSecret(t, db, clients[i].ID, 1, time.Now().UTC().Add(cryptoutilSharedMagic.HMACSHA384KeySize*time.Hour))
	}

	// Step 2: Rotate all 5 clients concurrently
	errChan := make(chan error, clientCount)

	for i := 0; i < clientCount; i++ {
		clientID := clients[i].ID

		go func() {
			_, err := rotationService.RotateClientSecret(ctx, clientID, gracePeriod, "admin", "concurrent rotation")
			errChan <- err
		}()
	}

	// Wait for all rotations to complete
	for i := 0; i < clientCount; i++ {
		err := <-errChan
		require.NoError(t, err)
	}

	// Step 3: Verify each client has 2 active secrets
	for i := 0; i < clientCount; i++ {
		activeSecrets, err := rotationService.GetActiveSecretVersions(ctx, clients[i].ID)
		require.NoError(t, err)
		require.Len(t, activeSecrets, 2, "Client %d should have 2 active secrets", i)
		require.Equal(t, 2, activeSecrets[0].Version) // DESC order
		require.Equal(t, 1, activeSecrets[1].Version)
	}
}

// TestGracePeriodOverlap verifies overlapping grace periods:
// 1. Rotate client A (24h grace)
// 2. 12 hours later: rotate client A again (24h grace)
// 3. Verify 3 active secrets for 12 hours
// 4. Verify cleanup removes oldest secret after 24h.
func TestGracePeriodOverlap(t *testing.T) {
	t.Parallel()

	rotationCleanupMu.Lock()
	defer rotationCleanupMu.Unlock()

	ctx := context.Background()
	db := setupTestDB(t)
	rotationService := cryptoutilIdentityRotation.NewSecretRotationService(db)
	gracePeriod := cryptoutilSharedMagic.HoursPerDay * time.Hour

	// Step 1: Create client with version 1 secret
	client := createTestClient(t, db, "overlap-client")
	createTestSecret(t, db, client.ID, 1, time.Now().UTC().Add(cryptoutilSharedMagic.HMACSHA384KeySize*time.Hour))

	// Rotate to version 2 (24h grace)
	_, err := rotationService.RotateClientSecret(ctx, client.ID, gracePeriod, "admin", "first rotation")
	require.NoError(t, err)

	// Verify: 2 active secrets (version 1 + version 2)
	activeSecrets, err := rotationService.GetActiveSecretVersions(ctx, client.ID)
	require.NoError(t, err)
	require.Len(t, activeSecrets, 2)

	// Step 2: Simulate 12 hours later by adjusting version 1 expiration
	var secret1 cryptoutilIdentityDomain.ClientSecretVersion

	err = db.Where("client_id = ? AND version = ?", client.ID, 1).First(&secret1).Error
	require.NoError(t, err)

	secret1.ExpiresAt = timePtr(time.Now().UTC().Add(cryptoutilSharedMagic.HashPrefixLength * time.Hour)) // 12h remaining
	err = db.Save(&secret1).Error
	require.NoError(t, err)

	// Rotate to version 3 (24h grace)
	_, err = rotationService.RotateClientSecret(ctx, client.ID, gracePeriod, "admin", "second rotation")
	require.NoError(t, err)

	// Step 3: Verify 3 active secrets (overlap period)
	activeSecrets, err = rotationService.GetActiveSecretVersions(ctx, client.ID)
	require.NoError(t, err)
	require.Len(t, activeSecrets, 3)
	require.Equal(t, 3, activeSecrets[0].Version)
	require.Equal(t, 2, activeSecrets[1].Version)
	require.Equal(t, 1, activeSecrets[2].Version)

	// Step 4: Simulate version 1 expiration (set expires_at in past)
	secret1.ExpiresAt = timePtr(time.Now().UTC().Add(-1 * time.Hour))
	err = db.Save(&secret1).Error
	require.NoError(t, err)

	// Run cleanup (should revoke version 1)
	revokedCount, err := cryptoutilIdentityJobs.CleanupExpiredSecrets(ctx, db)
	require.NoError(t, err)
	require.EqualValues(t, 1, revokedCount)

	// Verify: 2 active secrets (version 2 + version 3), 1 revoked (version 1)
	activeSecrets, err = rotationService.GetActiveSecretVersions(ctx, client.ID)
	require.NoError(t, err)
	require.Len(t, activeSecrets, 2)
	require.Equal(t, 3, activeSecrets[0].Version)
	require.Equal(t, 2, activeSecrets[1].Version)
}

// setupTestDB returns the TestMain-shared in-memory SQLite database.
func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	return testDB
}

// createTestClient creates test client with unique ClientID.
func createTestClient(t *testing.T, db *gorm.DB, name string) *cryptoutilIdentityDomain.Client {
	t.Helper()

	client := &cryptoutilIdentityDomain.Client{
		ID:            googleUuid.Must(googleUuid.NewV7()),
		ClientID:      googleUuid.Must(googleUuid.NewV7()).String(),
		Name:          name,
		AllowedScopes: []string{cryptoutilSharedMagic.ScopeRead, cryptoutilSharedMagic.ScopeWrite},
	}

	err := db.Create(client).Error
	require.NoError(t, err)

	return client
}

// createTestSecret creates test secret version for client.
func createTestSecret(t *testing.T, db *gorm.DB, clientID googleUuid.UUID, version int, expiresAt time.Time) *cryptoutilIdentityDomain.ClientSecretVersion {
	t.Helper()

	secret := &cryptoutilIdentityDomain.ClientSecretVersion{
		ID:         googleUuid.Must(googleUuid.NewV7()),
		ClientID:   clientID,
		Version:    version,
		SecretHash: "$2a$10$...", // Placeholder hash (not validated in E2E tests)
		Status:     cryptoutilIdentityDomain.SecretStatusActive,
		ExpiresAt:  &expiresAt,
	}

	err := db.Create(secret).Error
	require.NoError(t, err)

	return secret
}

// timePtr returns pointer to time value.
func timePtr(t time.Time) *time.Time {
	return &t
}
