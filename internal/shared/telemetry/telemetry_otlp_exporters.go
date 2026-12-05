// Copyright (c) 2025-2026 Justin Cranford.
//

package telemetry

import (
	"context"
	"fmt"

	grpcLogExporter "go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	httpLogExporter "go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	grpcMetricExporter "go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	httpMetricExporter "go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	grpcTraceExporterotlptracegrpc "go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	httpTraceExporterotlptracehttp "go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"

	logSdk "go.opentelemetry.io/otel/sdk/log"
	metricSdk "go.opentelemetry.io/otel/sdk/metric"
	traceSdk "go.opentelemetry.io/otel/sdk/trace"
)

func newOTLPLogsExporter(ctx context.Context, settings *TelemetrySettings) (logSdk.Exporter, error) {
	isHTTP, isHTTPS, isGRPC, isGRPCS, endpoint, err := parseProtocolAndEndpoint(&settings.OTLPEndpoint)
	if err != nil {
		return nil, fmt.Errorf("failed to parse OTLP endpoint: %w", err)
	}

	var otelExporter logSdk.Exporter
	if isHTTP {
		otelExporter, err = httpLogExporter.New(ctx, httpLogExporter.WithEndpoint(*endpoint), httpLogExporter.WithInsecure())
	} else if isHTTPS {
		httpLogOpts := []httpLogExporter.Option{httpLogExporter.WithEndpoint(*endpoint)}

		if settings.OTLPTLSCertFile != "" {
			tlsCfg, tlsErr := buildOTLPTLSConfig(settings)
			if tlsErr != nil {
				return nil, fmt.Errorf("configure Otel HTTPS logs TLS failed: %w", tlsErr)
			}

			httpLogOpts = append(httpLogOpts, httpLogExporter.WithTLSClientConfig(tlsCfg))
		}

		otelExporter, err = httpLogExporter.New(ctx, httpLogOpts...)
	} else if isGRPC {
		otelExporter, err = grpcLogExporter.New(ctx, grpcLogExporter.WithEndpoint(*endpoint), grpcLogExporter.WithInsecure())
	} else if isGRPCS {
		grpcLogOpts := make([]grpcLogExporter.Option, 0, 2)
		grpcLogOpts = append(grpcLogOpts, grpcLogExporter.WithEndpoint(*endpoint))

		creds, credsErr := buildOTLPGRPCCredentials(settings)
		if credsErr != nil {
			return nil, fmt.Errorf("configure Otel gRPC logs TLS failed: %w", credsErr)
		}

		grpcLogOpts = append(grpcLogOpts, grpcLogExporter.WithTLSCredentials(creds))
		otelExporter, err = grpcLogExporter.New(ctx, grpcLogOpts...)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to create OTLP logs exporter: %w", err)
	}

	return otelExporter, nil
}

func newOTLPMetricsExporter(ctx context.Context, settings *TelemetrySettings) (metricSdk.Exporter, error) {
	isHTTP, isHTTPS, isGRPC, isGRPCS, endpoint, err := parseProtocolAndEndpoint(&settings.OTLPEndpoint)
	if err != nil {
		return nil, fmt.Errorf("failed to parse OTLP endpoint: %w", err)
	}

	var otelExporter metricSdk.Exporter
	if isHTTP {
		otelExporter, err = httpMetricExporter.New(ctx, httpMetricExporter.WithEndpoint(*endpoint), httpMetricExporter.WithInsecure())
	} else if isHTTPS {
		httpMetricOpts := []httpMetricExporter.Option{httpMetricExporter.WithEndpoint(*endpoint)}

		if settings.OTLPTLSCertFile != "" {
			tlsCfg, tlsErr := buildOTLPTLSConfig(settings)
			if tlsErr != nil {
				return nil, fmt.Errorf("configure Otel HTTPS metrics TLS failed: %w", tlsErr)
			}

			httpMetricOpts = append(httpMetricOpts, httpMetricExporter.WithTLSClientConfig(tlsCfg))
		}

		otelExporter, err = httpMetricExporter.New(ctx, httpMetricOpts...)
	} else if isGRPC {
		otelExporter, err = grpcMetricExporter.New(ctx, grpcMetricExporter.WithEndpoint(*endpoint), grpcMetricExporter.WithInsecure())
	} else if isGRPCS {
		grpcMetricOpts := make([]grpcMetricExporter.Option, 0, 2)
		grpcMetricOpts = append(grpcMetricOpts, grpcMetricExporter.WithEndpoint(*endpoint))

		creds, credsErr := buildOTLPGRPCCredentials(settings)
		if credsErr != nil {
			return nil, fmt.Errorf("configure Otel gRPC metrics TLS failed: %w", credsErr)
		}

		grpcMetricOpts = append(grpcMetricOpts, grpcMetricExporter.WithTLSCredentials(creds))
		otelExporter, err = grpcMetricExporter.New(ctx, grpcMetricOpts...)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to create OTLP metrics exporter: %w", err)
	}

	return otelExporter, nil
}

func newOTLPTracesExporter(ctx context.Context, settings *TelemetrySettings) (traceSdk.SpanExporter, error) {
	isHTTP, isHTTPS, isGRPC, isGRPCS, endpoint, err := parseProtocolAndEndpoint(&settings.OTLPEndpoint)
	if err != nil {
		return nil, fmt.Errorf("failed to parse OTLP endpoint: %w", err)
	}

	var otelExporter traceSdk.SpanExporter
	if isHTTP {
		otelExporter, err = httpTraceExporterotlptracehttp.New(ctx, httpTraceExporterotlptracehttp.WithEndpoint(*endpoint), httpTraceExporterotlptracehttp.WithInsecure())
	} else if isHTTPS {
		httpTraceOpts := []httpTraceExporterotlptracehttp.Option{httpTraceExporterotlptracehttp.WithEndpoint(*endpoint)}

		if settings.OTLPTLSCertFile != "" {
			tlsCfg, tlsErr := buildOTLPTLSConfig(settings)
			if tlsErr != nil {
				return nil, fmt.Errorf("configure Otel HTTPS traces TLS failed: %w", tlsErr)
			}

			httpTraceOpts = append(httpTraceOpts, httpTraceExporterotlptracehttp.WithTLSClientConfig(tlsCfg))
		}

		otelExporter, err = httpTraceExporterotlptracehttp.New(ctx, httpTraceOpts...)
	} else if isGRPC {
		otelExporter, err = grpcTraceExporterotlptracegrpc.New(ctx, grpcTraceExporterotlptracegrpc.WithEndpoint(*endpoint), grpcTraceExporterotlptracegrpc.WithInsecure())
	} else if isGRPCS {
		grpcTraceOpts := make([]grpcTraceExporterotlptracegrpc.Option, 0, 2)
		grpcTraceOpts = append(grpcTraceOpts, grpcTraceExporterotlptracegrpc.WithEndpoint(*endpoint))

		creds, credsErr := buildOTLPGRPCCredentials(settings)
		if credsErr != nil {
			return nil, fmt.Errorf("configure Otel gRPC traces TLS failed: %w", credsErr)
		}

		grpcTraceOpts = append(grpcTraceOpts, grpcTraceExporterotlptracegrpc.WithTLSCredentials(creds))
		otelExporter, err = grpcTraceExporterotlptracegrpc.New(ctx, grpcTraceOpts...)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to create OTLP traces exporter: %w", err)
	}

	return otelExporter, nil
}
