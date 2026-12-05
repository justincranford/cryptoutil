// Copyright (c) 2025-2026 Justin Cranford.
//

//go:build e2e

package test_orch_e2e_test

import (
	"context"
	"crypto/tls"
	json "encoding/json"
	"fmt"
	http "net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	cryptoutilTestOrchE2E "cryptoutil/internal/apps-framework/service/test_orch_e2e"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

const (
	appStartupLogMessage        = "sidecar health check succeeded"
	grafanaAdminUsername        = "admin"
	grafanaAdminPasswordEnvName = "GF_SECURITY_ADMIN_PASSWORD"
	grafanaLokiServiceNameLabel = "service_name"
)

type grafanaDataSource struct {
	UID  string `json:"uid"`
	Type string `json:"type"`
}

type lokiQueryResponse struct {
	Status string `json:"status"`
	Data   struct {
		Result []struct {
			Stream map[string]string `json:"stream"`
			Values [][]string        `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

func TestOTelApplicationStartupLogDeliveredToLoki(t *testing.T) {
	t.Parallel()

	require.NotEmpty(t, tlsPSIDSpec.AppVariants, "an app variant is required for application-origin log delivery")

	variant := tlsPSIDSpec.AppVariants[0]
	cryptoutilTestOrchE2E.WaitForGrafanaHealth(t, tlsPSIDSpec, cryptoutilSharedMagic.GrafanaTLSE2EHealthTimeout)

	ctx, cancel := context.WithTimeout(context.Background(), cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)
	defer cancel()

	waitForAppHealthy(t, ctx, variant)

	appStartedAt, err := composeManager.ServiceStartedAt(ctx, variant)
	require.NoError(t, err, "read the app container start time for log correlation")

	queryStart := appStartedAt.Add(-cryptoutilSharedMagic.OtelCollectorHealthCheckTimeout)

	queryEnd := appStartedAt.Add(cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)
	if now := time.Now().UTC(); queryEnd.After(now) {
		queryEnd = now
	}

	require.True(t, queryEnd.After(queryStart), "app startup log query window must be non-empty")

	client := newGrafanaAPIClient(t, tlsPSIDSpec)
	defer client.CloseIdleConnections()

	grafanaAdminPassword, err := composeManager.ServiceEnvironmentValue(ctx,
		tlsPSIDSpec.GrafanaServiceName, grafanaAdminPasswordEnvName)
	require.NoError(t, err, "read the Grafana admin password from Compose configuration")

	datasourceUID, err := waitForLokiDataSource(ctx, client, tlsPSIDSpec, grafanaAdminPassword)
	require.NoError(t, err, "find the configured Loki datasource in Grafana")

	query := fmt.Sprintf(`{%s=%q} |= %q`, grafanaLokiServiceNameLabel, variant.OTLPServiceName, appStartupLogMessage)
	deadline := time.Now().UTC().Add(cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)

	ticker := time.NewTicker(cryptoutilSharedMagic.KMSE2EHealthPollInterval)
	defer ticker.Stop()

	var lastQueryErr error

	for {
		found, queryErr := queryLokiStartupLog(
			ctx, client, tlsPSIDSpec, grafanaAdminPassword, datasourceUID, query, variant.OTLPServiceName, queryStart, queryEnd,
		)
		if queryErr == nil && found {
			return
		}

		lastQueryErr = queryErr
		if !time.Now().UTC().Before(deadline) {
			require.NoError(t, lastQueryErr, "query Loki for the app startup log")
			require.Failf(t, "app startup log was not delivered to Loki",
				"no %q log with service.name=%q found between %s and %s",
				appStartupLogMessage, variant.OTLPServiceName, queryStart, queryEnd)
		}

		select {
		case <-ctx.Done():
			require.NoError(t, ctx.Err(), "wait for the app startup log to reach Loki")
		case <-ticker.C:
		}
	}
}

func waitForAppHealthy(t *testing.T, ctx context.Context, variant cryptoutilTestOrchE2E.TLSAppVariantSpec) {
	t.Helper()

	deadline := time.Now().UTC().Add(cryptoutilSharedMagic.OtelTLSE2EHealthTimeout)

	ticker := time.NewTicker(cryptoutilSharedMagic.KMSE2EHealthPollInterval)
	defer ticker.Stop()

	for {
		status, err := composeManager.AppHealthStatus(ctx, variant)
		require.NoError(t, err, "inspect app %q Compose healthcheck", variant.Name)

		if status.State == cryptoutilSharedMagic.DockerServiceHealthHealthy &&
			status.LastCheckError == 0 &&
			!status.LastCheckAt.IsZero() {
			return
		}

		if !time.Now().UTC().Before(deadline) {
			require.Failf(t, "app Compose healthcheck did not become healthy",
				"app %q last healthcheck ended at %s with exit status %d",
				variant.Name, status.LastCheckAt, status.LastCheckError)
		}

		select {
		case <-ctx.Done():
			require.NoError(t, ctx.Err(), "wait for app %q Compose healthcheck", variant.Name)
		case <-ticker.C:
		}
	}
}

func newGrafanaAPIClient(t *testing.T, spec cryptoutilTestOrchE2E.TLSPSIDSpec) *http.Client {
	t.Helper()

	return &http.Client{
		Transport: &http.Transport{
			Proxy: nil,
			TLSClientConfig: &tls.Config{
				MinVersion: tls.VersionTLS13,
				RootCAs:    cryptoutilTestOrchE2E.LoadCACertPool(t, spec.PublicCACertPath),
			},
			DisableKeepAlives: true,
		},
		Timeout: cryptoutilSharedMagic.OtelCollectorHealthCheckTimeout,
	}
}

func findLokiDataSource(
	ctx context.Context,
	client *http.Client,
	spec cryptoutilTestOrchE2E.TLSPSIDSpec,
	grafanaAdminPassword string,
) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("https://127.0.0.1:%d/api/datasources", spec.GrafanaUIPort), nil)
	if err != nil {
		return "", fmt.Errorf("create Grafana datasource request: %w", err)
	}

	request.SetBasicAuth(grafanaAdminUsername, grafanaAdminPassword)

	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("request Grafana datasources: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Grafana datasources returned HTTP %d", response.StatusCode)
	}

	var datasources []grafanaDataSource
	if err := json.NewDecoder(response.Body).Decode(&datasources); err != nil {
		return "", fmt.Errorf("decode Grafana datasources: %w", err)
	}

	for _, datasource := range datasources {
		if strings.EqualFold(datasource.Type, "loki") && datasource.UID != "" {
			return datasource.UID, nil
		}
	}

	return "", fmt.Errorf("Grafana has no configured Loki datasource")
}

func waitForLokiDataSource(
	ctx context.Context,
	client *http.Client,
	spec cryptoutilTestOrchE2E.TLSPSIDSpec,
	grafanaAdminPassword string,
) (string, error) {
	ticker := time.NewTicker(cryptoutilSharedMagic.KMSE2EHealthPollInterval)
	defer ticker.Stop()

	var lastErr error

	for {
		datasourceUID, err := findLokiDataSource(ctx, client, spec, grafanaAdminPassword)
		if err == nil {
			return datasourceUID, nil
		}

		lastErr = err

		select {
		case <-ctx.Done():
			return "", fmt.Errorf("wait for Loki datasource: %w: %w", lastErr, ctx.Err())
		case <-ticker.C:
		}
	}
}

func queryLokiStartupLog(
	ctx context.Context,
	client *http.Client,
	spec cryptoutilTestOrchE2E.TLSPSIDSpec,
	grafanaAdminPassword, datasourceUID, query, serviceName string,
	start, end time.Time,
) (bool, error) {
	endpoint, err := url.Parse(fmt.Sprintf("https://127.0.0.1:%d/api/datasources/proxy/uid/%s/loki/api/v1/query_range",
		spec.GrafanaUIPort, url.PathEscape(datasourceUID)))
	if err != nil {
		return false, fmt.Errorf("parse Loki query URL: %w", err)
	}

	queryValues := endpoint.Query()
	queryValues.Set(cryptoutilSharedMagic.ResponseModeQuery, query)
	queryValues.Set("start", strconv.FormatInt(start.UnixNano(), 10))
	queryValues.Set("end", strconv.FormatInt(end.UnixNano(), 10))
	queryValues.Set("limit", "100")
	endpoint.RawQuery = queryValues.Encode()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return false, fmt.Errorf("create Loki query request: %w", err)
	}

	request.SetBasicAuth(grafanaAdminUsername, grafanaAdminPassword)

	response, err := client.Do(request)
	if err != nil {
		return false, fmt.Errorf("query Loki startup log: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return false, fmt.Errorf("Loki query returned HTTP %d", response.StatusCode)
	}

	var result lokiQueryResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return false, fmt.Errorf("decode Loki query response: %w", err)
	}

	if result.Status != "success" {
		return false, fmt.Errorf("Loki query status is %q", result.Status)
	}

	for _, stream := range result.Data.Result {
		if stream.Stream[grafanaLokiServiceNameLabel] != serviceName {
			continue
		}

		for _, value := range stream.Values {
			if len(value) != 2 {
				continue
			}

			timestamp, err := strconv.ParseInt(value[0], 10, 64)
			if err != nil {
				return false, fmt.Errorf("parse Loki log timestamp %q: %w", value[0], err)
			}

			logTime := time.Unix(0, timestamp).UTC()
			if !logTime.Before(start) && !logTime.After(end) && strings.Contains(value[1], appStartupLogMessage) {
				return true, nil
			}
		}
	}

	return false, nil
}
