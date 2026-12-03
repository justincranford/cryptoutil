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
	root       func(string) (string, error)
	config     func(string) error
	executable func(string) (string, error)
	mkdir      func(string, string) (string, error)
	remove     func(string) error
	environ    func() []string
	verify     func(context.Context, string, string, []string) error
	discover   func(string, []string) ([]string, error)
	command    func(context.Context, string, ...string) (*exec.Cmd, error)
	run        func(*exec.Cmd) error
}

// Run scans the complete repository directory with local-only Checkov settings.
func (runner Runner) Run(ctx context.Context) error {
	return runner.runWithOperations(ctx, runnerOperations{
		root: canonicalRepositoryRoot, config: rejectRemoteCheckovConfiguration,
		executable: resolveCheckovPath, mkdir: os.MkdirTemp, remove: os.RemoveAll,
		environ: os.Environ, verify: verifyPinnedCheckov, discover: DiscoverNestedGitRoots,
		command: pinnedCommandContext, run: (*exec.Cmd).Run,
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

	root, err := operations.root(runner.Root)
	if err != nil {
		return err
	}

	if err := operations.config(root); err != nil {
		return err
	}

	checkovPath, err := operations.executable(runner.CheckovPath)
	if err != nil {
		return err
	}

	homeDirectory, err := operations.mkdir("", "cryptoutil-checkov-home-")
	if err != nil {
		return fmt.Errorf("create isolated Checkov home directory: %w", err)
	}
	defer func() {
		if cleanupErr := operations.remove(homeDirectory); cleanupErr != nil {
			runErr = errors.Join(runErr, fmt.Errorf("remove isolated Checkov home directory: %w", cleanupErr))
		}
	}()

	sourceEnvironment := runner.Environment
	if sourceEnvironment == nil {
		sourceEnvironment = operations.environ()
	}

	environment := LocalCheckovEnvironment(sourceEnvironment, homeDirectory)
	if err := operations.verify(ctx, checkovPath, root, environment); err != nil {
		return err
	}

	nestedGitRoots, err := operations.discover(root, args)
	if err != nil {
		return err
	}

	args, err = appendLocalOnlyArguments(args, root, nestedGitRoots)
	if err != nil {
		return err
	}

	command, err := operations.command(ctx, checkovPath, args...)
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

	if err := operations.run(command); err != nil {
		return fmt.Errorf("run local Checkov scan: %w", err)
	}

	return nil
}
