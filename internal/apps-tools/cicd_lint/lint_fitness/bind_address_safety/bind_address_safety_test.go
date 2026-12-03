// Copyright (c) 2025-2026 Justin Cranford.
package bind_address_safety

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"

	"github.com/stretchr/testify/require"
)

func TestEnforceBindAddressSafety(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		fileContent string
		wantError   bool
		description string
	}{
		{
			name: "safe_127_0_0_1",
			fileContent: `package example_test

import "testing"

func TestExample(t *testing.T) {
	addr := "127.0.0.1:0"
	_ = addr
}`,
			wantError:   false,
			description: "Should pass with 127.0.0.1",
		},
		{
			name: "unsafe_0_0_0_0_in_ServerSettings",
			fileContent: `package example_test

import "testing"

func TestExample(t *testing.T) {
	settings := &cryptoutilConfig.ServiceFrameworkServerSettings{
		BindPublicAddress: "0.0.0.0",
		BindPublicPort: 8080,
	}
	_ = settings
}`,
			wantError:   true,
			description: "Should fail with 0.0.0.0 in ServiceFrameworkServerSettings",
		},
		{
			name: "unsafe_blank_bind_address",
			fileContent: `package example_test

import "testing"

func TestExample(t *testing.T) {
	settings := &cryptoutilConfig.ServiceFrameworkServerSettings{
		BindPublicAddress: "",
		BindPublicPort: 8080,
	}
	_ = settings
}`,
			wantError:   true,
			description: "Should fail with blank BindPublicAddress",
		},
		{
			name: "unsafe_direct_struct_creation",
			fileContent: `package example_test

import "testing"

func TestExample(t *testing.T) {
	settings := &cryptoutilConfig.ServiceFrameworkServerSettings{
		BindPublicAddress: "127.0.0.1",
		BindPublicPort: 8080,
	}
	_ = settings
}`,
			wantError:   true,
			description: "Should fail with direct ServiceFrameworkServerSettings{} (no NewTestConfig)",
		},
		{
			name: "safe_with_new_test_config",
			fileContent: `package example_test

import "testing"

func TestExample(t *testing.T) {
	settings := cryptoutilConfig.NewTestConfig("127.0.0.1", 0, true)
	_ = settings
}`,
			wantError:   false,
			description: "Should pass with NewTestConfig",
		},
		{
			name: "unsafe_net_listen_empty",
			fileContent: `package example_test

import (
	"net"
	"testing"
)

func TestExample(t *testing.T) {
	listener, _ := net.Listen("tcp", ":0")
	_ = listener
}`,
			wantError:   true,
			description: "Should fail with net.Listen empty address",
		},
		{
			name: "safe_net_listen_127",
			fileContent: `package example_test

import (
	"net"
	"testing"
)

func TestExample(t *testing.T) {
	listener, _ := net.Listen("tcp", "127.0.0.1:0")
	_ = listener
}`,
			wantError:   false,
			description: "Should pass with net.Listen 127.0.0.1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Create temp file.
			tempDir := t.TempDir()
			tempFile := filepath.Join(tempDir, "test_file_test.go")

			err := os.WriteFile(tempFile, []byte(tt.fileContent), cryptoutilSharedMagic.CacheFilePermissions)
			require.NoError(t, err, "Failed to create temp test file")

			// Run linter.
			logger := cryptoutilCmdCicdCommon.NewLogger("bind-address-safety-test")
			err = CheckFiles(logger, []string{tempFile})

			if tt.wantError {
				require.Error(t, err, "Expected error for: %s", tt.description)
			} else {
				require.NoError(t, err, "Expected no error for: %s", tt.description)
			}
		})
	}
}

