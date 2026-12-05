// Copyright (c) 2025-2026 Justin Cranford.
//
//

package telemetry

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	stdoutLogExporter "log/slog"

	grpcTraceExporterotlptracegrpc "go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	httpTraceExporterotlptracehttp "go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"

	attributeApi "go.opentelemetry.io/otel/attribute"
	propagationApi "go.opentelemetry.io/otel/propagation"
	traceApi "go.opentelemetry.io/otel/trace"

	traceSdk "go.opentelemetry.io/otel/sdk/trace"

	oltpSemanticConventions "go.opentelemetry.io/otel/semconv/v1.30.0"

	googleGRPCCredentials "google.golang.org/grpc/credentials"
)

// TelemetryService is a composite of OpenTelemetry providers for Logs, Metrics, and Traces.

func initTextMapPropagator() *propagationApi.TextMapPropagator {
	textMapPropagator := propagationApi.NewCompositeTextMapPropagator(
		propagationApi.TraceContext{},
		propagationApi.Baggage{},
	)

	return &textMapPropagator
}

// buildOTLPTLSConfig builds a *tls.Config for mTLS to the OTLP receiver.
// Called only when OTLPTLSCertFile is non-empty (Cat 9 client cert present).
// TLS 1.3 minimum; InsecureSkipVerify is always false.
func buildOTLPTLSConfig(settings *TelemetrySettings) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(settings.OTLPTLSCertFile, settings.OTLPTLSKeyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load OTLP client cert/key: %w", err)
	}

	caCert, err := os.ReadFile(settings.OTLPTLSCAFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read OTLP CA cert: %w", err)
	}

	certPool := x509.NewCertPool()
	if !certPool.AppendCertsFromPEM(caCert) {
		return nil, fmt.Errorf("failed to parse OTLP CA cert PEM")
	}

	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{cert},
		RootCAs:      certPool,
	}, nil
}

// validateOTLPTLSConfiguration allows system-CA TLS when no TLS files are configured.
func validateOTLPTLSConfiguration(settings *TelemetrySettings) error {
	hasCert := settings.OTLPTLSCertFile != ""
	hasKey := settings.OTLPTLSKeyFile != ""
	hasCA := settings.OTLPTLSCAFile != ""

	if !hasCert && !hasKey && !hasCA {
		return nil
	}

	if !hasCert || !hasKey || !hasCA {
		return fmt.Errorf("incomplete OTLP TLS configuration: client certificate, key, and CA must be configured together")
	}

	_, err := buildOTLPTLSConfig(settings)

	return err
}

// buildOTLPGRPCCredentials returns gRPC transport credentials for OTLP mTLS.
// Without a client certificate, it uses system CAs and TLS 1.3.
func buildOTLPGRPCCredentials(settings *TelemetrySettings) (googleGRPCCredentials.TransportCredentials, error) {
	if settings.OTLPTLSCertFile == "" {
		return googleGRPCCredentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS13}), nil
	}

	tlsCfg, err := buildOTLPTLSConfig(settings)
	if err != nil {
		return nil, fmt.Errorf("failed to configure OTLP gRPC TLS: %w", err)
	}

	return googleGRPCCredentials.NewTLS(tlsCfg), nil
}

func doExampleTracesSpans(ctx context.Context, tracesProvider *traceSdk.TracerProvider, slogger *stdoutLogExporter.Logger) {
	tracer := tracesProvider.Tracer("fiber-tracer")
	spanCtx := doExampleTraceSpan(ctx, tracer, slogger, "sample parent trace and span")

	doExampleTraceSpan(spanCtx, tracer, slogger, "sample child trace and span")
}

func doExampleTraceSpan(ctx context.Context, tracer traceApi.Tracer, slogger *stdoutLogExporter.Logger, message string) context.Context {
	spanCtx, span := tracer.Start(ctx, "test-span")
	slogger.Debug(message, "traceid", span.SpanContext().TraceID(), "traceid", span.SpanContext().SpanID())

	return spanCtx
}

func getOtelMetricsTracesAttributes(settings *TelemetrySettings) []attributeApi.KeyValue {
	return []attributeApi.KeyValue{
		oltpSemanticConventions.DeploymentID(settings.OTLPEnvironment),   // deployment.environment.name (e.g. local-standalone, adhoc, dev, qa, preprod, prod)
		oltpSemanticConventions.HostName(settings.OTLPHostname),          // service.instance.id (e.g. 12)
		oltpSemanticConventions.ServiceName(settings.OTLPService),        // service.name (e.g. cryptoutil)
		oltpSemanticConventions.ServiceVersion(settings.OTLPVersion),     // service.version (e.g. 0.0.1, 1.0.2, 2.1.0)
		oltpSemanticConventions.ServiceInstanceID(settings.OTLPInstance), // service.instance.id (e.g. 12, uuidV7)
	}
}

