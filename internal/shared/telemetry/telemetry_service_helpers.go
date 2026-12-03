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

// buildOTLPGRPCCredentials returns gRPC transport credentials for OTLP mTLS.
// Returns nil when OTLPTLSCertFile is empty (use default system CAs).
func buildOTLPGRPCCredentials(settings *TelemetrySettings) googleGRPCCredentials.TransportCredentials {
	if settings.OTLPTLSCertFile == "" {
		return nil
	}

	tlsCfg, err := buildOTLPTLSConfig(settings)
	if err != nil {
		return nil
	}

	return googleGRPCCredentials.NewTLS(tlsCfg)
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

// checkSidecarHealth performs a connectivity check to the OTLP sidecar during startup.
func checkSidecarHealth(ctx context.Context, settings *TelemetrySettings) error {
	// Parse the endpoint to determine protocol and address
	isHTTP, isHTTPS, isGRPC, isGRPCS, endpoint, err := parseProtocolAndEndpoint(&settings.OTLPEndpoint)
	if err != nil {
		return fmt.Errorf("failed to parse OTLP endpoint: %w", err)
	}

	// For now, we do a basic connectivity check by attempting to create an exporter
	// This will fail if the sidecar is not reachable
	if isGRPC {
		_, _ = grpcTraceExporterotlptracegrpc.New(ctx,
			grpcTraceExporterotlptracegrpc.WithEndpoint(*endpoint),
			grpcTraceExporterotlptracegrpc.WithInsecure())
	} else if isGRPCS {
		_, _ = grpcTraceExporterotlptracegrpc.New(ctx,
			grpcTraceExporterotlptracegrpc.WithEndpoint(*endpoint))
	} else if isHTTP {
		_, err = httpTraceExporterotlptracehttp.New(ctx,
			httpTraceExporterotlptracehttp.WithEndpoint(*endpoint),
			httpTraceExporterotlptracehttp.WithInsecure())
		if err != nil {
			return fmt.Errorf("HTTP sidecar connectivity check failed: %w", err)
		}
	} else if isHTTPS {
		_, _ = httpTraceExporterotlptracehttp.New(ctx,
			httpTraceExporterotlptracehttp.WithEndpoint(*endpoint))
	}

	return nil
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
	if maxRetries < 0 {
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
