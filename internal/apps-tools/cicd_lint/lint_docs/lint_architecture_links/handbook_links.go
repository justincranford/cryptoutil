// Copyright (c) 2025-2026 Justin Cranford.
package lint_architecture_links

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	cryptoutilCmdCicdCommon "cryptoutil/internal/apps-tools/cicd_lint/common"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

var customizationLinkRegex = regexp.MustCompile(`\]\(((?:\.\./|\./|/)*\.github/(?:instructions/|skills/|agents/|copilot-instructions\.md)[^)\s]*)\)`)

func checkHandbookCustomizationLinks(
	logger *cryptoutilCmdCicdCommon.Logger,
	getwdFn func() (string, error),
	statFn func(string) (fs.FileInfo, error),
	readFileFn func(string) ([]byte, error),
) error {
	root, err := findProjectRoot(getwdFn)
	if err != nil {
		return fmt.Errorf("lint-architecture-links: %w", err)
	}

	handbook := filepath.Join(root, filepath.FromSlash(cryptoutilSharedMagic.CICDDocsHandbookPath))
	files := []string{handbook, filepath.Join(filepath.Dir(handbook), "ENG-HANDBOOK-APPENDIX-B.md")}

	var errs []error

	for _, file := range files {
		content, readErr := readFileFn(file)
		if readErr != nil {
			errs = append(errs, fmt.Errorf("failed to read %s: %w", file, readErr))

			continue
		}

		for _, match := range customizationLinkRegex.FindAllStringSubmatch(string(content), -1) {
			if linkErr := validateCustomizationLink(root, file, match[1], statFn, readFileFn); linkErr != nil {
				errs = append(errs, linkErr)
			}
		}
	}

	if len(errs) != 0 {
		return fmt.Errorf("lint-architecture-links: %w", errors.Join(errs...))
	}

	logger.Log("lint-architecture-links: handbook customization links are valid")

	return nil
}

func validateCustomizationLink(
	root, source, target string,
	statFn func(string) (fs.FileInfo, error),
	readFileFn func(string) ([]byte, error),
) error {
	path, fragment, _ := strings.Cut(target, "#")

	path, err := url.PathUnescape(path)
	if err != nil {
		return fmt.Errorf("%s: invalid link %q: %w", source, target, err)
	}

	var dest string
	if strings.HasPrefix(path, "/") {
		dest = filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(path, "/")))
	} else {
		dest = filepath.Join(filepath.Dir(source), filepath.FromSlash(path))
	}

	info, err := statFn(dest)
	if err != nil {
		return fmt.Errorf("%s: invalid link %q: %w", source, target, err)
	}

	if fragment == "" {
		return nil
	}

	if info.IsDir() {
		return fmt.Errorf("%s: link %q has an anchor on a directory", source, target)
	}

	content, err := readFileFn(dest)
	if err != nil {
		return fmt.Errorf("%s: failed to read link target %q: %w", source, target, err)
	}

	if _, ok := extractAnchors(string(content))[fragment]; !ok {
		return fmt.Errorf("%s: link %q has a missing anchor", source, target)
	}

	return nil
}
