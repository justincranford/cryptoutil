// Copyright (c) 2025-2026 Justin Cranford.
//

//go:build e2e

package test_orch_e2e

import (
	"bytes"
	"context"
	json "encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

const (
	dockerComposeFileFlag = "--file"
)

type composeConfig struct {
	Name     string                          `json:"name"`
	Services map[string]composeConfigService `json:"services"`
	Volumes  map[string]composeConfigVolume  `json:"volumes"`
}

type composeConfigService struct {
	Environment map[string]json.RawMessage `json:"environment"`
	Volumes     []composeConfigMount       `json:"volumes"`
}

type composeConfigMount struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Type   string `json:"type"`
}

type composeConfigVolume struct {
	Name string `json:"name"`
}

type dockerHealthState struct {
	Status string              `json:"Status"`
	Log    []dockerHealthcheck `json:"Log"`
}

type dockerHealthcheck struct {
	End      time.Time `json:"End"`
	ExitCode int       `json:"ExitCode"`
}

// TLSAppHealthStatus describes the last execution of an app's configured Compose healthcheck.
type TLSAppHealthStatus struct {
	State          string
	LastCheckAt    time.Time
	LastCheckError int
}

// ComposeManager manages Docker Compose stack lifecycle for PS-ID TLS E2E tests.
// It starts two compose files (main + test port-expose override) so Go tests
// can directly dial OTel gRPC/HTTP from the host.
type ComposeManager struct {
	spec TLSPSIDSpec
}

// NewComposeManager returns a ComposeManager for the given PS-ID spec.
func NewComposeManager(spec TLSPSIDSpec) *ComposeManager {
	return &ComposeManager{spec: spec}
}

// Start brings up the compose stack services needed for TLS E2E tests.
// It runs pki-init, OTel Collector, Grafana LGTM, and all app variants.
func (m *ComposeManager) Start(ctx context.Context) error {
	startupServices := m.spec.StartupServices()
	args := make([]string, 0, 3+len(startupServices))
	args = append(args, "up", "-d", "--build")
	args = append(args, startupServices...)

	cmd := exec.CommandContext(ctx, "docker", m.dockerComposeArgs(args...)...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("compose up failed for %s: %w", m.spec.PSID, err)
	}

	return nil
}

// IsStackRunning reports whether all runtime services in the existing stack are running.
func (m *ComposeManager) IsStackRunning(ctx context.Context) (bool, error) {
	output, err := m.runCompose(ctx, "ps", "--status", cryptoutilSharedMagic.DockerServiceStateRunning, "--services")
	if err != nil {
		return false, fmt.Errorf("compose ps failed for %s: %w", m.spec.PSID, err)
	}

	runningServices := make(map[string]struct{})
	for _, service := range strings.Fields(string(output)) {
		runningServices[service] = struct{}{}
	}

	expectedServices := make([]string, 0, 2+len(m.spec.AppVariants))

	expectedServices = append(expectedServices, m.spec.OTelServiceName, m.spec.GrafanaServiceName)
	for _, variant := range m.spec.AppVariants {
		expectedServices = append(expectedServices, variant.Name)
	}

	for _, service := range expectedServices {
		if _, ok := runningServices[service]; !ok {
			return false, nil
		}
	}

	return true, nil
}

// HasAnyContainers reports whether this Compose project already has containers, including stopped jobs.
func (m *ComposeManager) HasAnyContainers(ctx context.Context) (bool, error) {
	output, err := m.runCompose(ctx, "ps", "--all", "--quiet")
	if err != nil {
		return false, fmt.Errorf("compose ps failed for %s: %w: %s", m.spec.PSID, err, strings.TrimSpace(string(output)))
	}

	return len(strings.TrimSpace(string(output))) != 0, nil
}

// ServiceEnvironmentValue reads one configured service environment value without logging its value.
func (m *ComposeManager) ServiceEnvironmentValue(ctx context.Context, serviceName, variableName string) (string, error) {
	output, err := m.runCompose(ctx, "config", "--format", "json")
	if err != nil {
		return "", fmt.Errorf("compose config failed for service %s: %w", serviceName, err)
	}

	var configuration composeConfig
	if err := json.Unmarshal(output, &configuration); err != nil {
		return "", fmt.Errorf("decode Compose configuration for service %s: %w", serviceName, err)
	}

	service, ok := configuration.Services[serviceName]
	if !ok {
		return "", fmt.Errorf("compose configuration omitted service %q", serviceName)
	}

	rawValue, ok := service.Environment[variableName]
	if !ok {
		return "", fmt.Errorf("compose configuration for service %q omitted environment variable %q", serviceName, variableName)
	}

	var value string
	if err := json.Unmarshal(rawValue, &value); err != nil {
		return "", fmt.Errorf("decode Compose environment variable %q for service %q: %w", variableName, serviceName, err)
	}

	if value == "" {
		return "", fmt.Errorf("compose environment variable %q for service %q is empty", variableName, serviceName)
	}

	return value, nil
}

