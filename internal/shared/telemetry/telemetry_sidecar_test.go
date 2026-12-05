// Copyright (c) 2025-2026 Justin Cranford.
package telemetry

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

func TestCheckSidecarHealth_HTTP(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	settings := NewTestTelemetrySettings("test_sidecar_http")
	settings.OTLPEndpoint = testHTTPEndpoint

	// This should not panic, may return error since no sidecar is running
	_ = checkSidecarHealth(ctx, settings)
}

// TestCheckSidecarHealth_HTTPS tests checkSidecarHealth with HTTPS protocol.
func TestCheckSidecarHealth_HTTPS(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	settings := NewTestTelemetrySettings("test_sidecar_https")
	settings.OTLPEndpoint = testHTTPSEndpoint

	// This should not panic, may return error since no sidecar is running
	_ = checkSidecarHealth(ctx, settings)
}

// TestCheckSidecarHealth_GRPC tests checkSidecarHealth with gRPC protocol.
func TestCheckSidecarHealth_GRPC(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	settings := NewTestTelemetrySettings("test_sidecar_grpc")
	settings.OTLPEndpoint = testGRPCEndpoint

	// This should not panic, may return error since no sidecar is running
	_ = checkSidecarHealth(ctx, settings)
}

// TestCheckSidecarHealth_GRPCS tests checkSidecarHealth with secure gRPC protocol.
func TestCheckSidecarHealth_GRPCS(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	settings := NewTestTelemetrySettings("test_sidecar_grpcs")
	settings.OTLPEndpoint = testGRPCSEndpoint

	// This should not panic, may return error since no sidecar is running
	_ = checkSidecarHealth(ctx, settings)
}

// TestCheckSidecarHealth_InvalidProtocol tests checkSidecarHealth with invalid protocol.
func TestCheckSidecarHealth_InvalidProtocol(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		endpoint    string
		wantErrText string
	}{
		{
			name:        "unsupported protocol",
			endpoint:    testUnsupportedFTPEndpoint,
			wantErrText: "failed to parse OTLP endpoint",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			settings := NewTestTelemetrySettings("test_sidecar_invalid")
			settings.OTLPEndpoint = tc.endpoint

			err := checkSidecarHealth(context.Background(), settings)
			require.ErrorContains(t, err, tc.wantErrText)
		})
	}
}

func TestCheckSidecarHealth_InvalidTLSMaterial(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		endpoint    string
		wantErrText string
	}{
		{
			name:        testTelemetryProtocolHTTPS,
			endpoint:    testHTTPSEndpoint,
			wantErrText: "failed to configure OTLP HTTPS sidecar TLS",
		},
		{
			name:        testTelemetryProtocolGRPCS,
			endpoint:    testGRPCSEndpoint,
			wantErrText: "failed to configure OTLP gRPC sidecar TLS",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			settings := NewTestTelemetrySettings("test_sidecar_invalid_tls")
			settings.OTLPEndpoint = tc.endpoint
			settings.OTLPTLSCertFile = filepath.Join(t.TempDir(), "missing.pem")
			settings.OTLPTLSKeyFile = settings.OTLPTLSCertFile

			err := checkSidecarHealth(context.Background(), settings)
			require.ErrorContains(t, err, tc.wantErrText)
		})
	}
}

