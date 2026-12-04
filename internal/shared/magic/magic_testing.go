// Copyright (c) 2025-2026 Justin Cranford.
//
//

package magic

import "time"

// TestCleartext - Standard test cleartext for encryption/decryption tests.
var TestCleartext = "Hello, World!"

// Test execution constants.
const (
	// DefaultTestExecutionTimeout - Overall timeout for test execution.
	DefaultTestExecutionTimeout = 5 * time.Minute
	// DefaultTestRetryCount - Number of retries for failed test operations.
	DefaultTestRetryCount = 3
	// DefaultTestRetryDelay - Delay between retry attempts.
	DefaultTestRetryDelay = 1 * time.Second
	// DefaultServerStartupDelay - Delay to allow server to start.
	DefaultServerStartupDelay = 500 * time.Millisecond
	// DefaultHealthCheckInterval - Interval between health check polls.
	DefaultHealthCheckInterval = 1 * time.Second
	// DefaultHealthCheckTimeout - Timeout for health check polling.
	DefaultHealthCheckTimeout = 30 * time.Second
	// DefaultSpinnerInterval - Interval for spinner animation frames.
	DefaultSpinnerInterval = 100 * time.Millisecond
)

// Test data constants.
const (
	// StatusHealthy - Healthy status string.
	StatusHealthy = "HEALTHY"
	// StatusUnhealthy - Unhealthy status string.
	StatusUnhealthy = "UNHEALTHY"
	// TestStatusPass - Test status indicating success.
	TestStatusPass = "PASS"
	// TestStatusFail - Test status indicating failure.
	TestStatusFail = "FAIL"
	// TestStatusSkip - Test status indicating skipped.
	TestStatusSkip = "SKIP"
	// TestStatusEmojiPass - Emoji for passed test status.
	TestStatusEmojiPass = "✅"
	// TestStatusEmojiFail - Emoji for failed test status.
	TestStatusEmojiFail = "❌"
	// TestStatusEmojiSkip - Emoji for skipped test status.
	TestStatusEmojiSkip = "⏭️"
)

// Test execution probability constants - Control the probability of running specific test cases.
// Used for table-driven tests with multiple algorithm variants to reduce test execution time.
// Example: TestProbAlways = 1.0 (100%), TestProbHalf = 0.5 (50%), TestProbThird = 0.333 (33.3%).
const (
	// TestProbAlways - Execute test always (100% probability).
	TestProbAlways = 1.0
	// TestProbHalf - Execute test 50% of the time.
	TestProbHalf = 0.5
	// TestProbThird - Execute test 33.3% of the time.
	TestProbThird = 0.333
	// TestProbQuarter - Execute test 25% of the time.
	TestProbQuarter = 0.25
	// TestProbTenth - Execute test 10% of the time.
	TestProbTenth = 0.1
	// TestProbNever - Never execute test (0% probability), effectively skip.
	TestProbNever = 0.0
)

// Test property iteration counts.
const (
	// TestPropertyIterations - Number of iterations for expensive property tests.
	TestPropertyIterations = 10
)