// ExistingCertificateVolumes returns existing volumes mounted at certificate-related paths.
func (m *ComposeManager) ExistingCertificateVolumes(ctx context.Context) ([]string, error) {
	composeConfigOutput, err := m.runCompose(ctx, "config", "--format", "json")
	if err != nil {
		return nil, fmt.Errorf("compose config failed for %s: %w", m.spec.PSID, err)
	}

	var configuration composeConfig
	if err := json.Unmarshal(composeConfigOutput, &configuration); err != nil {
		return nil, fmt.Errorf("decode Compose configuration for %s: %w", m.spec.PSID, err)
	}

	if configuration.Name == "" || len(configuration.Volumes) == 0 {
		return nil, fmt.Errorf("compose configuration for %s omitted project or volume names", m.spec.PSID)
	}

	certificateVolumeSources := make(map[string]struct{})

	for _, service := range configuration.Services {
		for _, mount := range service.Volumes {
			if mount.Type == cryptoutilSharedMagic.DockerComposeVolumeMountTypeVolume &&
				mount.Source != "" && strings.Contains(strings.ToLower(mount.Target), "cert") {
				certificateVolumeSources[mount.Source] = struct{}{}
			}
		}
	}

	if len(certificateVolumeSources) == 0 {
		return nil, fmt.Errorf("compose configuration for %s omitted certificate volume mounts; refusing unsafe initialization", m.spec.PSID)
	}

	expectedVolumeNames := make(map[string]struct{}, len(certificateVolumeSources))
	for source := range certificateVolumeSources {
		volume, ok := configuration.Volumes[source]
		if !ok {
			return nil, fmt.Errorf("compose configuration for %s omitted certificate volume %q", m.spec.PSID, source)
		}

		volumeName := volume.Name
		if volumeName == "" {
			volumeName = configuration.Name + "_" + source
		}

		expectedVolumeNames[volumeName] = struct{}{}
	}

	volumeOutput, err := exec.CommandContext(ctx, "docker", cryptoutilSharedMagic.DockerComposeVolumeMountTypeVolume, "ls", "--format", "{{.Name}}").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("docker volume ls failed: %w: %s", err, strings.TrimSpace(string(volumeOutput)))
	}

	existingVolumes := make([]string, 0, len(expectedVolumeNames))
	for _, actualName := range strings.Fields(string(volumeOutput)) {
		if _, ok := expectedVolumeNames[actualName]; ok {
			existingVolumes = append(existingVolumes, actualName)
		}
	}

	sort.Strings(existingVolumes)

	return existingVolumes, nil
}

// StopCollector stops only the Collector service in the existing E2E stack.
func (m *ComposeManager) StopCollector(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "docker", m.dockerComposeArgs("stop", m.spec.OTelServiceName)...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("compose stop failed for Collector %s: %w", m.spec.OTelServiceName, err)
	}

	return nil
}

// StartCollector starts only the Collector service in the existing E2E stack.
func (m *ComposeManager) StartCollector(ctx context.Context) error {
	containerIDsOutput, err := m.runCompose(ctx, "ps", "--all", "--quiet", m.spec.OTelServiceName)
	if err != nil {
		return fmt.Errorf("resolve existing Collector container for %s: %w", m.spec.OTelServiceName, err)
	}

	containerIDs := strings.Fields(string(containerIDsOutput))
	if len(containerIDs) != 1 {
		return fmt.Errorf("expected exactly one existing Collector container for %s, found %d", m.spec.OTelServiceName, len(containerIDs))
	}

	cmd := exec.CommandContext(ctx, "docker", "start", containerIDs[0])

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker start failed for existing Collector container %s: %w: %s", containerIDs[0], err, strings.TrimSpace(string(output)))
	}

	return nil
}

// IsServiceRunning reports whether a named service currently has a running container.
func (m *ComposeManager) IsServiceRunning(ctx context.Context, serviceName string) (bool, error) {
	output, err := m.runCompose(ctx, "ps", "--status", cryptoutilSharedMagic.DockerServiceStateRunning, "--services")
	if err != nil {
		return false, fmt.Errorf("compose ps failed for %s: %w: %s", m.spec.PSID, err, strings.TrimSpace(string(output)))
	}

	for _, runningService := range strings.Fields(string(output)) {
		if runningService == serviceName {
			return true, nil
		}
	}

	return false, nil
}

// CheckAppHealthy checks the actual healthcheck configured for the app's Compose service.
func (m *ComposeManager) CheckAppHealthy(ctx context.Context, variant TLSAppVariantSpec) error {
	status, err := m.AppHealthStatus(ctx, variant)
	if err != nil {
		return err
	}

	if status.State != cryptoutilSharedMagic.DockerServiceHealthHealthy {
		return fmt.Errorf("app %s Compose healthcheck state is %q", variant.Name, status.State)
	}

	if status.LastCheckAt.IsZero() {
		return fmt.Errorf("app %s Compose healthcheck has not completed", variant.Name)
	}

	if status.LastCheckError != 0 {
		return fmt.Errorf("app %s last Compose healthcheck exited with status %d", variant.Name, status.LastCheckError)
	}

	return nil
}

