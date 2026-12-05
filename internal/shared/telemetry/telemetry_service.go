// Copyright (c) 2025-2026 Justin Cranford.
//
//

package telemetry

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	slogMulti "github.com/samber/slog-multi"
	otelSlogBridge "go.opentelemetry.io/contrib/bridges/otelslog"

	stdoutLogExporter "log/slog"

	stdoutMetricExporter "go.opentelemetry.io/otel/exporters/stdout/stdoutmetric"
	stdoutTraceExporter "go.opentelemetry.io/otel/exporters/stdout/stdouttrace"

	logApi "go.opentelemetry.io/otel/log"
	metricApi "go.opentelemetry.io/otel/metric"
	propagationApi "go.opentelemetry.io/otel/propagation"
	traceApi "go.opentelemetry.io/otel/trace"

	logSdk "go.opentelemetry.io/otel/sdk/log"
	metricSdk "go.opentelemetry.io/otel/sdk/metric"
	resourceSdk "go.opentelemetry.io/otel/sdk/resource"
	traceSdk "go.opentelemetry.io/otel/sdk/trace"
)

// TelemetryService is a composite of OpenTelemetry providers for Logs, Metrics, and Traces.
type TelemetryService struct {
	StartTime          time.Time
	shutdownOnce       sync.Once
	Slogger            *stdoutLogExporter.Logger
	VerboseMode        bool
	LogsProvider       logApi.LoggerProvider
	MetricsProvider    metricApi.MeterProvider
	TracesProvider     traceApi.TracerProvider
	TextMapPropagator  *propagationApi.TextMapPropagator
	logsProviderSdk    *logSdk.LoggerProvider   // Not exported, but still needed to do shutdown
	metricsProviderSdk *metricSdk.MeterProvider // Not exported, but still needed to do shutdown
	tracesProviderSdk  *traceSdk.TracerProvider // Not exported, but still needed to do shutdown
	settings           *TelemetrySettings       // Store settings for health checks
}

// Timeout constants for telemetry operations.
const (
	LogsTimeout       = cryptoutilSharedMagic.DefaultLogsTimeout
	MetricsTimeout    = cryptoutilSharedMagic.DefaultMetricsTimeout
	TracesTimeout     = cryptoutilSharedMagic.DefaultTracesTimeout
	ForceFlushTimeout = cryptoutilSharedMagic.DefaultForceFlushTimeout

	// MaxLogsBatchSize is the conservative batch size for log processing.
	MaxLogsBatchSize    = cryptoutilSharedMagic.DefaultLogsBatchSize    // Conservative for logs
	MaxMetricsBatchSize = cryptoutilSharedMagic.DefaultMetricsBatchSize // Moderate for metrics
	MaxTracesBatchSize  = cryptoutilSharedMagic.DefaultTracesBatchSize  // Conservative for traces to prevent memory issues
)

type telemetryServiceInitializers struct {
	checkSidecarHealthWithRetry func(context.Context, *TelemetrySettings) ([]error, error)
	initLogger                  func(context.Context, *TelemetrySettings) (*stdoutLogExporter.Logger, *logSdk.LoggerProvider, error)
	initMetrics                 func(context.Context, *stdoutLogExporter.Logger, *TelemetrySettings) (*metricSdk.MeterProvider, error)
	initTraces                  func(context.Context, *stdoutLogExporter.Logger, *TelemetrySettings) (*traceSdk.TracerProvider, error)
}

func defaultTelemetryServiceInitializers() telemetryServiceInitializers {
	return telemetryServiceInitializers{
		checkSidecarHealthWithRetry: checkSidecarHealthWithRetry,
		initLogger:                  initLogger,
		initMetrics: func(ctx context.Context, slogger *stdoutLogExporter.Logger, settings *TelemetrySettings) (*metricSdk.MeterProvider, error) {
			return initMetrics(ctx, slogger, settings, stdoutMetricExporter.New)
		},
		initTraces: func(ctx context.Context, slogger *stdoutLogExporter.Logger, settings *TelemetrySettings) (*traceSdk.TracerProvider, error) {
			return initTraces(ctx, slogger, settings, stdoutTraceExporter.New)
		},
	}
}

