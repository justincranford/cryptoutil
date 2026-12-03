// Copyright (c) 2025-2026 Justin Cranford.
//
//

package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	cryptoutilIdentityConfig "cryptoutil/internal/apps/identity/config"
	cryptoutilIdentityRepository "cryptoutil/internal/apps/identity/repository"

	googleUuid "github.com/google/uuid"
	assert "github.com/stretchr/testify/assert"
	testify "github.com/stretchr/testify/require"
)

func TestNewCleanupJob(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	repoFactory := createTestRepoFactory(t)

	tests := []struct {
		name             string
		interval         time.Duration
		expectedInterval time.Duration
	}{
		{
			name:             "Custom interval",
			interval:         cryptoutilSharedMagic.TLSTestEndEntityCertValidity30Days * time.Minute,
			expectedInterval: cryptoutilSharedMagic.TLSTestEndEntityCertValidity30Days * time.Minute,
		},
		{
			name:             "Zero interval uses default",
			interval:         0,
			expectedInterval: defaultCleanupInterval,
		},
		{
			name:             "Negative interval uses default",
			interval:         -1 * time.Hour,
			expectedInterval: defaultCleanupInterval,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := NewCleanupJob(repoFactory, logger, tt.interval)

			testify.NotNil(t, job)
			testify.Equal(t, tt.expectedInterval, job.interval)
			testify.NotNil(t, job.stopCtx)
			testify.NotNil(t, job.stopCancel)
		})
	}
}

func TestCleanupJob_StartAndStop(t *testing.T) {
	t.Parallel()

	runObserver := &cleanupRunObserver{firstRun: make(chan struct{})}
	logger := slog.New(slog.NewTextHandler(runObserver, &slog.HandlerOptions{Level: slog.LevelDebug}))
	repoFactory := createTestRepoFactory(t)
	testify.NoError(t, repoFactory.AutoMigrate(context.Background()))

	// Create job with short interval for testing.
	job := NewCleanupJob(repoFactory, logger, cryptoutilSharedMagic.JoseJAMaxMaterials*time.Millisecond)

	ctx := context.Background()

	// Start job in goroutine.
	done := make(chan struct{})

	go func() {
		job.Start(ctx)
		close(done)
	}()

	select {
	case <-runObserver.firstRun:
	case <-time.After(cryptoutilSharedMagic.TestTimeoutHTTPClient):
		t.Fatal("Initial cleanup did not complete within timeout")
	}

	// Stop job.
	job.Stop()

	// Wait for job to finish.
	select {
	case <-done:
		// Job stopped successfully.
	case <-time.After(2 * time.Second):
		t.Fatal("Job did not stop within timeout")
	}
}

func TestCleanupJob_ContextCancellation(t *testing.T) {
	t.Parallel()

	runObserver := &cleanupRunObserver{firstRun: make(chan struct{})}
	logger := slog.New(slog.NewTextHandler(runObserver, &slog.HandlerOptions{Level: slog.LevelDebug}))
	repoFactory := createTestRepoFactory(t)
	testify.NoError(t, repoFactory.AutoMigrate(context.Background()))

	job := NewCleanupJob(repoFactory, logger, cryptoutilSharedMagic.JoseJAMaxMaterials*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())

	// Start job in goroutine.
	done := make(chan struct{})

	go func() {
		job.Start(ctx)
		close(done)
	}()

	select {
	case <-runObserver.firstRun:
	case <-time.After(cryptoutilSharedMagic.TestTimeoutHTTPClient):
		cancel()
		t.Fatal("Initial cleanup did not complete within timeout")
	}

	cancel()
	select {
	case <-done:
		// Job stopped successfully due to context cancellation.
	case <-time.After(2 * time.Second):
		t.Fatal("Job did not stop within timeout")
	}
}

func TestCleanupJob_CleanupExecution(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	repoFactory := createTestRepoFactory(t)

	job := NewCleanupJob(repoFactory, logger, 1*time.Hour)

	ctx := context.Background()

	// Test cleanup execution (currently just logs, no errors expected).
	job.cleanup(ctx)

	// Verify no errors occurred.
	testify.NotNil(t, job.repoFactory)
}

// createTestRepoFactory creates a repository factory for testing.
func createTestRepoFactory(t *testing.T) *cryptoutilIdentityRepository.RepositoryFactory {
	t.Helper()

	config := &cryptoutilIdentityConfig.DatabaseConfig{
		Type: cryptoutilSharedMagic.TestDatabaseSQLite,
		DSN:  fmt.Sprintf(cryptoutilSharedMagic.SQLiteInMemoryNamedDSNFormat, googleUuid.NewString()),
	}

	repoFactory, err := cryptoutilIdentityRepository.NewRepositoryFactory(context.Background(), config)
	testify.NoError(t, err, "Failed to create repository factory")
	t.Cleanup(func() {
		if err := repoFactory.Close(); err != nil {
			assert.Failf(t, cryptoutilSharedMagic.CICDTestErrorfFailureMessage, "failed to close test repository factory: %v", err)
		}
	})

	return repoFactory
}
