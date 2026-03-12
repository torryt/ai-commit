package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ANSI color codes
const (
	colorCyan   = "\033[36m"
	colorYellow = "\033[33m"
	colorGreen  = "\033[32m"
	colorRed    = "\033[31m"
	colorReset  = "\033[0m"
)

func main() {
	allFlag := flag.Bool("all", false, "Stage all changes before diffing")
	flag.BoolVar(allFlag, "A", false, "Stage all changes before diffing (shorthand)")
	modelFlag := flag.String("model", "claude-haiku-4.5", "AI model to use")
	flag.Parse()

	// 1. Verify we're inside a git repository.
	if err := exec.Command("git", "rev-parse", "--is-inside-work-tree").Run(); err != nil {
		exitError("Not inside a git repository.")
	}

	// 2. Optionally stage all changes.
	if *allFlag {
		printCyan("Staging all changes...")
		if err := runGit("add", "-A"); err != nil {
			exitError("Failed to stage changes: " + err.Error())
		}
	}

	// 3. Get the list of touched files and the stat summary.
	printCyan("Collecting changed files...")
	namesList, err := runGitOutput("diff", "--cached", "--name-status")
	if err != nil {
		exitError("Failed to list changed files: " + err.Error())
	}
	if strings.TrimSpace(namesList) == "" {
		exitError("No staged changes found. Did you forget to stage your changes? Try running with -A or --all to stage everything.")
	}

	stat, err := runGitOutput("diff", "--cached", "--stat")
	if err != nil {
		exitError("Failed to get diff stat: " + err.Error())
	}

	// 4. Generate a commit message via copilot (read-only agent).
	//    We feed it only the file list + stat summary and let it fetch
	//    whatever additional context it needs using its built-in tools.
	printCyan("Generating commit message with Copilot...")

	prompt := `You are a commit-message generator. Your job is to produce a single,
concise git commit message for the staged changes described below.

CHANGED FILES (name-status):
` + namesList + `
DIFF STAT:
` + stat + `
INSTRUCTIONS:
1. You have read-only access to the repository. Use your tools to inspect
   files if you need more context (e.g. read a file, run "git diff --cached",
   run "git diff --cached -- <path>", or "git log").
2. Do NOT modify any files or run any write commands.
3. After gathering enough context, output ONLY the final commit message.
   No explanation, no markdown fences, no extra commentary — just the message.`

	cmd := exec.Command("copilot",
		"--model", *modelFlag,
		"-p", prompt,
		"-s",
		// Deny-by-default: only allow read-only tools.
		"--allow-tool", "shell(git diff:*)",
		"--allow-tool", "shell(git log:*)",
		"--allow-tool", "shell(git show:*)",
		"--allow-tool", "shell(git blame:*)",
		"--allow-tool", "shell(git status)",
	)
	out, err := cmd.Output()
	if err != nil {
		stderr := ""
		if exitErr, ok := err.(*exec.ExitError); ok {
			stderr = string(exitErr.Stderr)
		}
		exitError("Failed to generate commit message: " + err.Error() + "\n" + stderr)
	}

	message := strings.TrimSpace(string(out))
	if message == "" {
		exitError("Copilot returned an empty commit message.")
	}

	// 5. Display the proposed message and ask for confirmation.
	fmt.Printf("\n%sProposed commit message:%s\n", colorCyan, colorReset)
	fmt.Printf("%s%s%s\n\n", colorYellow, message, colorReset)
	fmt.Printf("Confirm commit? (y/n): ")

	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(strings.ToLower(input))

	if input != "y" && input != "yes" {
		fmt.Printf("%sCommit aborted.%s\n", colorRed, colorReset)
		os.Exit(1)
	}

	// 6. Commit with the generated message.
	if err := runGit("commit", "-m", message); err != nil {
		exitError("Failed to commit: " + err.Error())
	}

	fmt.Printf("%sCommit successful!%s\n", colorGreen, colorReset)
}

// runGit executes a git command and discards its output.
// Returns an error if the command fails.
func runGit(args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// runGitOutput executes a git command and returns its stdout as a string.
func runGitOutput(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// printCyan prints a status message in cyan.
func printCyan(msg string) {
	fmt.Printf("%s%s%s\n", colorCyan, msg, colorReset)
}

// exitError prints an error message in red and exits with code 1.
func exitError(msg string) {
	fmt.Fprintf(os.Stderr, "%sError: %s%s\n", colorRed, msg, colorReset)
	os.Exit(1)
}