// NewTelemetryService creates and initializes a TelemetryService with OTLP exporters.
func NewTelemetryService(ctx context.Context, settings *TelemetrySettings) (*TelemetryService, error) {
	return newTelemetryServiceWithInitializers(ctx, settings, defaultTelemetryServiceInitializers())
}

func newTelemetryServiceWithInitializers(ctx context.Context, settings *TelemetrySettings, initializers telemetryServiceInitializers) (*TelemetryService, error) {
	startTime := time.Now().UTC()

	if ctx == nil {
		return nil, fmt.Errorf("context must be non-nil")
	} else if settings == nil {
		return nil, fmt.Errorf("settings must be non-nil")
	} else if len(settings.OTLPService) == 0 {
		return nil, fmt.Errorf("service name must be non-empty")
	}

	if err := validateOTLPTLSConfiguration(settings); err != nil {
		return nil, fmt.Errorf("failed to validate OTLP TLS configuration: %w", err)
	}

	// Check sidecar connectivity during startup if OTLP is enabled
	var retryErrors []error

	var overallErr error

	if settings.OTLPEnabled {
		retryErrors, overallErr = initializers.checkSidecarHealthWithRetry(ctx, settings)
	}

	slogger, logsProvider, err := initializers.initLogger(ctx, settings)
	if err != nil {
		return nil, fmt.Errorf("failed to init logger: %w", err)
	}

	// logsProvider is initialized, now we can log the sidecar health checks done just before logsProvider initialization
	if overallErr == nil {
		slogger.Info("sidecar health check succeeded", "attempts", len(retryErrors), "errors", errors.Join(retryErrors...))
	} else {
		slogger.Warn("sidecar health check failed; continuing with degraded telemetry", "attempts", len(retryErrors), "errors", errors.Join(retryErrors...), cryptoutilSharedMagic.StringError, overallErr)
	}

	metricsProvider, err := initializers.initMetrics(ctx, slogger, settings)
	if err != nil {
		return nil, fmt.Errorf("failed to init metrics: %w", err)
	}

	tracesProvider, err := initializers.initTraces(ctx, slogger, settings)
	if err != nil {
		return nil, fmt.Errorf("failed to init traces: %w", err)
	}

	textMapPropagator := initTextMapPropagator()

	if settings.VerboseMode {
		doExampleTracesSpans(ctx, tracesProvider, slogger)
	}

	return &TelemetryService{
		StartTime:          startTime,
		Slogger:            slogger,
		VerboseMode:        settings.VerboseMode,
		LogsProvider:       logsProvider,
		MetricsProvider:    metricsProvider,
		TracesProvider:     tracesProvider,
		TextMapPropagator:  textMapPropagator,
		logsProviderSdk:    logsProvider,
		metricsProviderSdk: metricsProvider,
		tracesProviderSdk:  tracesProvider,
		settings:           settings,
	}, nil
}

