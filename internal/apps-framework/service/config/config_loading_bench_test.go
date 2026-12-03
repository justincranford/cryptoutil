// Copyright (c) 2025-2026 Justin Cranford.
//
//

package config_test

import (
	"os"
	"path/filepath"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/require"

	cryptoutilAppsFrameworkServiceConfig "cryptoutil/internal/apps-framework/service/config"
)

const (
	benchmarkEnvBindPrivatePort = "CRYPTOUTIL_BIND_PRIVATE_PORT"
	benchmarkEnvLogLevel        = "CRYPTOUTIL_LOG_LEVEL"
)

// BenchmarkYAMLFileLoading benchmarks the performance of loading and parsing YAML configuration files.
// Measures the time to read and parse a YAML file into ServiceFrameworkServerSettings.
func BenchmarkYAMLFileLoading(b *testing.B) {
	// Create temp directory for test YAML files.
	tempDir := b.TempDir()
	configPath := filepath.Join(tempDir, "test-config.yml")

	// Create realistic YAML config file.
	configContent := `log-level: INFO
dev-mode: false
bind-public-protocol: https
bind-public-address: 192.168.1.100
bind-public-port: 8080
bind-private-protocol: https
bind-private-address: 127.0.0.1
bind-private-port: 9090
database-url: "postgres://user:pass@localhost:5432/testdb"
browser-ip-rate-limit: 100
service-ip-rate-limit: 100
otlp-endpoint: "http://otel-collector:4317"
tls-public-dns-names: ["api.example.com"]
tls-private-dns-names: ["localhost"]
`

	err := os.WriteFile(configPath, []byte(configContent), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(b, err)

	b.ResetTimer() // Reset timer after setup.

	for i := 0; i < b.N; i++ {
		// Benchmark ParseWithFlagSet with fresh FlagSet per iteration (prevents "flag redefined" panic).
		fs := pflag.NewFlagSet("bench", pflag.ContinueOnError)

		_, err := cryptoutilAppsFrameworkServiceConfig.ParseWithFlagSet(
			fs,
			[]string{testStart, cryptoutilSharedMagic.IdentityCLIFlagConfig, configPath},
			false, // Don't exit on help
		)
		if err != nil {
			b.Fatalf("Parse failed: %v", err)
		}
	}
}

// BenchmarkConfigValidation benchmarks the performance of validateConfiguration.
// Tests validation overhead on a realistic production configuration.
func BenchmarkConfigValidation(b *testing.B) {
	// Create realistic production configuration.
	// Note: We can't directly call validateConfiguration (it's not exported),
	// so we benchmark Parse which includes validation.
	tempDir := b.TempDir()
	configPath := filepath.Join(tempDir, "validation-bench.yml")

	configContent := `log-level: INFO
dev-mode: false
bind-public-protocol: https
bind-public-address: 192.168.1.100
bind-public-port: 8080
bind-private-protocol: https
bind-private-address: 127.0.0.1
bind-private-port: 9090
database-url: "postgres://user:pass@localhost:5432/testdb"
browser-ip-rate-limit: 100
service-ip-rate-limit: 100
otlp-endpoint: "http://otel-collector:4317"
tls-public-dns-names: ["api.example.com", "www.example.com"]
tls-private-dns-names: ["localhost"]
tls-public-ip-addresses: ["192.168.1.100"]
tls-private-ip-addresses: ["127.0.0.1"]
cors-allowed-origins: ["http://localhost:3000", "https://app.example.com"]
allowed-ips: ["192.168.1.0/24", "10.0.0.0/8"]
`

	err := os.WriteFile(configPath, []byte(configContent), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(b, err)

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		// ParseWithFlagSet includes validation, so this benchmarks both parsing + validation.
		// Use fresh FlagSet per iteration to prevent "flag redefined" panic.
		fs := pflag.NewFlagSet("bench", pflag.ContinueOnError)

		_, err := cryptoutilAppsFrameworkServiceConfig.ParseWithFlagSet(
			fs,
			[]string{testStart, cryptoutilSharedMagic.IdentityCLIFlagConfig, configPath},
			false,
		)
		if err != nil {
			b.Fatalf("Parse failed: %v", err)
		}
	}
}

// BenchmarkConfigMerging benchmarks the performance of merging configuration from multiple sources.
// Tests config file + CLI parameters + environment variables merging.
func BenchmarkConfigMerging(b *testing.B) {
	// Create temp directory and config file.
	tempDir := b.TempDir()
	configPath := filepath.Join(tempDir, "base-config.yml")

	// Base config from file.
	configContent := `log-level: INFO
dev-mode: false
bind-public-protocol: https
bind-public-address: 192.168.1.100
bind-public-port: 8080
database-url: "postgres://user:pass@localhost:5432/testdb"
browser-ip-rate-limit: 100
service-ip-rate-limit: 100
otlp-endpoint: "http://otel-collector:4317"
`

	err := os.WriteFile(configPath, []byte(configContent), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(b, err)

	environment := map[string]string{
		benchmarkEnvBindPrivatePort: "9191",
		benchmarkEnvLogLevel:        cryptoutilSharedMagic.LOG_LEVEL_DEBUG,
	}

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		// Benchmark ParseWithFlagSet with config file + CLI overrides + env vars.
		// This tests the full merging logic: file → env vars → CLI flags.
		// Use fresh FlagSet per iteration to prevent "flag redefined" panic.
		fs := pflag.NewFlagSet("bench", pflag.ContinueOnError)

		_, err := cryptoutilAppsFrameworkServiceConfig.ParseWithFlagSetAndGetenv(
			fs,
			[]string{
				testStart,
				cryptoutilSharedMagic.IdentityCLIFlagConfig, configPath,
				"--bind-private-address", cryptoutilSharedMagic.IPv4Loopback, // CLI override.
			},
			false,
			func(key string) (string, bool) {
				value, ok := environment[key]

				return value, ok
			},
		)
		if err != nil {
			b.Fatalf("Parse failed: %v", err)
		}
	}
}
