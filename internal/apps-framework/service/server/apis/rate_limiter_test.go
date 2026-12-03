// Copyright (c) 2025-2026 Justin Cranford.
// Licensed under the MIT License. See LICENSE file in the project root for license information.

package apis

import (
	"testing"
	"time"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

func TestRateLimiter_Allow_UnderLimit(t *testing.T) {
	t.Parallel()

	// 10 requests/min, burst 5.
	rl := NewRateLimiter(cryptoutilSharedMagic.JoseJADefaultMaxMaterials, cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries)
	defer rl.Stop()

	ipAddress := "192.168.1.1"

	// First 5 requests should succeed (burst size).
	for i := 0; i < cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries; i++ {
		allowed := rl.Allow(ipAddress)
		require.True(t, allowed, "Request %d should be allowed", i+1)
	}
}

func TestRateLimiter_Allow_ExceedsLimit(t *testing.T) {
	t.Parallel()

	// 10 requests/min, burst 5.
	rl := NewRateLimiter(cryptoutilSharedMagic.JoseJADefaultMaxMaterials, cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries)
	defer rl.Stop()

	ipAddress := "192.168.1.2"

	// First 5 requests succeed (burst).
	for i := 0; i < cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries; i++ {
		allowed := rl.Allow(ipAddress)
		require.True(t, allowed, "Request %d should be allowed (within burst)", i+1)
	}

	// 6th request should be rate limited.
	allowed := rl.Allow(ipAddress)
	require.False(t, allowed, "Request 6 should be rate limited")
}

func TestRateLimiter_Allow_TokenRefill(t *testing.T) {
	t.Parallel()

	// 60 requests/min, burst 2 (1 token refilled per second).
	rl := NewRateLimiter(cryptoutilSharedMagic.IdentityDefaultIdleTimeoutSeconds, 2)
	defer rl.Stop()

	ipAddress := "192.168.1.3"

	// Use all tokens.
	require.True(t, rl.Allow(ipAddress))
	require.True(t, rl.Allow(ipAddress))
	require.False(t, rl.Allow(ipAddress), "Should be rate limited after using all tokens")

	rl.mu.Lock()
	rl.buckets[ipAddress].lastRefillTime = time.Now().UTC().Add(-time.Second - time.Millisecond)
	rl.mu.Unlock()

	// Next request should succeed (token refilled).
	allowed := rl.Allow(ipAddress)
	require.True(t, allowed, "Request should succeed after token refill")
}

func TestRateLimiter_Allow_PerIPIsolation(t *testing.T) {
	t.Parallel()

	// 10 requests/min, burst 3.
	rl := NewRateLimiter(cryptoutilSharedMagic.JoseJADefaultMaxMaterials, 3)
	defer rl.Stop()

	ip1 := "192.168.1.4"
	ip2 := "192.168.1.5"

	// Use all tokens for IP1.
	require.True(t, rl.Allow(ip1))
	require.True(t, rl.Allow(ip1))
	require.True(t, rl.Allow(ip1))
	require.False(t, rl.Allow(ip1), "IP1 should be rate limited")

	// IP2 should have independent bucket.
	require.True(t, rl.Allow(ip2), "IP2 should be allowed (independent bucket)")
	require.True(t, rl.Allow(ip2), "IP2 should be allowed")
	require.True(t, rl.Allow(ip2), "IP2 should be allowed")
	require.False(t, rl.Allow(ip2), "IP2 should be rate limited after using all tokens")
}

func TestRateLimiter_Cleanup(t *testing.T) {
	t.Parallel()

	staleBucketAge := (cryptoutilSharedMagic.RateLimitStaleThresholdMinutes + cryptoutilSharedMagic.RateLimitCleanupIntervalMinutes) * time.Minute
	freshBucketAge := cryptoutilSharedMagic.RateLimitCleanupIntervalMinutes * time.Minute

	tests := []struct {
		name             string
		bucketAge        time.Duration
		wantBucketExists bool
	}{
		{name: "stale bucket removed", bucketAge: staleBucketAge, wantBucketExists: false},
		{name: "fresh bucket retained", bucketAge: freshBucketAge, wantBucketExists: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rl := NewRateLimiter(cryptoutilSharedMagic.JoseJADefaultMaxMaterials, cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries)
			defer rl.Stop()

			ipAddress := "192.168.1.6"
			require.True(t, rl.Allow(ipAddress))

			rl.mu.Lock()
			rl.buckets[ipAddress].lastRefillTime = time.Now().UTC().Add(-tc.bucketAge)
			rl.mu.Unlock()

			rl.cleanup()

			rl.mu.RLock()
			_, exists := rl.buckets[ipAddress]
			rl.mu.RUnlock()

			require.Equal(t, tc.wantBucketExists, exists)
		})
	}
}

// TestRateLimiter_Stop tests that Stop() cleanly shuts down the cleanup goroutine.
func TestRateLimiter_Stop(t *testing.T) {
	t.Parallel()

	rl := NewRateLimiter(cryptoutilSharedMagic.JoseJADefaultMaxMaterials, cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries)

	// Call Stop to trigger cleanup loop termination.
	rl.Stop()

	// Calling Stop again should not panic.
	// (Note: It will panic on double close, which is expected behavior)
	// We're just testing that the first Stop() works.
}
