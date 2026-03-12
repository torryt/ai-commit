package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ANSI color codes
const (
	colorCyan   = "\033[36m"
	colorYellow = "\033[33m"
	colorGreen  = "\033[32m"
	colorRed    = "\033[31m"
	colorGray   = "\033[90m"
	colorReset  = "\033[0m"
)

// debug controls whether verbose debug output is printed.
var debug bool

func main() {
	allFlag := flag.Bool("all", false, "Stage all changes before diffing")
	flag.BoolVar(allFlag, "A", false, "Stage all changes before diffing (shorthand)")
	modelFlag := flag.String("model", "claude-haiku-4.5", "AI model to use")
	maxTurnsFlag := flag.Int("max-turns", 3, "Maximum number of agentic turns the AI model can take")
	debugFlag := flag.Bool("debug", false, "Enable verbose debug output")
	flag.Parse()

	debug = *debugFlag

	printDebug("ai-commit started")
	printDebug("flags: all=%v, model=%s, max-turns=%d, debug=%v", *allFlag, *modelFlag, *maxTurnsFlag, debug)

	// 1. Verify we're inside a git repository.
	if err := exec.Command("git", "rev-parse", "--is-inside-work-tree").Run(); err != nil {
		exitError("Not inside a git repository.")
	}
	printDebug("confirmed inside a git repository")

	// 2. Optionally stage all changes.
	if *allFlag {
		printCyan("Staging all changes...")
		printDebug("running: git add -A")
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
	printDebug("name-status output (%d bytes):\n%s", len(namesList), namesList)

	stat, err := runGitOutput("diff", "--cached", "--stat")
	if err != nil {
		exitError("Failed to get diff stat: " + err.Error())
	}
	printDebug("stat output (%d bytes):\n%s", len(stat), stat)

	// 4. Generate a commit message via AI (read-only agent).
	//    We feed it only the file list + stat summary and let it fetch
	//    whatever additional context it needs using its built-in tools.
	printCyan("Generating commit message with AI...")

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
3. After gathering enough context, output your final commit message wrapped
   between the markers <COMMIT_MSG> and </COMMIT_MSG>.
   Do NOT include any explanation, reasoning, or commentary outside these
   markers. Example output:
   <COMMIT_MSG>
   Fix null pointer in user login flow
   </COMMIT_MSG>`

	copilotArgs := []string{
		"--model", *modelFlag,
		"-p", prompt,
		"-s",
		"--autopilot",
		"--max-autopilot-continues", strconv.Itoa(*maxTurnsFlag),
		// Deny-by-default: only allow read-only tools.
		"--allow-tool", "shell(git diff:*)",
		"--allow-tool", "shell(git log:*)",
		"--allow-tool", "shell(git show:*)",
		"--allow-tool", "shell(git blame:*)",
		"--allow-tool", "shell(git status)",
	}
	printDebug("copilot args: %v", copilotArgs)
	printDebug("prompt length: %d bytes", len(prompt))

	cmd := exec.Command("copilot", copilotArgs...)

	var out []byte
	start := time.Now()

	if debug {
		// In debug mode, capture stdout and stderr separately so we can
		// show ALL copilot output (tool calls, reasoning, etc.) while
		// still extracting the commit message from stdout.
		var stdoutBuf, stderrBuf bytes.Buffer
		cmd.Stdout = &stdoutBuf
		cmd.Stderr = &stderrBuf

		printDebug("running copilot command...")
		err = cmd.Run()
		elapsed := time.Since(start)

		if stderrBuf.Len() > 0 {
			printDebug("copilot stderr (%d bytes):\n%s", stderrBuf.Len(), stderrBuf.String())
		}
		printDebug("copilot stdout (%d bytes):\n%s", stdoutBuf.Len(), stdoutBuf.String())
		printDebug("copilot exited in %s", elapsed)

		if err != nil {
			exitError("Failed to generate commit message: " + err.Error() + "\nstderr: " + stderrBuf.String())
		}
		out = stdoutBuf.Bytes()
	} else {
		out, err = cmd.Output()
		if err != nil {
			stderr := ""
			if exitErr, ok := err.(*exec.ExitError); ok {
				stderr = string(exitErr.Stderr)
			}
			exitError("Failed to generate commit message: " + err.Error() + "\n" + stderr)
		}
	}

	rawOutput := strings.TrimSpace(string(out))
	stripped := stripANSI(rawOutput)
	printDebug("raw output length: %d bytes, stripped length: %d bytes", len(rawOutput), len(stripped))

	message := extractCommitMessage(stripped)
	if message == "" {
		exitError("AI returned an empty commit message.")
	}
	printDebug("extracted commit message: %q", message)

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

// extractCommitMessage extracts the commit message from the AI's output.
// It looks for content between <COMMIT_MSG> and </COMMIT_MSG> markers.
// If no markers are found, it returns the entire output as-is.
func extractCommitMessage(raw string) string {
	const openTag = "<COMMIT_MSG>"
	const closeTag = "</COMMIT_MSG>"
	if start := strings.Index(raw, openTag); start != -1 {
		after := raw[start+len(openTag):]
		if end := strings.Index(after, closeTag); end != -1 {
			return strings.TrimSpace(after[:end])
		}
		// Opening tag found but no closing tag — take everything after it.
		return strings.TrimSpace(after)
	}

	return raw
}

// ansiPattern matches ANSI escape sequences (colors, cursor movement, etc.).
var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// stripANSI removes all ANSI escape codes from a string.
func stripANSI(s string) string {
	return ansiPattern.ReplaceAllString(s, "")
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

// printDebug prints a debug message in gray when debug mode is enabled.
func printDebug(format string, args ...any) {
	if !debug {
		return
	}
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintf(os.Stderr, "%s[debug] %s%s\n", colorGray, msg, colorReset)
}