// Shutdown gracefully shuts down all telemetry providers with force flush and timeout handling.
func (s *TelemetryService) Shutdown() {
	s.shutdownOnce.Do(func() {
		if s.VerboseMode {
			s.Slogger.Debug("shutting down telemetry providers", "uptime", time.Since(s.StartTime).Seconds())
		}

		if s.tracesProviderSdk != nil || s.metricsProviderSdk != nil || s.logsProviderSdk != nil {
			startTimeForceFlush := time.Now().UTC()

			forceFlushCtx, forceFlushCancelDueToTimeout := context.WithTimeout(context.Background(), ForceFlushTimeout)
			defer forceFlushCancelDueToTimeout()

			if s.tracesProviderSdk != nil {
				if s.VerboseMode {
					s.Slogger.Debug("traces provider force flushing", "uptime", time.Since(s.StartTime).Seconds())
				}

				startTimeForceFlushTracesProvider := time.Now().UTC()

				if err := s.tracesProviderSdk.ForceFlush(forceFlushCtx); err != nil {
					s.Slogger.Error("traces provider force flush failed", cryptoutilSharedMagic.StringError, fmt.Errorf("traces provider force flush error: %w", err))
				} else if s.VerboseMode {
					s.Slogger.Debug("traces provider force flushed", "uptime", time.Since(s.StartTime).Seconds(), "flush", time.Since(startTimeForceFlushTracesProvider).Seconds())
				}
			}

			if s.metricsProviderSdk != nil {
				if s.VerboseMode {
					s.Slogger.Debug("metrics provider force flushing", "uptime", time.Since(s.StartTime).Seconds())
				}

				startTimeForceFlushMetricsProvider := time.Now().UTC()

				if err := s.metricsProviderSdk.ForceFlush(forceFlushCtx); err != nil {
					s.Slogger.Error("metrics provider force flush failed", cryptoutilSharedMagic.StringError, fmt.Errorf("metrics provider force flush error: %w", err))
				} else if s.VerboseMode {
					s.Slogger.Debug("metrics provider force flushed", "uptime", time.Since(s.StartTime).Seconds(), "flush", time.Since(startTimeForceFlushMetricsProvider).Seconds())
				}
			}

			if s.logsProviderSdk != nil {
				if s.VerboseMode {
					s.Slogger.Debug("logs provider force flushing", "uptime", time.Since(s.StartTime).Seconds())
				}

				startTimeForceFlushLogsProvider := time.Now().UTC()

				if err := s.logsProviderSdk.ForceFlush(forceFlushCtx); err != nil {
					s.Slogger.Error("logs provider force flush failed", cryptoutilSharedMagic.StringError, fmt.Errorf("logs provider force flush error: %w", err))
				} else if s.VerboseMode {
					s.Slogger.Debug("logs provider force flushed", "uptime", time.Since(s.StartTime).Seconds(), "flush", time.Since(startTimeForceFlushLogsProvider).Seconds())
				}
			}

			s.Slogger.Debug("telemetry providers force flushed", "uptime", time.Since(s.StartTime).Seconds(), "flush", time.Since(startTimeForceFlush).Seconds())

			startTimeShutdown := time.Now().UTC()
			shutdownCtx := context.Background()

			if s.tracesProviderSdk != nil {
				if s.VerboseMode {
					s.Slogger.Debug("traces provider shutting down", "uptime", time.Since(s.StartTime).Seconds())
				}

				startTimeShutdownTracesProvider := time.Now().UTC()

				if err := s.tracesProviderSdk.Shutdown(shutdownCtx); err != nil {
					s.Slogger.Error("traces provider shutdown failed", cryptoutilSharedMagic.StringError, fmt.Errorf("traces provider shutdown error: %w", err))
				} else if s.VerboseMode {
					s.Slogger.Debug("traces provider shut down", "uptime", time.Since(s.StartTime).Seconds(), "flush", time.Since(startTimeShutdownTracesProvider).Seconds())
				}
			}

			if s.metricsProviderSdk != nil {
				if s.VerboseMode {
					s.Slogger.Debug("metrics provider shutting down", "uptime", time.Since(s.StartTime).Seconds())
				}

				startTimeShutdownMetricsProvider := time.Now().UTC()

				if err := s.metricsProviderSdk.Shutdown(shutdownCtx); err != nil {
					s.Slogger.Error("metrics provider shutdown failed", cryptoutilSharedMagic.StringError, fmt.Errorf("metrics provider shutdown error: %w", err))
				} else if s.VerboseMode {
					s.Slogger.Debug("metrics provider shut down", "uptime", time.Since(s.StartTime).Seconds(), "flush", time.Since(startTimeShutdownMetricsProvider).Seconds())
				}
			}

			if s.logsProviderSdk != nil {
				if s.VerboseMode {
					s.Slogger.Debug("logs provider shutting down", "uptime", time.Since(s.StartTime).Seconds())
				}

				startTimeShutdownLogsProvider := time.Now().UTC()

				if err := s.logsProviderSdk.Shutdown(shutdownCtx); err != nil {
					s.Slogger.Error("logs provider shutdown failed", cryptoutilSharedMagic.StringError, fmt.Errorf("logs provider shutdown error: %w", err))
				} else if s.VerboseMode {
					s.Slogger.Debug("logs provider shut down", "uptime", time.Since(s.StartTime).Seconds(), "flush", time.Since(startTimeShutdownLogsProvider).Seconds())
				}
			}

			s.Slogger.Debug("telemetry providers shut down", "uptime", time.Since(s.StartTime).Seconds(), "flush", time.Since(startTimeShutdown).Seconds())
		}
	})
}