func getOtelLogsAttributes(settings *TelemetrySettings) []attributeApi.KeyValue {
	return getOtelMetricsTracesAttributes(settings) // same (for now)
}

func getSlogStdoutAttributes(settings *TelemetrySettings) []stdoutLogExporter.Attr {
	otelAttrs := getOtelLogsAttributes(settings)
	slogAttrs := make([]stdoutLogExporter.Attr, 0, len(otelAttrs))

	for _, otelLogAttr := range otelAttrs {
		slogAttrs = append(slogAttrs, stdoutLogExporter.String(string(otelLogAttr.Key), otelLogAttr.Value.AsString()))
	}

	return slogAttrs
}

func parseProtocolAndEndpoint(otlpEndpoint *string) (bool, bool, bool, bool, *string, error) {
	if after, ok := strings.CutPrefix(*otlpEndpoint, "http://"); ok {
		return true, false, false, false, &after, nil
	} else if after, ok := strings.CutPrefix(*otlpEndpoint, "https://"); ok {
		return false, true, false, false, &after, nil
	} else if after, ok := strings.CutPrefix(*otlpEndpoint, "grpc://"); ok {
		return false, false, true, false, &after, nil
	} else if after, ok := strings.CutPrefix(*otlpEndpoint, "grpcs://"); ok {
		return false, false, false, true, &after, nil
	}

	return false, false, false, false, nil, fmt.Errorf("invalid OTLP endpoint protocol, must start with https://, grpcs://, http://, or grpc://")
}

type otlpSidecarProtocol uint8

const (
	otlpSidecarProtocolHTTP otlpSidecarProtocol = iota
	otlpSidecarProtocolHTTPS
	otlpSidecarProtocolGRPC
	otlpSidecarProtocolGRPCS
)

// checkSidecarHealth validates OTLP sidecar exporter configuration during startup.
func checkSidecarHealth(ctx context.Context, settings *TelemetrySettings) error {
	return checkSidecarHealthWithExporter(ctx, settings, newOTLPSidecarExporter)
}

func checkSidecarHealthWithExporter(
	ctx context.Context,
	settings *TelemetrySettings,
	newExporterFn func(context.Context, *TelemetrySettings, otlpSidecarProtocol, string) error,
) error {
	if newExporterFn == nil {
		return fmt.Errorf("sidecar exporter function cannot be nil")
	}

	isHTTP, isHTTPS, isGRPC, isGRPCS, endpoint, err := parseProtocolAndEndpoint(&settings.OTLPEndpoint)
	if err != nil {
		return fmt.Errorf("failed to parse OTLP endpoint: %w", err)
	}

	if isGRPC {
		err = newExporterFn(ctx, settings, otlpSidecarProtocolGRPC, *endpoint)
		if err != nil {
			return fmt.Errorf("gRPC sidecar connectivity check failed: %w", err)
		}
	} else if isGRPCS {
		err = newExporterFn(ctx, settings, otlpSidecarProtocolGRPCS, *endpoint)
		if err != nil {
			return fmt.Errorf("gRPC sidecar connectivity check failed: %w", err)
		}
	} else if isHTTP {
		err = newExporterFn(ctx, settings, otlpSidecarProtocolHTTP, *endpoint)
		if err != nil {
			return fmt.Errorf("HTTP sidecar connectivity check failed: %w", err)
		}
	} else if isHTTPS {
		err = newExporterFn(ctx, settings, otlpSidecarProtocolHTTPS, *endpoint)
		if err != nil {
			return fmt.Errorf("HTTPS sidecar connectivity check failed: %w", err)
		}
	}

	return nil
}