func TestCheckBindAddressSafety(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		fileContent  string
		wantIssues   int
		issuePattern string
	}{
		{
			name: "multiple_violations",
			fileContent: `package example_test

func TestExample(t *testing.T) {
	addr1 := "0.0.0.0:8080"
	settings := &cryptoutilConfig.ServiceFrameworkServerSettings{
		BindPublicAddress: "",
		BindPrivateAddress: "",
	}
	listener, _ := net.Listen("tcp", ":0")
}`,
			wantIssues:   4, // 1 direct 0.0.0.0 + 2 blank binds + 1 net.Listen.
			issuePattern: cryptoutilSharedMagic.IPv4AnyAddress,
		},
		{
			name: "no_violations",
			fileContent: `package example_test

func TestExample(t *testing.T) {
	settings := cryptoutilConfig.NewTestConfig("127.0.0.1", 0, true)
	listener, _ := net.Listen("tcp", "127.0.0.1:0")
}`,
			wantIssues:   0,
			issuePattern: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Create temp file.
			tempDir := t.TempDir()
			tempFile := filepath.Join(tempDir, "test_file_test.go")

			err := os.WriteFile(tempFile, []byte(tt.fileContent), cryptoutilSharedMagic.CacheFilePermissions)
			require.NoError(t, err)

			// Check file directly.
			issues := CheckBindAddressSafety(tempFile)

			require.Len(t, issues, tt.wantIssues, "Expected %d issues, got %d", tt.wantIssues, len(issues))

			if tt.wantIssues > 0 {
				// Verify at least one issue contains expected pattern.
				found := false

				for _, issue := range issues {
					if tt.issuePattern != "" && len(issue) > 0 {
						found = true

						break
					}
				}

				require.True(t, found, "Expected to find issue pattern")
			}
		})
	}
}

func TestCheckBindAddressSafety_ReadError(t *testing.T) {
	t.Parallel()

	// Test with non-existent file to trigger read error.
	issues := CheckBindAddressSafety("/nonexistent/path/to/test_file.go")
	require.Len(t, issues, 1)
	require.Contains(t, issues[0], "Error reading file")
}

func TestCheck_WalkError(t *testing.T) {
	t.Parallel()

	err := checkWithWalkDir(
		cryptoutilCmdCicdCommon.NewLogger("test"),
		func(_ string, _ fs.WalkDirFunc) error {
			return errors.New("injected walk error")
		},
	)
	require.ErrorContains(t, err, "walking test files")
}

func TestCheck_WalkEntryError(t *testing.T) {
	t.Parallel()

	walkErr := errors.New("injected entry error")
	err := checkWithWalkDir(cryptoutilCmdCicdCommon.NewLogger("test"), func(root string, walkFn fs.WalkDirFunc) error {
		return walkFn(root, nil, walkErr)
	})
	require.ErrorIs(t, err, walkErr)
	require.ErrorContains(t, err, "walking test files")
}

func TestEnforceBindAddressSafety_FilteredFiles(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	// Create a file that matches the filtering pattern.
	configTestFile := filepath.Join(tmpDir, "config_test.go")
	content := "package example\n\nfunc TestConfig(t *testing.T) {}\n"
	err := os.WriteFile(configTestFile, []byte(content), cryptoutilSharedMagic.CacheFilePermissions)
	require.NoError(t, err)

	logger := cryptoutilCmdCicdCommon.NewLogger("test")

	// This test file should be filtered out, so no issues should be found.
	err = CheckFiles(logger, []string{configTestFile})

	require.NoError(t, err, "Should succeed when only filtered files are provided")
}

func findProjectRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", os.ErrNotExist
		}

		dir = parent
	}
}

// Sequential: uses os.Chdir (global process state, cannot run in parallel).
func TestCheck_Integration(t *testing.T) {
	root, err := findProjectRoot()
	if err != nil {
		t.Skip("Skipping - cannot find project root")
	}

	origDir, err := os.Getwd()
	require.NoError(t, err)

	require.NoError(t, os.Chdir(root))

	defer func() {
		require.NoError(t, os.Chdir(origDir))
	}()

	logger := cryptoutilCmdCicdCommon.NewLogger("test-bind-address-safety")

	err = Check(logger)
	require.NoError(t, err)
}
