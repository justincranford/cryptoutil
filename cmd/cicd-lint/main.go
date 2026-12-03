// Copyright (c) 2025-2026 Justin Cranford.
// Package main provides the cicd-lint command entry point.
package main

import (
	"io"
	"os"

	cryptoutilCmdCicd "cryptoutil/internal/apps-tools/cicd_lint/cmd"
)

func main() {
	os.Exit(internalMain(os.Args, os.Stdin, os.Stdout, os.Stderr))
}

func internalMain(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return cryptoutilCmdCicd.Cicd(args, stdin, stdout, stderr)
}