const (
	// TestTimeoutDockerHealth - Timeout for Docker health checks. Allows for:
	// - postgres: start_period=5s + (interval=5s * retries=5) = up to 30s
	// - cryptoutil: start_period=10s + (interval=5s * retries=5) = up to 35s
	// - dependency chain: healthcheck-secrets → builder → postgres → otel healthcheck sidecar → cryptoutil instances
	// - otel healthcheck sidecar: 10s sleep + (15 retries * 2s) = up to 40s
	// - GitHub Actions runner overhead: shared CPU, network latency, cold starts
	// Total: 5 minutes allows margin for GitHub Actions environment (was 3 min, insufficient).
	TestTimeoutDockerHealth = 300 * time.Second
	// TestTimeoutCryptoutilReady - Timeout for Cryptoutil readiness checks. Cryptoutil needs time to unseal.
	TestTimeoutCryptoutilReady = 30 * time.Second
	// TestTimeoutTestExecution - Overall test execution timeout.
	TestTimeoutTestExecution = 5 * time.Minute
	// TestTimeoutDockerComposeInit - Timeout for Docker Compose services to initialize after startup.
	TestTimeoutDockerComposeInit = 10 * time.Second
	// TestTimeoutServiceRetry - Timeout for service retry intervals. Check frequently.
	TestTimeoutServiceRetry = 2 * time.Second

	// TimeoutTestServerReady - Test server ready timeout.
	TimeoutTestServerReady = 30 * time.Second
	// TimeoutTestServerReadyRetryDelay - Test server ready retry delay.
	TimeoutTestServerReadyRetryDelay = 500 * time.Millisecond

	// TestDefaultServerShutdownTimeout - Default server shutdown timeout duration.
	TestDefaultServerShutdownTimeout = 1 * time.Minute

	// TestTimeoutHTTPRetryInterval - Default HTTP retry interval duration.
	TestTimeoutHTTPRetryInterval = 1 * time.Second
	// TestTimeoutHTTPClient - Default HTTP client timeout duration.
	TestTimeoutHTTPClient = 10 * time.Second

	// TimeoutHTTPHealthRequest - HTTP health request timeout.
	TimeoutHTTPHealthRequest = 5 * time.Second

	// TimeoutGitHubAPIDelay - Delay between GitHub API calls to avoid rate limits.
	TimeoutGitHubAPIDelay = 200 * time.Millisecond
	// TimeoutGitHubAPITimeout - Timeout for GitHub API requests.
	TimeoutGitHubAPITimeout = 10 * time.Second
	// TimeoutGitHubAPICacheTTL - TTL for GitHub API response cache (1 hour).
	TimeoutGitHubAPICacheTTL = 1 * time.Hour

	// GitHubRateLimitRemainingThreshold - Threshold for remaining API calls before adding extra delay.
	GitHubRateLimitRemainingThreshold = 10
	// GitHubRateLimitExtraDelay - Extra delay when remaining API calls are below threshold.
	GitHubRateLimitExtraDelay = 2 * time.Second

	// TestSleepCancelChanContext - 5 milliseconds duration for test delays.
	TestSleepCancelChanContext = 5 * time.Millisecond

	// TestTLSClientRetryWait - 100 milliseconds duration for brief backoff operations.
	TestTLSClientRetryWait = 100 * time.Millisecond
)

// Test server timeout constants.
const (
	// TestTLSServerStartupDelay - TLS server startup delay for tests.
	TestTLSServerStartupDelay = 500 * time.Millisecond
	// TestTLSServerWriteTimeout - TLS server write timeout for tests.
	TestTLSServerWriteTimeout = 500 * time.Millisecond
	// TestTLSServerReadTimeout - TLS server read timeout for tests.
	TestTLSServerReadTimeout = 500 * time.Millisecond
	// TestTLSRetryBaseDelay - Base delay for TLS retry operations in tests.
	TestTLSRetryBaseDelay = 10 * time.Millisecond
	// TestTLSMaxRetries - Maximum retry attempts for TLS operations in tests.
	TestTLSMaxRetries = 3

	// TestHTTPServerStartupDelay - HTTP server startup delay for tests.
	TestHTTPServerStartupDelay = 500 * time.Millisecond
	// TestHTTPServerWriteTimeout - HTTP server write timeout for tests.
	TestHTTPServerWriteTimeout = 500 * time.Millisecond
	// TestHTTPServerReadTimeout - HTTP server read timeout for tests.
	TestHTTPServerReadTimeout = 500 * time.Millisecond
	// TestHTTPRetryBaseDelay - Base delay for HTTP retry operations in tests.
	TestHTTPRetryBaseDelay = 10 * time.Millisecond
	// TestHTTPMaxRetries - Maximum retry attempts for HTTP operations in tests.
	TestHTTPMaxRetries = 3
)

// Test duration constants.
const (
	// TestNegativeInt - Negative integer for testing invalid inputs (e.g., MaxPathLen).
	TestNegativeInt = -1
	// TestNegativeDuration - Negative duration for testing invalid inputs.
	TestNegativeDuration = -1 * time.Nanosecond
	// TestHourDuration - One hour duration for testing.
	TestHourDuration = time.Hour
	// TestTimestampTolerance - Allowed timestamp difference in tests.
	TestTimestampTolerance = 5 * time.Second
)

