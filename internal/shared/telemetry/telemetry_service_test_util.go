// Copyright (c) 2025-2026 Justin Cranford.
//
//

package telemetry

import (
	"context"
	"io"
	stdoutLogExporter "log/slog"

	cryptoutilSharedApperr "cryptoutil/internal/shared/apperr"

	logSdk "go.opentelemetry.io/otel/sdk/log"
	metricSdk "go.opentelemetry.io/otel/sdk/metric"
	traceSdk "go.opentelemetry.io/otel/sdk/trace"
)

func newTestTelemetryServiceInitializers() telemetryServiceInitializers {
	return telemetryServiceInitializers{
		checkSidecarHealthWithRetry: func(context.Context, *TelemetrySettings) ([]error, error) {
			return nil, nil
		},
		initLogger: func(_ context.Context, settings *TelemetrySettings) (*stdoutLogExporter.Logger, *logSdk.LoggerProvider, error) {
			if settings.OTLPEnabled {
				if _, _, _, _, _, err := parseProtocolAndEndpoint(&settings.OTLPEndpoint); err != nil {
					return nil, nil, err
				}
			}

			return stdoutLogExporter.New(stdoutLogExporter.NewTextHandler(io.Discard, nil)), logSdk.NewLoggerProvider(), nil
		},
		initMetrics: func(context.Context, *stdoutLogExporter.Logger, *TelemetrySettings) (*metricSdk.MeterProvider, error) {
			return metricSdk.NewMeterProvider(), nil
		},
		initTraces: func(context.Context, *stdoutLogExporter.Logger, *TelemetrySettings) (*traceSdk.TracerProvider, error) {
			return traceSdk.NewTracerProvider(), nil
		},
	}
}

// RequireNewForTest creates a TelemetryService for testing and panics on initialization errors.
func RequireNewForTest(ctx context.Context, settings *TelemetrySettings) *TelemetryService {
	telemetryService, err := NewTelemetryService(ctx, settings)
	cryptoutilSharedApperr.RequireNoError(err, "failed to initialize telemetry")

	return telemetryService
}
