// Copyright (c) 2025-2026 Justin Cranford.
//

//go:build e2e

package test_orch_e2e

import (
	"context"
	json "encoding/json"
	"errors"
	"fmt"
	http "net/http"
	"os/exec"
	"strconv"
	"strings"
)

// CheckAppReady runs the app's configured admin readyz command with its effective mTLS identity.
func (m *ComposeManager) CheckAppReady(ctx context.Context, variant TLSAppVariantSpec) (bool, string, error) {
	if !m.containsAppVariant(variant.Name) {
		return false, "", fmt.Errorf("app service %q does not belong to PS-ID %q", variant.Name, m.spec.PSID)
	}

	containerIDsOutput, err := m.runCompose(ctx, "ps", "--all", "--quiet", variant.Name)
	if err != nil {
		return false, "", fmt.Errorf("compose ps failed for app %s: %w", variant.Name, err)
	}

	containerIDs := strings.Fields(string(containerIDsOutput))
	if len(containerIDs) != 1 {
		return false, "", fmt.Errorf("expected one container for app %s, found %d", variant.Name, len(containerIDs))
	}

	inspectOutput, err := exec.CommandContext(
		ctx,
		"docker",
		"inspect",
		"--format={{json .Config.Healthcheck.Test}}",
		containerIDs[0],
	).CombinedOutput()
	if err != nil {
		return false, "", fmt.Errorf("inspect configured healthcheck for app %s: %w: %s", variant.Name, err, strings.TrimSpace(string(inspectOutput)))
	}

	var healthcheckCommand []string
	if err := json.Unmarshal(inspectOutput, &healthcheckCommand); err != nil {
		return false, "", fmt.Errorf("decode configured healthcheck for app %s: %w", variant.Name, err)
	}

	if len(healthcheckCommand) < 3 || healthcheckCommand[0] != "CMD" {
		return false, "", fmt.Errorf("app %s healthcheck is not a direct command", variant.Name)
	}

	readyzCommand := append([]string(nil), healthcheckCommand[1:]...)
	livezIndex := -1

	for index := 1; index < len(readyzCommand); index++ {
		if readyzCommand[index] == "livez" {
			if livezIndex != -1 {
				return false, "", fmt.Errorf("app %s healthcheck contains multiple livez commands", variant.Name)
			}

			livezIndex = index
		}
	}

	if livezIndex == -1 {
		return false, "", fmt.Errorf("app %s healthcheck does not contain a livez command", variant.Name)
	}

	readyzCommand[livezIndex] = "readyz"
	output, err := exec.CommandContext(ctx, "docker", append([]string{"exec", containerIDs[0]}, readyzCommand...)...).CombinedOutput()

	outputText := strings.TrimSpace(string(output))
	if ctx.Err() != nil {
		return false, outputText, fmt.Errorf("docker exec readyz for app %s: %w (output=%q)", variant.Name, ctx.Err(), outputText)
	}

	if err == nil {
		return true, outputText, nil
	}

	var exitErr *exec.ExitError
	// Readyz exits 1 for HTTP non-200 responses; require its diagnostic to exclude Docker failures.
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 && isExpectedAppNotReadyOutput(outputText) {
		return false, outputText, nil
	}

	return false, outputText, fmt.Errorf("docker exec readyz for app %s failed: %w (output=%q)", variant.Name, err, outputText)
}

func isExpectedAppNotReadyOutput(output string) bool {
	firstLine, _, _ := strings.Cut(output, "\n")

	const notReadyPrefix = "❌ Service is not ready (HTTP "
	if !strings.HasPrefix(firstLine, notReadyPrefix) || !strings.HasSuffix(firstLine, ")") {
		return false
	}

	statusCodeText := strings.TrimSuffix(strings.TrimPrefix(firstLine, notReadyPrefix), ")")
	statusCode, err := strconv.Atoi(statusCodeText)

	return err == nil && statusCode >= 100 && statusCode <= 599 && statusCode != http.StatusOK
}
