// Copyright (c) 2025-2026 Justin Cranford.
package cicd_checkov

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

func TestCanonicalRepositoryRootFilesystem(t *testing.T) {
	t.Parallel()

	const (
		absoluteStage = "absolute"
		evaluateStage = "evaluate"
		statStage     = "stat"
	)

	tests := []struct {
		name    string
		fail    string
		file    bool
		wantErr string
	}{
		{name: "default root"},
		{name: "absolute resolution", fail: absoluteStage, wantErr: "resolve Checkov repository root"},
		{name: "symlink resolution", fail: evaluateStage, wantErr: testSymlinksError},
		{name: "stat error", fail: statStage, wantErr: "inspect Checkov repository root"},
		{name: "file root", file: true, wantErr: "not a directory"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()

			path := root
			if tc.file {
				path = filepath.Join(root, "file")
				require.NoError(t, os.WriteFile(path, nil, 0o600))
			}

			info, err := os.Stat(path)
			require.NoError(t, err)

			injected := errors.New("injected filesystem failure")

			got, err := canonicalRepositoryRootWithFilesystem("",
				func(input string) (string, error) {
					require.Equal(t, testCurrentDirectory, input)

					if tc.fail == absoluteStage {
						return "", injected
					}

					return root, nil
				},
				func(input string) (string, error) {
					require.Equal(t, root, input)

					if tc.fail == evaluateStage {
						return "", injected
					}

					return root, nil
				},
				func(input string) (os.FileInfo, error) {
					require.Equal(t, root, input)

					if tc.fail == statStage {
						return nil, injected
					}

					return info, nil
				},
			)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				require.Empty(t, got)

				if tc.fail != "" {
					require.ErrorIs(t, err, injected)
				}
			} else {
				require.NoError(t, err)
				require.Equal(t, root, got)
			}
		})
	}
}

func TestResolveCheckovPath(t *testing.T) {
	t.Parallel()

	const (
		customExecutable = "custom-checkov"
		onPath           = "on PATH"
	)

	tests := []struct {
		name    string
		input   string
		fail    bool
		wantErr string
	}{
		{name: "default executable"},
		{name: "named executable", input: customExecutable},
		{name: "relative path", input: filepath.Join("tools", "checkov")},
		{name: "default missing", fail: true, wantErr: onPath},
		{name: "named missing", input: customExecutable, fail: true, wantErr: onPath},
		{name: "absolute error", input: filepath.Join("tools", "checkov"), fail: true, wantErr: "resolve Checkov executable"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			resolved := filepath.Join(t.TempDir(), "checkov")
			injected := errors.New("injected lookup failure")
			resolve := func(input string) (string, error) {
				require.NotEmpty(t, input)

				if tc.fail {
					return "", injected
				}

				return resolved, nil
			}

			got, err := resolveCheckovPathWithLookup(tc.input, resolve, resolve)
			if tc.fail {
				require.ErrorIs(t, err, injected)
				require.ErrorContains(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
				require.Equal(t, resolved, got)
			}
		})
	}

	path := filepath.Join(t.TempDir(), "checkov")
	got, err := resolveCheckovPath(path)
	require.NoError(t, err)
	require.Equal(t, path, got)
}

func TestVerifyPinnedCheckov(t *testing.T) {
	t.Parallel()

	const (
		versionMismatch = "version mismatch"
		diagnostic      = "diagnostic"
	)

	tests := []struct {
		name       string
		output     string
		commandErr bool
		outputErr  bool
		wantErr    string
	}{
		{name: "exact version", output: expectedCheckovVersion},
		{name: "decorated version", output: "Checkov " + expectedCheckovVersion + "\n"},
		{name: "wrong version", output: "0.0.0", wantErr: versionMismatch},
		{name: "version substring", output: expectedCheckovVersion + ".1", wantErr: versionMismatch},
		{name: "command error", commandErr: true, wantErr: "injected"},
		{name: "version process error", output: diagnostic, outputErr: true, wantErr: diagnostic},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			environment := []string{"LANG=C"}
			injected := errors.New("injected command failure")

			err := verifyPinnedCheckovWithCommand(t.Context(), "checkov", root, environment,
				func(ctx context.Context, executable string, args ...string) (*exec.Cmd, error) {
					require.Same(t, t.Context(), ctx)
					require.Equal(t, "checkov", executable)
					require.Equal(t, []string{cryptoutilSharedMagic.CLIVersionFlag}, args)

					if tc.commandErr {
						return nil, injected
					}

					return &exec.Cmd{}, nil
				},
				func(command *exec.Cmd) ([]byte, error) {
					require.Equal(t, root, command.Dir)
					require.Equal(t, environment, command.Env)

					if tc.outputErr {
						return []byte(tc.output), injected
					}

					return []byte(tc.output), nil
				},
			)
			if tc.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.wantErr)
			}
		})
	}

	require.ErrorContains(t, verifyPinnedCheckov(t.Context(), filepath.Join(t.TempDir(), "missing"), t.TempDir(), nil), "check pinned Checkov version")
}

func TestRejectCheckovConfigurationReadAndParseErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		dir  bool
		want string
	}{
		{name: "read directory", dir: true, want: "read Checkov configuration"},
		{name: "invalid YAML", want: "parse Checkov configuration"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()

			path := filepath.Join(root, ".checkov.yaml")
			if tc.dir {
				require.NoError(t, os.Mkdir(path, 0o700))
			} else {
				require.NoError(t, os.WriteFile(path, []byte("key: ["), 0o600))
			}

			require.ErrorContains(t, rejectRemoteCheckovConfiguration(root), tc.want)
		})
	}

	key, found := findBlockedCheckovConfigurationKey(nil)
	require.False(t, found)
	require.Empty(t, key)
	require.NotContains(t, LocalCheckovEnvironment([]string{"malformed"}, t.TempDir()), "malformed")
}
