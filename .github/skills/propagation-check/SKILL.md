---
name: propagation-check
description: "Detect @to-appendix/@from-eng-handbook drift between ENG-HANDBOOK.md and instruction files, and generate corrected @from-eng-handbook block content. Use before committing instruction file changes to ensure lint-docs passes and verbatim doc chunks stay synchronized."
argument-hint: "[instruction file or omit for full project check]"
---

Detect @to-appendix/@from-eng-handbook drift and generate corrected @from-eng-handbook block content.

## Purpose

Use when ENG-HANDBOOK.md sections have changed and you need to update downstream
`@from-eng-handbook` blocks in instruction files. Agent and skill guidance is maintained directly and is not validated for handbook propagation.

## Key Rules

- `@from-eng-handbook` content MUST be byte-for-byte identical to `@to-appendix` content in ENG-HANDBOOK.md
- Run `go run ./cmd/cicd-lint lint-docs` to detect drift
- Add the target instruction file to the `appendixes=` attribute
- Update `docs/required-propagations.yaml` `required_targets` when adding new targets
- When ENG-HANDBOOK.md chunk changes, ALL downstream `@from-eng-handbook` blocks must be updated

## Marker System

**Source (ENG-HANDBOOK.md)**: Use `@to-appendix` and `@/to-appendix` markers with the chunk ID and target instruction-file path.

**Target (instruction file only)**: Use `@from-eng-handbook` and `@/from-eng-handbook` markers with the same chunk ID; the body must match the source.

> Agent and skill files are not propagation targets. Agents do not inherit instruction files, so maintain their standalone guidance directly.

## Checking for Drift

```bash
# Run the automated validator
go run ./cmd/cicd-lint lint-docs
```

## Fix Workflow

1. Find the @to-appendix block in ENG-HANDBOOK.md
2. Copy its content verbatim
3. Paste between @from-eng-handbook markers in the target file
4. Run `go run ./cmd/cicd-lint lint-docs` to verify match

## Rules

- Content between markers MUST be identical (byte-for-byte after whitespace normalization)
- Headings NEVER inside markers (put outside as section headings)
- No `See [ENG-HANDBOOK.md ...]` links inside markers (put outside as glue)
- Changes to ENG-HANDBOOK.md MUST propagate in the SAME commit

## References

Read [ENG-HANDBOOK.md Section 13.4 Documentation Propagation Strategy](../../../docs/ENG-HANDBOOK.md#134-documentation-propagation-strategy) for full marker system documentation — apply all marker system rules (byte-for-byte match, no headings inside markers, same-commit propagation) when checking and fixing drift.