func TestCheckSidecarHealth_ExporterErrors(t *testing.T) {
	t.Parallel()

	injectedErr := fmt.Errorf("injected sidecar exporter error")
	tests := []struct {
		name         string
		endpoint     string
		wantEndpoint string
		protocol     otlpSidecarProtocol
		wantErrText  string
	}{
		{name: testTelemetryProtocolHTTP, endpoint: testHTTPEndpoint, wantEndpoint: testLocalhost4318, protocol: otlpSidecarProtocolHTTP, wantErrText: "HTTP sidecar connectivity check failed"},
		{name: testTelemetryProtocolHTTPS, endpoint: testHTTPSEndpoint, wantEndpoint: testLocalhost4318, protocol: otlpSidecarProtocolHTTPS, wantErrText: "HTTPS sidecar connectivity check failed"},
		{name: testTelemetryProtocolGRPC, endpoint: testGRPCEndpoint, wantEndpoint: testLocalhost4317, protocol: otlpSidecarProtocolGRPC, wantErrText: testGRPCSidecarConnectivityErr},
		{name: testTelemetryProtocolGRPCS, endpoint: testGRPCSEndpoint, wantEndpoint: testLocalhost4317, protocol: otlpSidecarProtocolGRPCS, wantErrText: testGRPCSidecarConnectivityErr},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			settings := NewTestTelemetrySettings("test_sidecar_exporter_error")
			settings.OTLPEndpoint = tc.endpoint
			called := false
			err := checkSidecarHealthWithExporter(
				context.Background(),
				settings,
				func(_ context.Context, _ *TelemetrySettings, protocol otlpSidecarProtocol, endpoint string) error {
					called = true

					require.Equal(t, tc.protocol, protocol)
					require.Equal(t, tc.wantEndpoint, endpoint)

					return injectedErr
				},
			)

			require.True(t, called)
			require.ErrorIs(t, err, injectedErr)
			require.ErrorContains(t, err, tc.wantErrText)
		})
	}
}

// TestCheckSidecarHealthWithRetry_ContextCancellation tests retry with context cancellation.
func TestCheckSidecarHealthWithRetry_ContextCancellation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	intermediateErrs, err := checkSidecarHealthWithRetryUsing(
		ctx,
		NewTestTelemetrySettings("test_sidecar_cancel"),
		1,
		time.Millisecond,
		func(time.Duration) <-chan time.Time {
			return make(chan time.Time)
		},
		func(context.Context, *TelemetrySettings) error {
			return fmt.Errorf("injected sidecar health failure")
		},
	)
	require.ErrorIs(t, err, context.Canceled)
	require.Len(t, intermediateErrs, 1)
}

// TestCheckSidecarHealthWithRetry_AllRetriesFail tests retry when all attempts fail.
func TestCheckSidecarHealthWithRetry_AllRetriesFail(t *testing.T) {
	t.Parallel()

	settings := NewTestTelemetrySettings("test_sidecar_all_fail")
	retryCount := 0
	delayCount := 0
	retryDelay := cryptoutilSharedMagic.DefaultSidecarHealthCheckRetryDelay

	intermediateErrs, err := checkSidecarHealthWithRetryUsing(
		context.Background(),
		settings,
		2,
		retryDelay,
		func(gotDelay time.Duration) <-chan time.Time {
			require.Equal(t, retryDelay, gotDelay)

			delayCount++

			after := make(chan time.Time, 1)
			after <- time.Time{}

			return after
		},
		func(context.Context, *TelemetrySettings) error {
			retryCount++

			return fmt.Errorf("injected sidecar health failure")
		},
	)
	require.Error(t, err)
	require.Len(t, intermediateErrs, 3)
	require.Contains(t, err.Error(), "sidecar health check failed after")
	require.Equal(t, 3, retryCount)
	require.Equal(t, 2, delayCount)
}

func TestCheckSidecarHealthWithRetryUsing_SuccessAfterRetry(t *testing.T) {
	t.Parallel()

	settings := NewTestTelemetrySettings("test_sidecar_success_after_retry")
	retryCount := 0
	delayCount := 0
	intermediateErrs, err := checkSidecarHealthWithRetryUsing(
		context.Background(),
		settings,
		2,
		time.Millisecond,
		func(time.Duration) <-chan time.Time {
			delayCount++

			after := make(chan time.Time, 1)
			after <- time.Time{}

			return after
		},
		func(context.Context, *TelemetrySettings) error {
			retryCount++
			if retryCount == 1 {
				return fmt.Errorf("injected transient sidecar health failure")
			}

			return nil
		},
	)
	require.NoError(t, err)
	require.Len(t, intermediateErrs, 1)
	require.Equal(t, 2, retryCount)
	require.Equal(t, 1, delayCount)
}

