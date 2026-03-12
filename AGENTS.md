# AGENTS.md

Guidelines for AI agents working on this codebase.

## Project Overview

**ai-commit** is a single-file Go CLI tool that generates git commit messages using AI. It supports GitHub Copilot and Claude Code as backends, configurable via CLI flag or config file. It has zero external dependencies (stdlib only) and lives entirely in `main.go`.

## Tech Stack

- **Language**: Go 1.26.1
- **Module**: `github.com/torryt/ai-commit`
- **Dependencies**: None (Go standard library only)
- **External tools**: `git`, `copilot` CLI and/or `claude` CLI
- **Build**: [GoReleaser](https://goreleaser.com/) for cross-platform builds + Homebrew tap
- **CI/CD**: GitHub Actions (CI on push/PR, release on published GitHub release)

## Code Conventions

### Structure

- The entire application lives in a single `main.go` file. Keep it that way unless complexity demands splitting.
- Helper functions are placed after `main()` and each has a doc comment.
- Constants are grouped at the top of the file.

### Style

- Follow standard Go conventions (`gofmt`/`goimports`).
- Use doc comments (`// FunctionName ...`) on all exported and unexported functions.
- Error messages should be lowercase and descriptive. They are printed to stderr via `exitError()`.
- Use `exec.Command` with argument arrays (not shell strings) to avoid injection risks.

### Error Handling

- Fail fast: call `exitError(msg)` on any unrecoverable error. This prints a red error message to stderr and exits with code 1.
- Do not use `log.Fatal` or `panic`.

### User Output

- Use ANSI color codes via the defined constants (`colorCyan`, `colorYellow`, `colorGreen`, `colorRed`, `colorReset`).
- Cyan for status/progress messages (`printCyan()`).
- Yellow for content shown to the user (e.g. proposed commit message).
- Green for success messages.
- Red for errors.

### Security

- AI agents must operate in read-only mode. Only explicitly whitelisted git commands are allowed.
  - Copilot: uses `--allow-tool` flags.
  - Claude Code: uses `--allowedTools` flags.
- Deny-by-default: never add broad permissions. Each allowed tool must be individually specified.
- Never pass user input directly into shell commands. Always use `exec.Command` argument arrays.

## Building and Running

```bash
# Build
go build -o ai-commit .

# Run
./ai-commit -A

# Install from source
go install github.com/torryt/ai-commit@latest
```

## Releasing

Tags trigger releases via GoReleaser. The release workflow builds cross-platform binaries and publishes a Homebrew formula to `torryt/homebrew-tap`.

```bash
git tag v0.1.0
git push origin v0.1.0
# Then create a GitHub release from the tag
```

The `version` variable in `main.go` is set at build time via `-ldflags "-X main.version=..."`.

## Testing

There are currently no automated tests. When adding tests, use Go's standard `testing` package and name files with the `_test.go` suffix.

## Common Tasks

### Adding a new CLI flag

1. Define the flag with `flag.Bool`, `flag.String`, etc. in `main()` before `flag.Parse()`.
2. Use the flag value at the appropriate point in the workflow.

### Modifying agent permissions

1. Edit the relevant `case` in `buildAICommand()`.
   - Copilot: add or remove `--allow-tool` arguments.
   - Claude Code: add or remove `--allowedTools` arguments.
2. Keep permissions read-only. Never allow write operations.

### Changing the prompt

The prompt template is an inline string in `main()`. Edit it directly. Keep the `<COMMIT_MSG>` / `</COMMIT_MSG>` marker convention -- `extractCommitMessage()` depends on it.
