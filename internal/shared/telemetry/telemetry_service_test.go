// Copyright (c) 2025-2026 Justin Cranford.
//
//

package telemetry

import (
	"context"
	crand "crypto/rand"
	"fmt"
	"math/big"
	"os"
	"testing"
	"time"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

var (
	testSettings         = NewTestTelemetrySettings("telemetry_service_test")
	testCtx              = context.Background()
	testTelemetryService *TelemetryService
)

func TestMain(m *testing.M) {
	var rc int

	func() {
		testTelemetryService = RequireNewForTest(testCtx, testSettings)
		defer testTelemetryService.Shutdown()

		rc = m.Run()
	}()
	os.Exit(rc)
}

func TestLogger(t *testing.T) {
	t.Parallel()

	testTelemetryService.Slogger.Info("Initialized telemetry", "uptime", time.Since(testTelemetryService.StartTime).Seconds())
}

func TestMetric(t *testing.T) {
	t.Parallel()

	exampleMetricsScope := testTelemetryService.MetricsProvider.Meter("example-scope")

	exampleMetricCounter, err := exampleMetricsScope.Float64UpDownCounter("example-counter")
	if err == nil {
		exampleMetricCounter.Add(testCtx, 1)
		exampleMetricCounter.Add(testCtx, -2)
		exampleMetricCounter.Add(testCtx, 4)
	} else {
		testTelemetryService.Slogger.Error("metric failed", cryptoutilSharedMagic.StringError, fmt.Errorf("metric error: %w", err))
	}

	exampleMetricHistogram, err := exampleMetricsScope.Int64Histogram("example-histogram")
	if err == nil {
		// Generate cryptographically secure random numbers for histogram test data
		val1, err := crand.Int(crand.Reader, big.NewInt(cryptoutilSharedMagic.JoseJAMaxMaterials))
		if err != nil {
			testTelemetryService.Slogger.Error("random generation failed", cryptoutilSharedMagic.StringError, err)

			return
		}

		val2, err := crand.Int(crand.Reader, big.NewInt(cryptoutilSharedMagic.JoseJAMaxMaterials))
		if err != nil {
			testTelemetryService.Slogger.Error("random generation failed", cryptoutilSharedMagic.StringError, err)

			return
		}

		val3, err := crand.Int(crand.Reader, big.NewInt(cryptoutilSharedMagic.JoseJAMaxMaterials))
		if err != nil {
			testTelemetryService.Slogger.Error("random generation failed", cryptoutilSharedMagic.StringError, err)

			return
		}

		exampleMetricHistogram.Record(testCtx, val1.Int64())
		exampleMetricHistogram.Record(testCtx, val2.Int64())
		exampleMetricHistogram.Record(testCtx, val3.Int64())
	} else {
		testTelemetryService.Slogger.Error("metric failed", cryptoutilSharedMagic.StringError, fmt.Errorf("metric error: %w", err))
	}
}

func TestTrace(t *testing.T) {
	t.Parallel()

	exampleTrace := testTelemetryService.TracesProvider.Tracer("example-trace")
	testTelemetryService.Slogger.Info("exampleTrace", "trace", exampleTrace)

	exampleParentSpanContext, exampleParentSpan := exampleTrace.Start(testCtx, "example-parent-span")

	exampleParentSpan.End()
	testTelemetryService.Slogger.Info("exampleParentSpan", "testCtx", exampleParentSpanContext, "span", exampleParentSpan)

	exampleChildSpanContext1, exampleChildSpan1 := exampleTrace.Start(exampleParentSpanContext, "example-child-span-1")

	defer exampleChildSpan1.End()

	testTelemetryService.Slogger.Info("exampleChildSpan1", "testCtx", exampleChildSpanContext1, "span", exampleChildSpan1)

	exampleChildSpanContext2, exampleChildSpan2 := exampleTrace.Start(exampleParentSpanContext, "example-child-span-2")

	defer exampleChildSpan2.End()

	testTelemetryService.Slogger.Info("exampleChildSpan2", "testCtx", exampleChildSpanContext2, "span", exampleChildSpan2)
}

func TestNewTelemetryService_OTLPDisabledSkipsSidecarHealthCheck(t *testing.T) {
	t.Parallel()

	settings := NewTestTelemetrySettings("test_otlp_disabled_health_check")
	settings.OTLPEnabled = false
	settings.OTLPEndpoint = testHTTPSEndpoint

	sidecarHealthCheckCount := 0
	initializers := defaultTelemetryServiceInitializers()
	initializers.checkSidecarHealthWithRetry = func(context.Context, *TelemetrySettings) ([]error, error) {
		sidecarHealthCheckCount++

		return nil, nil
	}

	service, err := newTelemetryServiceWithInitializers(context.Background(), settings, initializers)
	require.NoError(t, err)
	require.Zero(t, sidecarHealthCheckCount)
	service.Shutdown()
}