func TestCheckSidecarHealthWithRetryUsing_ContextCancellation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	intermediateErrs, err := checkSidecarHealthWithRetryUsing(
		ctx,
		NewTestTelemetrySettings("test_sidecar_retry_cancel"),
		1,
		time.Millisecond,
		func(time.Duration) <-chan time.Time {
			return make(chan time.Time)
		},
		func(context.Context, *TelemetrySettings) error {
			return fmt.Errorf("injected sidecar health failure")
		},
	)
	require.ErrorIs(t, err, context.Canceled)
	require.Len(t, intermediateErrs, 1)
}

func TestCheckSidecarHealthWithRetryUsing_InvalidInputs(t *testing.T) {
	t.Parallel()

	settings := NewTestTelemetrySettings("test_sidecar_invalid_retry_inputs")
	after := func(time.Duration) <-chan time.Time { return make(chan time.Time) }
	check := func(context.Context, *TelemetrySettings) error { return nil }
	tests := []struct {
		name        string
		ctx         context.Context
		maxRetries  int
		afterFn     func(time.Duration) <-chan time.Time
		checkFn     func(context.Context, *TelemetrySettings) error
		wantErrText string
	}{
		{
			name:        "nil context",
			ctx:         nil,
			maxRetries:  0,
			afterFn:     after,
			checkFn:     check,
			wantErrText: "context cannot be nil",
		},
		{
			name:        "negative retry count",
			ctx:         context.Background(),
			maxRetries:  -1,
			afterFn:     after,
			checkFn:     check,
			wantErrText: "max retries cannot be negative",
		},
		{
			name:        "nil retry delay function",
			ctx:         context.Background(),
			maxRetries:  0,
			checkFn:     check,
			wantErrText: "retry after function cannot be nil",
		},
		{
			name:        "nil health check function",
			ctx:         context.Background(),
			maxRetries:  0,
			afterFn:     after,
			wantErrText: "sidecar health check function cannot be nil",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			intermediateErrs, err := checkSidecarHealthWithRetryUsing(tc.ctx, settings, tc.maxRetries, time.Millisecond, tc.afterFn, tc.checkFn)

			require.ErrorContains(t, err, tc.wantErrText)
			require.Empty(t, intermediateErrs)
		})
	}
}

// TestTelemetryService_ExampleTracesSpans tests the example traces spans helper.
func TestTelemetryService_ExampleTracesSpans(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	settings := NewTestTelemetrySettings("test_example_spans")
	settings.VerboseMode = true

	service, err := newTelemetryServiceWithInitializers(ctx, settings, newTestTelemetryServiceInitializers())
	require.NoError(t, err)
	require.NotNil(t, service)

	defer service.Shutdown()

	// Service was created with verbose mode, which triggers doExampleTracesSpans
}

// TestLevelConstants tests that level constants have expected values.
func TestLevelConstants(t *testing.T) {
	t.Parallel()

	// Test relationships between levels
	require.Less(t, int(LevelAll), int(LevelTrace))
	require.Less(t, int(LevelTrace), int(LevelDebug))
	require.Less(t, int(LevelDebug), int(LevelConfig))
	require.Less(t, int(LevelConfig), int(LevelInfo))
	require.Less(t, int(LevelInfo), int(LevelNotice))
	require.Less(t, int(LevelNotice), int(LevelWarn))
	require.Less(t, int(LevelWarn), int(LevelError))
	require.Less(t, int(LevelError), int(LevelFatal))
	require.Less(t, int(LevelFatal), int(LevelMax))
}

