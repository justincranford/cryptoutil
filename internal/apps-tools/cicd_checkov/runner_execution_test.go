// Copyright (c) 2025-2026 Justin Cranford.
package cicd_checkov

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRunnerExecution(t *testing.T) {
	t.Parallel()

	const (
		mkdirStage    = "mkdir"
		argumentStage = "arguments"
		runStage      = "execute"
		blockedEnv    = "BC_API_KEY=must-not-propagate"
	)

	tests := []struct {
		name      string
		failStage string
		cleanup   bool
		explicit  bool
	}{
		{name: "defaults"},
		{name: "explicit environment and streams", explicit: true},
		{name: "root error", failStage: testStageRoot},
		{name: "configuration error", failStage: "config"},
		{name: "executable error", failStage: "executable"},
		{name: "home error", failStage: mkdirStage},
		{name: "version error", failStage: "verify"},
		{name: "discovery error", failStage: "discover"},
		{name: "unsafe exclusion", failStage: argumentStage},
		{name: "command construction failure", failStage: "command"},
		{name: "scanner error", failStage: runStage},
		{name: "cleanup error", cleanup: true},
		{name: "scanner and cleanup errors", failStage: runStage, cleanup: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			home := filepath.Join(root, "home")
			executable := filepath.Join(root, "checkov")
			injected := errors.New("injected operation failure")
			cleanupErr := errors.New("injected cleanup failure")

			var stages []string

			stage := func(name string) error {
				require.NotContains(t, stages, tc.failStage, "must stop after a failed operation")

				stages = append(stages, name)
				if tc.failStage == name {
					return injected
				}

				return nil
			}

			var stdout, stderr bytes.Buffer

			runner := Runner{Root: root, CheckovPath: executable, Args: []string{testDirectoryFlag, testCurrentDirectory}}
			if tc.explicit {
				runner.Environment = []string{"LANG=explicit", blockedEnv}
				runner.Stdout, runner.Stderr = &stdout, &stderr
			}

			operations := runnerOperations{
				resolveRoot: func(got string) (string, error) {
					require.Equal(t, root, got)

					return root, stage(testStageRoot)
				},
				rejectRemoteConfig: func(got string) error {
					require.Equal(t, root, got)

					return stage("config")
				},
				resolveExecutable: func(got string) (string, error) {
					require.Equal(t, executable, got)

					return executable, stage("executable")
				},
				createHome: func(parent, pattern string) (string, error) {
					require.Empty(t, parent)
					require.Equal(t, "cryptoutil-checkov-home-", pattern)

					return home, stage(mkdirStage)
				},
				removeHome: func(got string) error {
					require.Equal(t, home, got)

					stages = append(stages, "remove")

					if tc.cleanup {
						return cleanupErr
					}

					return nil
				},
				getEnvironment: func() []string {
					require.False(t, tc.explicit)

					return []string{"LANG=inherited", blockedEnv}
				},
				verifyExecutable: func(ctx context.Context, path, directory string, environment []string) error {
					require.Same(t, t.Context(), ctx)
					require.Equal(t, executable, path)
					require.Equal(t, root, directory)
					require.Contains(t, environment, "HOME="+home)
					require.NotContains(t, environment, blockedEnv)

					return stage("verify")
				},
				discoverGitRoots: func(directory string, args []string) ([]string, error) {
					require.Equal(t, root, directory)
					require.Equal(t, runner.Args, args)

					if tc.failStage == argumentStage {
						return []string{testParent}, nil
					}

					return []string{"foreign"}, stage("discover")
				},
				createCommand: func(_ context.Context, path string, args ...string) (*exec.Cmd, error) {
					require.Equal(t, executable, path)
					require.Contains(t, args, testSkipPath)
					require.Contains(t, args, checkovSkipUploadFlag)
					require.Contains(t, args, checkovSkipDownloadFlag)
					require.Contains(t, args, checkovIncludePoliciesFlag)

					return &exec.Cmd{Args: args}, stage("command")
				},
				runCommand: func(command *exec.Cmd) error {
					require.Equal(t, root, command.Dir)

					if tc.explicit {
						require.Same(t, &stdout, command.Stdout)
						require.Same(t, &stderr, command.Stderr)
						require.Contains(t, command.Env, "LANG=explicit")
					} else {
						require.Same(t, os.Stdout, command.Stdout)
						require.Same(t, os.Stderr, command.Stderr)
						require.Contains(t, command.Env, "LANG=inherited")
					}

					return stage(runStage)
				},
			}
			err := runner.runWithOperations(t.Context(), operations)

			switch {
			case tc.failStage == argumentStage:
				require.ErrorContains(t, err, "must be relative")
			case tc.failStage != "":
				require.ErrorIs(t, err, injected)
				require.Contains(t, stages, tc.failStage)
			case tc.cleanup:
				require.ErrorIs(t, err, cleanupErr)
			default:
				require.NoError(t, err)
			}

			if tc.cleanup {
				require.ErrorIs(t, err, cleanupErr)
			}

			created := false

			for _, name := range stages {
				if name == mkdirStage && tc.failStage != mkdirStage {
					created = true
				}
			}

			if created {
				require.Equal(t, "remove", stages[len(stages)-1])
			} else {
				require.NotContains(t, stages, "remove")
			}
		})
	}
}

func TestRunnerRejectsInvalidInputs(t *testing.T) {
	t.Parallel()

	var nilContext context.Context
	require.ErrorContains(t, (Runner{}).Run(nilContext), "must not be nil")
	require.ErrorContains(t, (Runner{Args: []string{testDirectoryFlag, testCurrentDirectory}, Root: filepath.Join(t.TempDir(), "absent")}).Run(t.Context()), "symlinks")
}
