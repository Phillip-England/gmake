package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	ColorReset  = "\033[0m"
	ColorRed    = "\033[31m"
	ColorGreen  = "\033[32m"
	ColorYellow = "\033[33m"
	ColorBlue   = "\033[34m"
	ColorCyan   = "\033[36m"
)

func main() {
	// We wrap logic in run() to ensure defers (cleanup) happen before os.Exit
	if err := run(); err != nil {
		printError(err.Error())
		os.Exit(1)
	}
}

func run() error {
	// 1. Check Dependencies
	if err := checkDependency("make"); err != nil {
		return fmt.Errorf("Error: 'make' is not installed or not in your PATH.\nPlease install Make.")
	}
	if err := checkDependency("git"); err != nil {
		return fmt.Errorf("Error: 'git' is not installed.\nGit is required to fetch remote Makefiles.")
	}

	// 2. Parse Args
	args := os.Args[1:]
	if len(args) < 2 {
		printUsage()
		return nil // Not an error, just help output
	}
	source := args[0]
	command := args[1]

	// 3. Resolve Source
	targetDir, isTemp, err := resolveSource(source)
	if err != nil {
		return fmt.Errorf("failed to resolve source: %v", err)
	}

	// CRITICAL: Ensure cleanup happens when this function returns, 
	// regardless of success or failure below.
	if isTemp {
		defer os.RemoveAll(targetDir)
	}

	// 4. Check for Makefile
	makefilePath := filepath.Join(targetDir, "Makefile")
	if _, err := os.Stat(makefilePath); os.IsNotExist(err) {
		return fmt.Errorf("no Makefile found at %s", makefilePath)
	}

	// 5. Execute
	if command == "list" {
		return listTargets(makefilePath)
	}
	return runMakeTarget(targetDir, command)
}

func resolveSource(source string) (string, bool, error) {
	// Check for local dir
	info, err := os.Stat(source)
	if err == nil && info.IsDir() {
		return source, false, nil
	}

	// Handle remote repo
	repoURL := source
	if !strings.HasPrefix(repoURL, "http") && strings.Contains(repoURL, "github.com") {
		repoURL = "https://" + repoURL
	}

	printInfo(fmt.Sprintf("Fetching remote repository: %s...", repoURL))

	tempDir, err := os.MkdirTemp("", "gmake-repo-*")
	if err != nil {
		return "", false, err
	}

	cmd := exec.Command("git", "clone", "--depth", "1", repoURL, tempDir)
	cmd.Stdout = nil 
	cmd.Stderr = os.Stderr
	
	if err := cmd.Run(); err != nil {
		// Cleanup if clone fails
		os.RemoveAll(tempDir) 
		return "", false, fmt.Errorf("git clone failed: %v", err)
	}

	return tempDir, true, nil
}

func listTargets(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("could not read Makefile")
	}
	defer file.Close()

	// Regex to find targets (lines starting with "target:")
	targetRegex := regexp.MustCompile(`^([a-zA-Z0-9_\-\./]+):`)

	fmt.Println(ColorCyan + "Available Commands:" + ColorReset)
	fmt.Println(strings.Repeat("-", 20))

	var currentTarget string
	var currentCmds []string

	// Helper to print the accumulated target and its commands
	printEntry := func() {
		if currentTarget != "" && currentTarget != ".PHONY" {
			// Print Target Name
			fmt.Printf("  %s%s%s\n", ColorGreen, currentTarget, ColorReset)
			// Print Commands associated with it
			for _, cmd := range currentCmds {
				// Strip @ (make silent flag) for display purposes so user sees the cmd
				displayCmd := strings.TrimPrefix(cmd, "@")
				fmt.Printf("      %s%s%s\n", ColorYellow, displayCmd, ColorReset)
			}
		}
	}

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()

		// 1. Is this line a Target?
		matches := targetRegex.FindStringSubmatch(line)
		if len(matches) > 1 {
			// If we were parsing a previous target, print it now
			printEntry()

			// Start tracking new target
			currentTarget = matches[1]
			currentCmds = []string{} // Reset commands
			continue
		}

		// 2. Is this line a Command? (Must start with tab and we must have a target)
		// Makefiles use tabs, so we check for that.
		if currentTarget != "" && strings.HasPrefix(line, "\t") {
			cmd := strings.TrimSpace(line)
			if cmd != "" {
				currentCmds = append(currentCmds, cmd)
			}
		}
	}
	
	// Print the very last target found after loop finishes
	printEntry()

	return nil
}

func runMakeTarget(dir, target string) error {
	printInfo(fmt.Sprintf("Running target '%s' in %s", target, dir))

	cmd := exec.Command("make", target)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("execution failed: %v", err)
	}
	return nil
}

func checkDependency(name string) error {
	_, err := exec.LookPath(name)
	return err
}

func printUsage() {
	fmt.Println("Usage:")
	fmt.Println("  gmake <local-path|remote-url> <command>")
	fmt.Println("")
	fmt.Println("Examples:")
	fmt.Println("  gmake . list                            # List commands in current dir")
	fmt.Println("  gmake . build                           # Run 'make build' in current dir")
	fmt.Println("  gmake github.com/user/repo list         # List commands in remote repo")
	fmt.Println("  gmake github.com/user/repo install      # Run 'make install' from remote repo")
}

func printInfo(msg string) {
	fmt.Println(ColorBlue + ">> " + msg + ColorReset)
}

func printError(msg string) {
	fmt.Println(ColorRed + msg + ColorReset)
}