// TestTelemetryService_UptimeCalculation tests uptime calculation.
func TestTelemetryService_UptimeCalculation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	settings := NewTestTelemetrySettings("test_uptime")

	service, err := NewTelemetryService(ctx, settings)
	require.NoError(t, err)
	require.NotNil(t, service)

	service.StartTime = time.Now().UTC().Add(-cryptoutilSharedMagic.TestUnitShortDelay)

	// Calculate uptime
	uptime := time.Since(service.StartTime)
	require.GreaterOrEqual(t, uptime, cryptoutilSharedMagic.TestUnitShortDelay)

	defer service.Shutdown()
}

// TestTelemetryService_OTLPEnabledWithGRPC tests service with OTLP enabled using gRPC.
func TestTelemetryService_OTLPEnabledWithGRPC(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	settings := NewTestTelemetrySettings("test_otlp_grpc")
	settings.OTLPEnabled = true
	settings.OTLPEndpoint = testGRPCEndpoint

	service, err := newTelemetryServiceWithInitializers(ctx, settings, newTestTelemetryServiceInitializers())
	require.NoError(t, err)
	require.NotNil(t, service)

	defer service.Shutdown()

	// Use the service
	service.Slogger.Info("test with gRPC endpoint")
}

// TestTelemetryService_OTLPEnabledWithGRPCS tests service with OTLP enabled using secure gRPC.
func TestTelemetryService_OTLPEnabledWithGRPCS(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	settings := NewTestTelemetrySettings("test_otlp_grpcs")
	settings.OTLPEnabled = true
	settings.OTLPEndpoint = testGRPCSEndpoint

	service, err := newTelemetryServiceWithInitializers(ctx, settings, newTestTelemetryServiceInitializers())
	require.NoError(t, err)
	require.NotNil(t, service)

	defer service.Shutdown()

	// Use the service
	service.Slogger.Info("test with gRPCS endpoint")
}

// TestTelemetryService_OTLPEnabledWithHTTPS tests service with OTLP enabled using HTTPS.
func TestTelemetryService_OTLPEnabledWithHTTPS(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	settings := NewTestTelemetrySettings("test_otlp_https")
	settings.OTLPEnabled = true
	settings.OTLPEndpoint = testHTTPSEndpoint

	service, err := newTelemetryServiceWithInitializers(ctx, settings, newTestTelemetryServiceInitializers())
	require.NoError(t, err)
	require.NotNil(t, service)

	defer service.Shutdown()

	// Use the service
	service.Slogger.Info("test with HTTPS endpoint")
}

// TestTelemetryService_OTLPConsoleWithOTLP tests service with both console and OTLP enabled.
func TestTelemetryService_OTLPConsoleWithOTLP(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	settings := NewTestTelemetrySettings("test_console_otlp")
	settings.OTLPEnabled = true
	settings.OTLPEndpoint = testHTTPEndpoint
	settings.OTLPConsole = true

	service, err := newTelemetryServiceWithInitializers(ctx, settings, newTestTelemetryServiceInitializers())
	require.NoError(t, err)
	require.NotNil(t, service)

	defer service.Shutdown()

	// Use the service with both outputs
	service.Slogger.Info("test with console and OTLP")
}

// TestCheckSidecarHealth_ErrorPropagation tests CheckSidecarHealth propagates errors.
func TestCheckSidecarHealth_ErrorPropagation(t *testing.T) {
	t.Parallel()

	// Create service with HTTP endpoint and OTLPEnabled
	ctx := context.Background()
	settings := NewTestTelemetrySettings("test_sidecar_err_propagation")
	settings.OTLPEnabled = true
	settings.OTLPEndpoint = testHTTPEndpoint

	service, err := NewTelemetryService(ctx, settings)
	require.NoError(t, err)
	require.NotNil(t, service)

	defer service.Shutdown()

	// Use a cancelled context to force checkSidecarHealth to fail via HTTP Start(ctx) check
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	err = service.CheckSidecarHealth(cancelledCtx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "sidecar health check failed")
}