func initLogger(ctx context.Context, settings *TelemetrySettings) (*stdoutLogExporter.Logger, *logSdk.LoggerProvider, error) {
	return initLoggerWithOTLPExporter(ctx, settings, newOTLPLogsExporter)
}

func initLoggerWithOTLPExporter(
	ctx context.Context,
	settings *TelemetrySettings,
	newExporterFn func(context.Context, *TelemetrySettings) (logSdk.Exporter, error),
) (*stdoutLogExporter.Logger, *logSdk.LoggerProvider, error) {
	slogLevel, err := ParseLogLevel(settings.LogLevel)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse log level: %w", err)
	}

	handlerOptions := &stdoutLogExporter.HandlerOptions{
		Level: slogLevel,
	}
	stdoutSlogHandler := stdoutLogExporter.NewTextHandler(os.Stdout, handlerOptions).WithAttrs(getSlogStdoutAttributes(settings))

	slogger := stdoutLogExporter.New(stdoutSlogHandler)
	if settings.VerboseMode {
		slogger.Debug("initializing otel logs provider")
	}

	otelLogsResource := resourceSdk.NewWithAttributes("", getOtelLogsAttributes(settings)...)

	otelExporter, err := newExporterFn(ctx, settings)
	if err != nil {
		slogger.Error("create Otel logs exporter failed", cryptoutilSharedMagic.StringError, err)

		return nil, nil, fmt.Errorf("create Otel logs exporter failed: %w", err)
	}

	otelProviderOptions := []logSdk.LoggerProviderOption{
		logSdk.WithResource(otelLogsResource),
		logSdk.WithProcessor(logSdk.NewBatchProcessor(otelExporter,
			logSdk.WithExportTimeout(LogsTimeout),
			logSdk.WithExportMaxBatchSize(MaxLogsBatchSize))),
	}
	otelProvider := logSdk.NewLoggerProvider(otelProviderOptions...)

	if settings.OTLPEnabled {
		otelSlogHandler := otelSlogBridge.NewHandler(settings.OTLPService, otelSlogBridge.WithLoggerProvider(otelProvider))
		slogger = stdoutLogExporter.New(slogMulti.Fanout(stdoutSlogHandler, otelSlogHandler))
	}

	slogger.Debug("initialized otel logs provider")

	return slogger, otelProvider, nil
}

func initMetrics(ctx context.Context, slogger *stdoutLogExporter.Logger, settings *TelemetrySettings, newMetricExporterFn func(...stdoutMetricExporter.Option) (metricSdk.Exporter, error)) (*metricSdk.MeterProvider, error) {
	return initMetricsWithOTLPExporter(ctx, slogger, settings, newMetricExporterFn, newOTLPMetricsExporter)
}

