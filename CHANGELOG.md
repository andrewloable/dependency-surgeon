# Changelog

All notable changes to this skill. Versions follow [Semantic Versioning](https://semver.org/);
the current version is in `dependency-surgeon/VERSION`.

## [0.1.0] - 2026-12-28

### Added

- Removal ladder: delete, standard library, reimplement, vendor a pruned slice, ask before keeping.
- License gate: only plainly permissive code is copied without asking.
- Tests first: call sites without coverage get tests against the original library.
- Security check of all derived code, copied or rewritten.
- Upstream fix check: finds advisories that touch copied code and ports the fixes that apply.
- Dependency guard: `surgeon check` fails when an unlisted third-party module appears.
- Lock-down checks for the dependencies that stay.
- Permission first: no advisory lookup before the developer agrees; `--offline` runs without one.
- Audit-only mode, and a report file written on every run.
- Installer for Claude Code, OpenAI Codex, Gemini CLI, Cursor, OpenCode and other agents.
- Go modules as the first supported ecosystem.
