// Copyright (c) 2025-2026 Justin Cranford.
//

//go:build e2e

package test_orch_e2e_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	cryptoutilTestOrchE2E "cryptoutil/internal/apps-framework/service/test_orch_e2e"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/assert"
)

// Sequential: stops and restarts the shared Collector before other parallel E2E tests run.
func TestOtelCollectorOutagePreservesAppLiveness(t *testing.T) {
	restartCollector := func() {
		restartCtx, cancel := context.WithTimeout(context.Background(), cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)
		defer cancel()

		isRunning, err := composeManager.IsServiceRunning(restartCtx, tlsPSIDSpec.OTelServiceName)
		if err != nil {
			assert.Failf(t, cryptoutilSharedMagic.CICDTestErrorfFailureMessage, "inspect Collector state during outage cleanup: %v", err)
		}

		if err != nil || !isRunning {
			if err := composeManager.StartCollector(restartCtx); err != nil {
				assert.Failf(t, cryptoutilSharedMagic.CICDTestErrorfFailureMessage, "restart Collector after outage test: %v", err)
			}
		}

		cryptoutilTestOrchE2E.WaitForOTelHealth(t, tlsPSIDSpec, cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)

		appReadinessCtx, cancelAppReadiness := context.WithTimeout(context.Background(), cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)
		defer cancelAppReadiness()

		waitForAppsReady(t, appReadinessCtx, tlsPSIDSpec.AppVariants)
	}
	t.Cleanup(restartCollector)

	readinessCtx, cancelReadiness := context.WithTimeout(context.Background(), cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)
	defer cancelReadiness()

	waitForAppsReady(t, readinessCtx, tlsPSIDSpec.AppVariants)

	outageCtx, cancel := context.WithTimeout(context.Background(), cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)
	t.Cleanup(cancel)

	require.NoError(t, composeManager.StopCollector(outageCtx), "stop only the Collector service")

	collectorRunning, err := composeManager.IsServiceRunning(outageCtx, tlsPSIDSpec.OTelServiceName)
	require.NoError(t, err, "inspect Collector state after stop")
	require.False(t, collectorRunning, "Collector must actually be stopped during the outage assertions")

	outageStartedAt := time.Now().UTC()

	for _, variant := range tlsPSIDSpec.AppVariants {
		t.Run(variant.Name, func(t *testing.T) {
			t.Parallel()

			waitForAppLivenessAfter(t, outageCtx, variant, outageStartedAt)
		})
	}
}

func waitForAppsReady(t *testing.T, ctx context.Context, variants []cryptoutilTestOrchE2E.TLSAppVariantSpec) {
	t.Helper()
	require.NotEmpty(t, variants, "at least one app variant is required before the Collector outage")

	ticker := time.NewTicker(cryptoutilSharedMagic.KMSE2EHealthPollInterval)
	defer ticker.Stop()

	for {
		allReady := true

		unreadyApps := make([]string, 0, len(variants))
		for _, variant := range variants {
			ready, output, err := composeManager.CheckAppReady(ctx, variant)
			require.NoError(t, err, "check admin readyz for app %q", variant.Name)

			if ready {
				continue
			}

			allReady = false

			unreadyApps = append(unreadyApps, fmt.Sprintf("%s: %s", variant.Name, output))
		}

		if allReady {
			return
		}

		select {
		case <-ctx.Done():
			require.Failf(t, "app variants did not become ready before the Collector outage",
				"admin readyz remained unsuccessful within %s: %s",
				cryptoutilSharedMagic.OtelTLSE2EHealthTimeout,
				strings.Join(unreadyApps, "; "),
			)
		case <-ticker.C:
		}
	}
}

func waitForAppLivenessAfter(t *testing.T, ctx context.Context, variant cryptoutilTestOrchE2E.TLSAppVariantSpec, after time.Time) {
	t.Helper()

	deadline := time.Now().UTC().Add(cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)

	ticker := time.NewTicker(cryptoutilSharedMagic.KMSE2EHealthPollInterval)
	defer ticker.Stop()

	for {
		status, err := composeManager.AppHealthStatus(ctx, variant)
		require.NoError(t, err, "inspect app %q Compose liveness healthcheck", variant.Name)

		if status.State == cryptoutilSharedMagic.DockerServiceHealthHealthy &&
			status.LastCheckError == 0 &&
			!status.LastCheckAt.Before(after) {
			return
		}

		if !time.Now().UTC().Before(deadline) {
			require.Failf(t, "app liveness healthcheck did not run after Collector stopped",
				"app %q Compose health state=%q, latest healthcheck ended at %s with exit status %d; outage began at %s",
				variant.Name, status.State, status.LastCheckAt, status.LastCheckError, after)
		}

		select {
		case <-ctx.Done():
			require.NoError(t, ctx.Err(), "app %q Compose liveness healthcheck after Collector outage", variant.Name)
		case <-ticker.C:
		}
	}
}