// Test polling and shutdown constants (shared across testmain_test.go files).
const (
	// TestPollReadyTimeout - Timeout for server readiness polling in tests.
	TestPollReadyTimeout = 10 * time.Second
	// TestPollReadyInterval - Interval between readiness checks in tests.
	TestPollReadyInterval = 100 * time.Millisecond
	// TestServerShutdownTimeout - Timeout for server shutdown in tests.
	TestServerShutdownTimeout = 5 * time.Second
	// TestIntegrationTimeout - Overall timeout for integration tests.
	TestIntegrationTimeout = 60 * time.Second
)

// Test settings constants.
const (
	// TestDefaultLogLevelAll - All log level for comprehensive logging.
	TestDefaultLogLevelAll = "ALL"

	// TestDefaultDevMode - Default dev mode flag for tests.
	TestDefaultDevMode = true

	// TestDefaultRateLimitBrowserIP - Default browser IP rate limit.
	TestDefaultRateLimitBrowserIP = 1000
	// TestDefaultRateLimitServiceIP - Default service IP rate limit.
	TestDefaultRateLimitServiceIP = 500

	// TestDefaultServerIdleTimeout - Idle timeout for test server connections (30 seconds).
	TestDefaultServerIdleTimeout = 30 * time.Second
	// TestDefaultServerReadHeaderTimeout - Header read timeout for test server (10 seconds).
	TestDefaultServerReadHeaderTimeout = 10 * time.Second
	// TestDefaultServerMaxHeaderBytes - Maximum header bytes for test server (1MB).
	TestDefaultServerMaxHeaderBytes = 1 << 20

	// TestReportWidth - Standard width for test summary reports.
	TestReportWidth = 80
)

// Test data for mock system information.
const (
	// MockRuntimeGoArch - Mock architecture for testing.
	MockRuntimeGoArch = "amd64"
	// MockRuntimeGoOS - Mock operating system for testing.
	MockRuntimeGoOS = "linux"
	// MockCPUVendorID - Mock CPU vendor ID for testing.
	MockCPUVendorID = "GenuineIntel"
	// MockCPUFamily - Mock CPU family identifier for testing.
	MockCPUFamily = "6"
	// MockCPUModel - Mock CPU model identifier for testing.
	MockCPUModel = "0"
	// MockCPUModelName - Mock CPU model name for testing.
	MockCPUModelName = "Intel(R) Core(TM) i7-8550U"
	// MockHostname - Mock hostname for testing.
	MockHostname = "mock-hostname"
	// MockHostID - Mock host ID for testing.
	MockHostID = "mock-host-id"
	// MockUserID - Mock user ID for testing.
	MockUserID = "mock-user-id-1000"
	// MockGroupID - Mock group ID for testing.
	MockGroupID = "mock-group-id-1000"
	// MockUsername - Mock username for testing.
	MockUsername = "mock-username"
	// MockCPUCount - Mock number of CPUs for testing.
	MockCPUCount = 4
	// MockRAMMB - Mock RAM size in MB for testing (8GB).
	MockRAMMB = 8192

	// Shared filename/extension constants currently used by tooling packages.
	YML                        = "yml"
	YAML                       = "yaml"
	COMPOSE_YML                = "compose.yml"
	COMPOSE_APPS_YML           = "compose-apps.yml"
	COMPOSE_APPS_OVERRIDES_YML = "compose-apps-overrides.yml"
	COMPOSE_POSTGRES_YML       = "compose-postgres.yml"
	COMPOSE_YAML               = "compose.yaml"
	DOCKER_COMPOSE_YML         = "docker-compose.yml"
	ECDSA                      = "ECDSA"
)

