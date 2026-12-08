// Package main is the entry point for the ilo-pana CLI tool.
// It provides a simple HTTP client for testing APIs with support for various
// HTTP methods, headers, request bodies, and response formatting.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"ilo-pana/cmd/ilo-pana/commands"
	"ilo-pana/internal/assertion"
	"ilo-pana/internal/client"
	"ilo-pana/internal/config"
)

// Build metadata, set by GoReleaser via -X main.version/commit/date.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run executes the CLI and returns the process exit code (see
// client.ExitCode and the usage text): 0 on success, 2 on invalid
// command-line arguments, otherwise the code of the failure.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	// Check if this is a subcommand
	if len(args) > 0 {
		switch args[0] {
		case "session":
			commands.SessionCommand(args[1:])
			return 0
		case "help":
			config.Usage(stdout)
			return 0
		}
	}

	// Parse command-line flags and configuration
	cfg, err := config.ParseWithStdin(args, stderr, stdin)
	if err != nil {
		switch {
		case errors.Is(err, config.ErrHelp):
			config.Usage(stdout)
			return 0
		case errors.Is(err, config.ErrUsage):
			// The message and usage text were already printed.
			return 2
		}
		fmt.Fprintf(stderr, "Error: %v\n\n", err)
		config.Usage(stderr)
		return 1
	}

	if cfg.AssertList {
		printAssertKinds(stdout)
		return 0
	}
	if cfg.ShowVersion {
		fmt.Fprintf(stdout, "ilo-pana %s (commit %s, built %s)\n", version, commit, date)
		return 0
	}

	// Create and execute the HTTP client
	httpClient, err := client.New(cfg)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	defer httpClient.Close()
	httpClient.Stdout, httpClient.Stderr = stdout, stderr

	var captures *capturer
	if len(cfg.Captures) > 0 {
		captures = &capturer{cfg: cfg}
		httpClient.OnResult = captures.onResult
	}

	execErr := httpClient.Execute()
	if captures != nil && !cfg.Silent {
		captures.report(stderr)
	}
	if execErr != nil {
		fmt.Fprintf(stderr, "Error: %v\n", execErr)
		return client.ExitCode(execErr)
	}
	// A capture that found nothing breaks the chain: stop the script here.
	if captures != nil {
		if err := captures.err(); err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return client.ExitGeneral
		}
	}
	return 0
}

// printAssertKinds lists the --assert kinds with their syntax.
func printAssertKinds(w io.Writer) {
	fmt.Fprintln(w, "Assertion kinds for --assert KIND:TARGET[=EXPECTED]:")
	fmt.Fprintln(w)
	for _, k := range assertion.Kinds() {
		fmt.Fprintf(w, "  %s\n      %s\n", k.Syntax(), k.Description)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Use '\\=' for a literal '=' inside TARGET of kinds that take an EXPECTED value.")
	fmt.Fprintln(w, "JSON paths: a.b, a[0], a[-1], a[*], [\"quoted.key\"].")
}