func initMetricsWithOTLPExporter(
	ctx context.Context,
	slogger *stdoutLogExporter.Logger,
	settings *TelemetrySettings,
	newMetricExporterFn func(...stdoutMetricExporter.Option) (metricSdk.Exporter, error),
	newOTLPExporterFn func(context.Context, *TelemetrySettings) (metricSdk.Exporter, error),
) (*metricSdk.MeterProvider, error) {
	if settings.VerboseMode {
		slogger.Debug("initializing metrics provider")
	}

	var metricsOptions []metricSdk.Option

	otelMeterTracerTags, _ := resourceSdk.New(ctx, resourceSdk.WithAttributes(getOtelMetricsTracesAttributes(settings)...))

	metricsOptions = append(metricsOptions, metricSdk.WithResource(otelMeterTracerTags))

	if settings.OTLPEnabled {
		otlpExporter, err := newOTLPExporterFn(ctx, settings)
		if err != nil {
			slogger.Error("create Otel metrics exporter failed", cryptoutilSharedMagic.StringError, err)

			return nil, fmt.Errorf("create Otel metrics exporter failed: %w", err)
		}

		metricsOptions = append(metricsOptions, metricSdk.WithReader(metricSdk.NewPeriodicReader(otlpExporter, metricSdk.WithInterval(MetricsTimeout))))
	}

	if settings.OTLPConsole {
		stdoutMetrics, err := newMetricExporterFn(stdoutMetricExporter.WithPrettyPrint())
		if err != nil {
			slogger.Error("create STDOUT metrics failed", cryptoutilSharedMagic.StringError, err)

			return nil, fmt.Errorf("create STDOUT metrics failed: %w", err)
		}

		metricSdk.NewPeriodicReader(stdoutMetrics)
		metricsOptions = append(metricsOptions, metricSdk.WithReader(metricSdk.NewPeriodicReader(stdoutMetrics, metricSdk.WithInterval(MetricsTimeout))))
	}

	metricsProvider := metricSdk.NewMeterProvider(metricsOptions...)

	slogger.Debug("initialized metrics provider")

	return metricsProvider, nil
}

func initTraces(ctx context.Context, slogger *stdoutLogExporter.Logger, settings *TelemetrySettings, newTraceExporterFn func(...stdoutTraceExporter.Option) (*stdoutTraceExporter.Exporter, error)) (*traceSdk.TracerProvider, error) {
	return initTracesWithOTLPExporter(ctx, slogger, settings, newTraceExporterFn, newOTLPTracesExporter)
}

func initTracesWithOTLPExporter(
	ctx context.Context,
	slogger *stdoutLogExporter.Logger,
	settings *TelemetrySettings,
	newTraceExporterFn func(...stdoutTraceExporter.Option) (*stdoutTraceExporter.Exporter, error),
	newOTLPExporterFn func(context.Context, *TelemetrySettings) (traceSdk.SpanExporter, error),
) (*traceSdk.TracerProvider, error) {
	if settings.VerboseMode {
		slogger.Debug("initializing traces provider")
	}

	var tracesOptions []traceSdk.TracerProviderOption

	otelMeterTracerResource, _ := resourceSdk.New(ctx, resourceSdk.WithAttributes(getOtelMetricsTracesAttributes(settings)...))

	tracesOptions = append(tracesOptions, traceSdk.WithResource(otelMeterTracerResource))

	if settings.OTLPEnabled {
		tracesSpanExporter, err := newOTLPExporterFn(ctx, settings)
		if err != nil {
			slogger.Error("create Otel traces exporter failed", cryptoutilSharedMagic.StringError, err)

			return nil, fmt.Errorf("create Otel traces exporter failed: %w", err)
		}

		tracesOptions = append(tracesOptions, traceSdk.WithSpanProcessor(traceSdk.NewBatchSpanProcessor(tracesSpanExporter,
			traceSdk.WithBatchTimeout(TracesTimeout),
			traceSdk.WithMaxExportBatchSize(MaxTracesBatchSize))))
	}

	if settings.OTLPConsole {
		stdoutTraces, err := newTraceExporterFn(stdoutTraceExporter.WithPrettyPrint())
		if err != nil {
			slogger.Error("create STDOUT traces failed", cryptoutilSharedMagic.StringError, err)

			return nil, fmt.Errorf("create STDOUT traces failed: %w", err)
		}

		tracesOptions = append(tracesOptions, traceSdk.WithSpanProcessor(traceSdk.NewBatchSpanProcessor(stdoutTraces,
			traceSdk.WithBatchTimeout(TracesTimeout),
			traceSdk.WithMaxExportBatchSize(MaxTracesBatchSize))))
	}

	tracesProvider := traceSdk.NewTracerProvider(tracesOptions...)

	slogger.Debug("initialized traces provider")

	return tracesProvider, nil
}