// Test cryptographic algorithm constants for E2E tests.
const (
	// TestJwkJwsAlgorithm - JWS algorithm for elastic key signing in tests.
	TestJwkJwsAlgorithm = "RS256"

	// TestRSAKeySize - RSA key size for test certificate generation.
	TestRSAKeySize = 2048
	// TestRandomStringLength32 - Standard random string length for tokens.
	TestRandomStringLength32 = 32
	// TestRandomStringLength16 - Short random string length for session IDs.
	TestRandomStringLength16 = 16
	// TestRandomStringLength64 - Long random string length for ID tokens.
	TestRandomStringLength64 = 64
	// TestRandomStringLength256 - Large random payload length for property tests.
	TestRandomStringLength256 = 256
	// TestRandomStringLength1024 - Extra-large random payload length for property tests.
	TestRandomStringLength1024 = 1024
	// TestTokenExpirationSeconds - Standard token expiration time in seconds.
	TestTokenExpirationSeconds = 3600
	// TestServiceStartupDelaySeconds - Delay to allow services to start.
	TestServiceStartupDelaySeconds = 3
	// TestHTTPHealthTimeoutSeconds - HTTP health check timeout.
	TestHTTPHealthTimeoutSeconds = 5
	// TestAuthZServerPort - Mock authorization server port for standalone E2E tests.
	// NOTE: Used by internal/apps/identity/test/e2e/mock_services.go for in-process mock servers.
	// These are NOT deployment ports. Ideally should use port 0 for dynamic allocation.
	TestAuthZServerPort = 8080
	// TestIDPServerPort - Mock identity provider server port for standalone E2E tests.
	TestIDPServerPort = 8081
	// TestResourceServerPort - Mock resource server port for standalone E2E tests.
	TestResourceServerPort = 8082
	// TestSPARPServerPort - Mock SPA relying party server port for standalone E2E tests.
	TestSPARPServerPort = 8083
)

// E2E test timeout and OS constants.
const (
	// DefaultE2EHealthPollInterval is the polling cadence for E2E health checks.
	DefaultE2EHealthPollInterval = 2 * time.Second

	// E2EHTTPClientTimeout is the default HTTP client timeout for E2E tests.
	E2EHTTPClientTimeout = 10 * time.Second

	// OSNameWindows is the runtime.GOOS value for Windows.
	OSNameWindows = "windows"
)

// Unit test poll interval and timeout constants for e2e_infra package tests.
// These are intentionally short to keep unit tests fast.
const (
	// TestUnitPollInterval is the health poll interval used in unit tests
	// to exercise the retry loop quickly (10ms → fast tick in WaitForHealth unit tests).
	TestUnitPollInterval = 10 * time.Millisecond
	// TestUnitShortDelay is a short delay for unit test fixtures.
	TestUnitShortDelay = 10 * time.Millisecond
	// TestUnitShortDuration is a short duration for unit test fixtures.
	TestUnitShortDuration = 20 * time.Millisecond
	// TestUnitDefaultTimeout is the standard timeout for unit test operations.
	TestUnitDefaultTimeout = 5 * time.Second

	// TestUnitHTTPClientTimeout is the HTTP client timeout used in unit tests
	// that need a short timeout for connection-error testing.
	TestUnitHTTPClientTimeout = 5 * time.Millisecond

	// TestUnitShortTimeout is a short overall timeout for unit tests that need
	// a few ticks before triggering the timeout path.
	TestUnitShortTimeout = 50 * time.Millisecond

	// TestUnitMediumTimeout is a medium overall timeout used in unit tests that
	// need slightly more ticks (e.g. non-OK status retry path).
	TestUnitMediumTimeout = 60 * time.Millisecond

	// TestUnitHealthCheckTimeout allows health-check success tests to tolerate
	// scheduling delays while keeping failures bounded.
	TestUnitHealthCheckTimeout = time.Second
)

var (
	// TestJwkJweAlgorithm - JWE algorithm for elastic key encryption in tests.
	TestJwkJweAlgorithm = "A256GCM/A256KW"
	// TestElasticKeyImportAllowed - Default import allowed setting for test elastic keys.
	TestElasticKeyImportAllowed = false
	// TestElasticKeyVersioningAllowed - Default versioning allowed setting for test elastic keys.
	TestElasticKeyVersioningAllowed = true
)