// AppHealthStatus inspects the actual healthcheck configured for an app's Compose service.
func (m *ComposeManager) AppHealthStatus(ctx context.Context, variant TLSAppVariantSpec) (TLSAppHealthStatus, error) {
	if !m.containsAppVariant(variant.Name) {
		return TLSAppHealthStatus{}, fmt.Errorf("app service %q does not belong to PS-ID %q", variant.Name, m.spec.PSID)
	}

	containerIDsOutput, err := m.runCompose(ctx, "ps", "--all", "--quiet", variant.Name)
	if err != nil {
		return TLSAppHealthStatus{}, fmt.Errorf("compose ps failed for app %s: %w: %s", variant.Name, err, strings.TrimSpace(string(containerIDsOutput)))
	}

	containerIDs := strings.Fields(string(containerIDsOutput))
	if len(containerIDs) != 1 {
		return TLSAppHealthStatus{}, fmt.Errorf("expected one container for app %s, found %d", variant.Name, len(containerIDs))
	}

	inspectOutput, err := exec.CommandContext(ctx, "docker", "inspect", "--format={{json .State.Health}}", containerIDs[0]).CombinedOutput()
	if err != nil {
		return TLSAppHealthStatus{}, fmt.Errorf("docker inspect healthcheck failed for app %s: %w: %s", variant.Name, err, strings.TrimSpace(string(inspectOutput)))
	}

	var healthState dockerHealthState
	if err := json.Unmarshal(inspectOutput, &healthState); err != nil {
		return TLSAppHealthStatus{}, fmt.Errorf("decode Docker healthcheck for app %s: %w", variant.Name, err)
	}

	if healthState.Status == "" {
		return TLSAppHealthStatus{}, fmt.Errorf("app %s has no configured Compose healthcheck", variant.Name)
	}

	status := TLSAppHealthStatus{State: healthState.Status}
	if len(healthState.Log) != 0 {
		lastCheck := healthState.Log[len(healthState.Log)-1]
		status.LastCheckAt = lastCheck.End.UTC()
		status.LastCheckError = lastCheck.ExitCode
	}

	return status, nil
}

// ServiceStartedAt returns the Docker start time of a running app service container.
func (m *ComposeManager) ServiceStartedAt(ctx context.Context, variant TLSAppVariantSpec) (time.Time, error) {
	if !m.containsAppVariant(variant.Name) {
		return time.Time{}, fmt.Errorf("app service %q does not belong to PS-ID %q", variant.Name, m.spec.PSID)
	}

	containerIDsOutput, err := m.runCompose(ctx, "ps", "--all", "--quiet", variant.Name)
	if err != nil {
		return time.Time{}, fmt.Errorf("compose ps failed for app %s: %w: %s", variant.Name, err, strings.TrimSpace(string(containerIDsOutput)))
	}

	containerIDs := strings.Fields(string(containerIDsOutput))
	if len(containerIDs) != 1 {
		return time.Time{}, fmt.Errorf("expected one container for app %s, found %d", variant.Name, len(containerIDs))
	}

	inspectOutput, err := exec.CommandContext(ctx, "docker", "inspect", "--format={{.State.StartedAt}}", containerIDs[0]).CombinedOutput()
	if err != nil {
		return time.Time{}, fmt.Errorf("docker inspect failed for app %s: %w: %s", variant.Name, err, strings.TrimSpace(string(inspectOutput)))
	}

	startedAt, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(inspectOutput)))
	if err != nil {
		return time.Time{}, fmt.Errorf("parse Docker start time for app %s: %w", variant.Name, err)
	}

	if startedAt.IsZero() {
		return time.Time{}, fmt.Errorf("app %s container has no valid start time", variant.Name)
	}

	return startedAt.UTC(), nil
}

// Stop tears down the Compose stack while preserving named volumes.
func (m *ComposeManager) Stop(ctx context.Context) error {
	if _, err := m.runCompose(ctx, "down"); err != nil {
		return fmt.Errorf("compose down failed for %s: %w", m.spec.PSID, err)
	}

	return nil
}

func (m *ComposeManager) containsAppVariant(serviceName string) bool {
	for _, variant := range m.spec.AppVariants {
		if variant.Name == serviceName {
			return true
		}
	}

	return false
}

func (m *ComposeManager) runCompose(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "docker", m.dockerComposeArgs(args...)...)

	var stdout, stderr bytes.Buffer

	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		return stdout.Bytes(), fmt.Errorf("docker compose command failed: %w (stdout=%q, stderr=%q)",
			err,
			strings.TrimSpace(stdout.String()),
			strings.TrimSpace(stderr.String()),
		)
	}

	// Compose may emit successful warnings to stderr; command output data comes only from stdout.
	return stdout.Bytes(), nil
}

func (m *ComposeManager) dockerComposeArgs(args ...string) []string {
	composeArgs := make([]string, 0, 5+len(args))
	composeArgs = append(composeArgs,
		"compose",
		dockerComposeFileFlag, m.spec.ComposeFile,
		dockerComposeFileFlag, m.spec.ComposeOverrideFile,
	)
	composeArgs = append(composeArgs, args...)

	return composeArgs
}
