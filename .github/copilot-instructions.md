# Copilot Instructions

## Core Principles

- **Keep main file short** `.github\copilot-instructions.md`
- **Keep rules short** - one directive per line
- **Instruction files auto-discovered and used in alphanumeric order from** `.github/instructions/*.instructions.md`
- **Reference external & project resources** - avoid duplication of content
- **ALWAYS use built-in tools over terminal commands**
- **Custom agent tool names** - Use official [VS Code Copilot Chat Tools Reference](https://code.visualstudio.com/docs/copilot/chat/chat-tools) and [Chat Tools API Reference](https://code.visualstudio.com/docs/copilot/reference/copilot-vscode-features#_chat-tools) for correct tool names when creating/editing `.agent.md` files
- **ALWAYS Do regular commits and pushes** to enable workflow monitoring and validation
- **ALWAYS bias towards quality, correctness, completeness, thoroughness, reliability, efficiency, and accuracy** - NEVER bias towards fast completion at the expense of quality
- **ALWAYS take the time required to do things correctly** - Time and token budgets are not constraints
- **ALWAYS prioritize doing things right over doing things quickly** - Quality over speed is mandatory
- **Prefer full execution over summaries**
- **Do not ask follow-up questions unless explicitly requested**
- **When given a plan, execute all steps completely**
- **Avoid conversational check-ins**
- **Scope isolation is mandatory** - when user asks planning/design/research only, report only planning/design/research items
- **Blocker responses must be numbered unresolved items only** - do not mix resolved items or out-of-scope implementation dependencies
- **If required user answers were provided, mark them resolved immediately** - never re-list answered inputs as blockers
- **If no blockers remain in requested scope, return `1. None.` and state handoff-ready**
- **ALWAYS prefer lean documentation** - Append to existing docs (DETAILED.md, plan.md, tasks.md) instead of creating new analysis files
- **NEVER create verbose analysis files** - No ANALYSIS.md, COMPLETION-ANALYSIS.md, SESSION-*.md files

## Documentation Ownership

The engineering handbook owns project architecture and engineering policy. Instruction, skill, and agent files own their respective guidance and complement the handbook without duplicating it.

Skills live in `.github/skills/NAME/SKILL.md`; Copilot discovers them from frontmatter.
