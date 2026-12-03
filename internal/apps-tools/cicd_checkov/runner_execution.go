// Copyright (c) 2025-2026 Justin Cranford.
package cicd_checkov

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// Runner configures one local Checkov directory-mode invocation.
type Runner struct {
	Root        string
	CheckovPath string
	Args        []string
	Environment []string
	Stdout      io.Writer
	Stderr      io.Writer
}

type runnerOperations struct {
	resolveRoot        func(string) (string, error)
	rejectRemoteConfig func(string) error
	resolveExecutable  func(string) (string, error)
	createHome         func(string, string) (string, error)
	removeHome         func(string) error
	getEnvironment     func() []string
	verifyExecutable   func(context.Context, string, string, []string) error
	discoverGitRoots   func(string, []string) ([]string, error)
	createCommand      func(context.Context, string, ...string) (*exec.Cmd, error)
	runCommand         func(*exec.Cmd) error
}

// Run scans the complete repository directory with local-only Checkov settings.
func (runner Runner) Run(ctx context.Context) error {
	return runner.runWithOperations(ctx, runnerOperations{
		resolveRoot: canonicalRepositoryRoot, rejectRemoteConfig: rejectRemoteCheckovConfiguration,
		resolveExecutable: resolveCheckovPath, createHome: os.MkdirTemp, removeHome: os.RemoveAll,
		getEnvironment: os.Environ, verifyExecutable: verifyPinnedCheckov, discoverGitRoots: DiscoverNestedGitRoots,
		createCommand: pinnedCommandContext, runCommand: (*exec.Cmd).Run,
	})
}

func (runner Runner) runWithOperations(ctx context.Context, operations runnerOperations) (runErr error) {
	if ctx == nil {
		return errors.New("checkov runner context must not be nil")
	}

	args, err := normalizeCheckovArguments(runner.Args)
	if err != nil {
		return err
	}

	root, err := operations.resolveRoot(runner.Root)
	if err != nil {
		return err
	}

	if err := operations.rejectRemoteConfig(root); err != nil {
		return err
	}

	checkovPath, err := operations.resolveExecutable(runner.CheckovPath)
	if err != nil {
		return err
	}

	homeDirectory, err := operations.createHome("", "cryptoutil-checkov-home-")
	if err != nil {
		return fmt.Errorf("create isolated Checkov home directory: %w", err)
	}
	defer func() {
		if cleanupErr := operations.removeHome(homeDirectory); cleanupErr != nil {
			runErr = errors.Join(runErr, fmt.Errorf("remove isolated Checkov home directory: %w", cleanupErr))
		}
	}()

	sourceEnvironment := runner.Environment
	if sourceEnvironment == nil {
		sourceEnvironment = operations.getEnvironment()
	}

	environment := LocalCheckovEnvironment(sourceEnvironment, homeDirectory)
	if err := operations.verifyExecutable(ctx, checkovPath, root, environment); err != nil {
		return err
	}

	nestedGitRoots, err := operations.discoverGitRoots(root, args)
	if err != nil {
		return err
	}

	args, err = appendLocalOnlyArguments(args, root, nestedGitRoots)
	if err != nil {
		return err
	}

	command, err := operations.createCommand(ctx, checkovPath, args...)
	if err != nil {
		return err
	}

	command.Dir = root
	command.Env = environment

	command.Stdout = runner.Stdout
	if command.Stdout == nil {
		command.Stdout = os.Stdout
	}

	command.Stderr = runner.Stderr
	if command.Stderr == nil {
		command.Stderr = os.Stderr
	}

	if err := operations.runCommand(command); err != nil {
		return fmt.Errorf("run local Checkov scan: %w", err)
	}

	return nil
}