func newOTLPSidecarExporter(ctx context.Context, settings *TelemetrySettings, protocol otlpSidecarProtocol, endpoint string) error {
	switch protocol {
	case otlpSidecarProtocolGRPC:
		_, err := grpcTraceExporterotlptracegrpc.New(ctx,
			grpcTraceExporterotlptracegrpc.WithEndpoint(endpoint),
			grpcTraceExporterotlptracegrpc.WithInsecure())
		if err != nil {
			return fmt.Errorf("failed to create OTLP gRPC sidecar exporter: %w", err)
		}

		return nil
	case otlpSidecarProtocolGRPCS:
		options := make([]grpcTraceExporterotlptracegrpc.Option, 0, 2)
		options = append(options, grpcTraceExporterotlptracegrpc.WithEndpoint(endpoint))

		credentials, err := buildOTLPGRPCCredentials(settings)
		if err != nil {
			return fmt.Errorf("failed to configure OTLP gRPC sidecar TLS: %w", err)
		}

		options = append(options, grpcTraceExporterotlptracegrpc.WithTLSCredentials(credentials))

		_, err = grpcTraceExporterotlptracegrpc.New(ctx, options...)
		if err != nil {
			return fmt.Errorf("failed to create OTLP gRPCS sidecar exporter: %w", err)
		}

		return nil
	case otlpSidecarProtocolHTTP:
		_, err := httpTraceExporterotlptracehttp.New(ctx,
			httpTraceExporterotlptracehttp.WithEndpoint(endpoint),
			httpTraceExporterotlptracehttp.WithInsecure())
		if err != nil {
			return fmt.Errorf("failed to create OTLP HTTP sidecar exporter: %w", err)
		}

		return nil
	case otlpSidecarProtocolHTTPS:
		options := []httpTraceExporterotlptracehttp.Option{
			httpTraceExporterotlptracehttp.WithEndpoint(endpoint),
		}

		if settings.OTLPTLSCertFile != "" {
			tlsCfg, err := buildOTLPTLSConfig(settings)
			if err != nil {
				return fmt.Errorf("failed to configure OTLP HTTPS sidecar TLS: %w", err)
			}

			options = append(options, httpTraceExporterotlptracehttp.WithTLSClientConfig(tlsCfg))
		}

		_, err := httpTraceExporterotlptracehttp.New(ctx, options...)
		if err != nil {
			return fmt.Errorf("failed to create OTLP HTTPS sidecar exporter: %w", err)
		}

		return nil
	default:
		return fmt.Errorf("unsupported OTLP sidecar protocol %d", protocol)
	}
}

// checkSidecarHealthWithRetry performs connectivity check to OTLP sidecar with retry logic, before init logsProvider; caller must log results.
func checkSidecarHealthWithRetry(ctx context.Context, settings *TelemetrySettings) ([]error, error) {
	maxRetries := cryptoutilSharedMagic.DefaultSidecarHealthCheckMaxRetries
	retryDelay := cryptoutilSharedMagic.DefaultSidecarHealthCheckRetryDelay

	return checkSidecarHealthWithRetryUsing(ctx, settings, maxRetries, retryDelay, time.After, checkSidecarHealth)
}

func checkSidecarHealthWithRetryUsing(
	ctx context.Context,
	settings *TelemetrySettings,
	maxRetries int,
	retryDelay time.Duration,
	afterFn func(time.Duration) <-chan time.Time,
	checkFn func(context.Context, *TelemetrySettings) error,
) ([]error, error) {
	if ctx == nil {
		return nil, fmt.Errorf("context cannot be nil")
	} else if maxRetries < 0 {
		return nil, fmt.Errorf("max retries cannot be negative")
	}

	if afterFn == nil {
		return nil, fmt.Errorf("retry after function cannot be nil")
	}

	if checkFn == nil {
		return nil, fmt.Errorf("sidecar health check function cannot be nil")
	}

	intermediateErrs := make([]error, 0, maxRetries+1)

	for attempt := range maxRetries + 1 {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return intermediateErrs, fmt.Errorf("context cancelled during sidecar health check retry: %w", ctx.Err())
			case <-afterFn(retryDelay):
				// Continue with retry
			}
		}

		err := checkFn(ctx, settings)
		if err == nil {
			return intermediateErrs, nil
		}

		intermediateErrs = append(intermediateErrs, err)
	}

	return intermediateErrs, fmt.Errorf("sidecar health check failed after %d attempts (%d failures): %w", maxRetries+1, len(intermediateErrs), errors.Join(intermediateErrs...))
}

// CheckSidecarHealth performs a connectivity check to the OTLP sidecar.
func (s *TelemetryService) CheckSidecarHealth(ctx context.Context) error {
	if s.settings.OTLPEnabled {
		err := checkSidecarHealth(ctx, s.settings)
		if err != nil {
			return fmt.Errorf("sidecar health check failed: %w", err)
		}
	}

	return nil
}
