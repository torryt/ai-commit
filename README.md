# ai-commit

A CLI tool that generates git commit messages using AI. It reads your staged changes, sends context to an AI agent with read-only repository access, and proposes a commit message for your approval.

## Prerequisites

- [Go](https://go.dev/) 1.26.1+
- [GitHub Copilot CLI](https://docs.github.com/en/copilot/using-github-copilot/using-github-copilot-in-the-command-line) (`copilot` command) installed and authenticated (used as the AI backend)
- `git`

## Installation

```bash
go install
```

Or build manually:

```bash
go build -o ai-commit main.go
```

Then place the resulting binary somewhere on your `PATH`.

## Usage

```bash
# Generate a commit message for already-staged changes
ai-commit

# Stage all changes first, then generate a commit message
ai-commit -A
ai-commit --all

# Use a specific AI model
ai-commit --model claude-opus-4
```

### Flags

| Flag | Description |
|------|-------------|
| `-A`, `--all` | Stage all changes (`git add -A`) before generating the message |
| `--model` | AI model to use (default: `claude-haiku-4.5`) |

### Workflow

1. Stage your changes (or use `-A` to auto-stage).
2. Run `ai-commit`.
3. The tool collects the file list and diff stats, then invokes the AI with read-only git access to generate a message.
4. Review the proposed commit message.
5. Confirm with `y` or `yes` to commit, or anything else to abort.

## How It Works

The tool sends the list of changed files and diff statistics to an AI agent. The agent has read-only access to a limited set of git commands (`git diff`, `git log`, `git show`, `git blame`, `git status`) so it can inspect the actual changes and commit history for additional context. It then produces a commit message wrapped in `<COMMIT_MSG>` markers, which the tool extracts and presents for confirmation.

All agent permissions are deny-by-default -- only explicitly whitelisted read-only git operations are allowed.

## Project Structure

```
ai-commit/
├── main.go       # Entire application
├── go.mod        # Go module (no external dependencies)
└── .gitignore    # Excludes compiled binary
```
