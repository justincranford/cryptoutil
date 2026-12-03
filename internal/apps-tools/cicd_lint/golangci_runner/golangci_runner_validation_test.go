// Copyright (c) 2025-2026 Justin Cranford.
package golangci_runner

import (
	"context"
	"errors"
	"go/build"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

func TestValidateArgs_SeparatedAndInvalidValues(t *testing.T) {
	t.Parallel()

	const (
		invalidRevision = "invalid golangci-lint revision"
		invalidTag      = "invalid build tag"
		headRevision    = "--new-from-rev=HEAD"
		first           = "a"
		shortTimeout    = "2m"
		timeoutError    = "invalid golangci-lint timeout"
		positiveError   = "must be positive"
		combinedTags    = "e2e,integration"
	)

	tests := []struct {
		name string
		args []string
		err  string
	}{
		{name: "separated values", args: []string{timeoutFlag, shortTimeout, newFromRevFlag, "HEAD", buildTagsFlag, combinedTags}},
		{name: "duplicate separated", args: []string{timeoutFlag, shortTimeout, timeoutFlag, "3m"}, err: testDuplicateFlag},
		{name: "bad separated timeout", args: []string{timeoutFlag, cryptoutilSharedMagic.DevSetupTestInvalidName}, err: timeoutError},
		{name: "zero separated timeout", args: []string{timeoutFlag, "0s"}, err: positiveError},
		{name: "bad separated revision", args: []string{newFromRevFlag, " HEAD"}, err: invalidRevision},
		{name: "bad separated tags", args: []string{buildTagsFlag, "1bad"}, err: invalidTag},
		{name: "bad equals timeout", args: []string{"--timeout=invalid"}, err: timeoutError},
		{name: "duplicate revision", args: []string{headRevision, headRevision}, err: testDuplicateFlag},
		{name: "duplicate tags", args: []string{testE2EBuildTags, testE2EBuildTags}, err: testDuplicateFlag},
		{name: "empty tags", args: []string{"--build-tags="}, err: "requires comma-separated"},
		{name: "invalid tag character", args: []string{"--build-tags=good!"}, err: invalidTag},
		{name: "control in revision", args: []string{"--new-from-rev=HE\nAD"}, err: invalidRevision},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := validateArgs(tc.args)
			if tc.err != "" {
				require.ErrorContains(t, err, tc.err)

				return
			}

			require.NoError(t, err)
			require.Equal(t, tc.args, got)
		})
	}

	require.Equal(t, []string{"e2e", "integration"}, buildTagsFromArgs([]string{buildTagsFlag, combinedTags}))
	require.Empty(t, buildTagsFromArgs([]string{buildTagsFlag}))
	require.Equal(t, []string{first, "b"}, appendUnique([]string{first}, first, "b"))
}

func TestRunWithFunctions_RejectsInvalidInputs(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeRunnerFile(t, root, testRootFile, testRootSource)

	lookup := func(string) (string, error) { return testExecutable, nil }
	run := func(context.Context, string, []string, string) error { return nil }

	tests := []struct {
		name   string
		ctx    context.Context
		root   string
		args   []string
		reader readDirFunc
		lookup lookPathFunc
		run    commandRunner
		err    string
	}{
		{name: "missing context", root: root, reader: os.ReadDir, lookup: lookup, run: run, err: "missing command context"},
		{name: "missing root", ctx: context.Background(), root: " ", reader: os.ReadDir, lookup: lookup, run: run, err: "missing repository root"},
		{name: "missing lookup", ctx: context.Background(), root: root, reader: os.ReadDir, run: run, err: "missing executable lookup"},
		{name: "missing runner", ctx: context.Background(), root: root, reader: os.ReadDir, lookup: lookup, err: "missing command runner"},
		{name: "invalid arguments", ctx: context.Background(), root: root, args: []string{"--bad"}, reader: os.ReadDir, lookup: lookup, run: run, err: "unsupported"},
		{name: "reader error", ctx: context.Background(), root: root, lookup: lookup, run: run, err: "missing directory reader"},
		{name: "lookup failure", ctx: context.Background(), root: root, reader: os.ReadDir, lookup: func(string) (string, error) { return "", errors.New("unavailable") }, run: run, err: "unavailable"},
		{name: "command too long", ctx: context.Background(), root: root, reader: os.ReadDir, lookup: func(string) (string, error) { return strings.Repeat("x", maxEstimatedCommandLineUTF16), nil }, run: run, err: "exceeds the safe"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := runWithFunctions(tc.ctx, tc.root, tc.args, os.Lstat, tc.reader, build.Default, tc.lookup, tc.run)
			require.ErrorContains(t, err, tc.err)
		})
	}

	require.ErrorContains(t, Run(context.Background(), t.TempDir(), nil), "no eligible repository Go packages")
}

func TestRunWithFunctions_CancellationStopsBatches(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	for i := 0; i <= maxPackagesPerBatch; i++ {
		writeRunnerFile(t, root, filepath.Join(strings.Repeat("x", i+1), "file.go"), "package p\n")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	calls := 0
	err := runWithFunctions(ctx, root, nil, os.Lstat, os.ReadDir, build.Default,
		func(string) (string, error) { return testExecutable, nil },
		func(context.Context, string, []string, string) error {
			calls++

			cancel()

			return context.Canceled
		})
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, 1, calls)
}

func TestFilterEligiblePackages_InvalidInputs(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeRunnerFile(t, root, "broken.go", "//go:build (\n\npackage broken\n")
	_, err := filterEligiblePackages(root, []string{testRootPackage}, build.Context{}, os.ReadDir)
	require.ErrorContains(t, err, "incomplete Go build context")
	_, err = filterEligiblePackages(root, []string{"bad"}, build.Default, os.ReadDir)
	require.ErrorContains(t, err, "unexpected discovered package pattern")
	_, err = filterEligiblePackages(root, []string{testRootPackage}, build.Default, os.ReadDir)
	require.ErrorContains(t, err, "failed to evaluate Go build constraints")
}

func TestPackageBatches_InvalidLimits(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		limits packageBatchLimits
		pkgs   []string
		err    string
	}{
		{name: "package limit", limits: packageBatchLimits{maxCommandLineUTF16: 100}, pkgs: []string{testRootPackage}, err: "maximum packages"},
		{name: "length limit", limits: packageBatchLimits{maxPackages: 1}, pkgs: []string{testRootPackage}, err: "maximum command-line"},
		{name: "empty packages", limits: packageBatchLimits{maxPackages: 1, maxCommandLineUTF16: 100}, err: "empty package set"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := packageBatches("lint", nil, tc.pkgs, tc.limits)
			require.ErrorContains(t, err, tc.err)
		})
	}
}

func TestExecute_PropagatesProcessResult(t *testing.T) {
	t.Parallel()

	executable, err := exec.LookPath("go")
	require.NoError(t, err)
	require.NoError(t, execute(context.Background(), executable, []string{cryptoutilSharedMagic.CLIVersionCommand}, t.TempDir()))
	require.ErrorContains(t, execute(context.Background(), filepath.Join(t.TempDir(), "missing"), nil, t.TempDir()), "execute golangci-lint")
}
