// Package commands implements subcommands for the ilo-pana CLI
package commands

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"ilo-pana/internal/session"
)

// SessionCommand handles session subcommands
func SessionCommand(args []string) {
	if len(args) == 0 {
		sessionHelp()
		return
	}

	switch args[0] {
	case "list":
		sessionList(args[1:])
	case "show":
		sessionShow(args[1:])
	case "clear":
		sessionClear(args[1:])
	case "help", "--help", "-h":
		sessionHelp()
	default:
		fmt.Fprintf(os.Stderr, "Unknown session command: %s\n", args[0])
		sessionHelp()
		os.Exit(1)
	}
}

func sessionHelp() {
	fmt.Println("Session management commands")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("  ilo-pana session list              List all sessions")
	fmt.Println("  ilo-pana session show <name>       Show session details")
	fmt.Println("  ilo-pana session clear <name>      Clear a session")
	fmt.Println()
	fmt.Println("Options:")
	fmt.Println("  -v, --verbose    Show full session details (unmask values)")
	fmt.Println("  -f, -y, --force  Skip confirmation prompt (session clear only)")
	fmt.Println()
	fmt.Println("Options must come before the session name.")
}

// parseOrExit parses args; on a flag error (already reported by the flag
// package) it exits with the usage status 2, as flag.ExitOnError does.
func parseOrExit(fs *flag.FlagSet, args []string) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		os.Exit(2)
	}
}

func sessionList(args []string) {
	fs := flag.NewFlagSet("session list", flag.ContinueOnError)
	parseOrExit(fs, args)

	if err := listSessions(os.Stdout, session.NewFileStorage("")); err != nil {
		fmt.Fprintf(os.Stderr, "Error listing sessions: %v\n", err)
		os.Exit(1)
	}
}

// listSessions prints every stored session with a short summary. Sessions
// that cannot be read are listed with the reason instead of aborting.
func listSessions(w io.Writer, storage *session.FileStorage) error {
	sessions, err := storage.List()
	if err != nil {
		return err
	}

	var b strings.Builder
	if len(sessions) == 0 {
		b.WriteString("No sessions found\n")
	} else {
		b.WriteString("Available sessions:\n")
		for _, name := range sessions {
			// Load session to get basic info
			sess, err := storage.Load(name)
			if err != nil {
				fmt.Fprintf(&b, "  %s (error: %v)\n", name, err)
				continue
			}

			fmt.Fprintf(&b, "  %s (cookies: %d, headers: %d, updated: %s)\n",
				name, len(sess.Cookies), len(sess.Headers), sess.Updated.Format("2006-01-02 15:04"))
		}
	}
	_, err = io.WriteString(w, b.String())
	return err
}

func sessionShow(args []string) {
	fs := flag.NewFlagSet("session show", flag.ContinueOnError)
	verbose := fs.Bool("v", false, "Show full details (unmask values)")
	verboseLong := fs.Bool("verbose", false, "Show full details (unmask values)")
	parseOrExit(fs, args)

	if fs.NArg() < 1 {
		fmt.Fprintf(os.Stderr, "Error: session name required\n")
		fmt.Fprintf(os.Stderr, "Usage: ilo-pana session show <name>\n")
		os.Exit(1)
	}

	name := fs.Arg(0)
	sess, err := session.NewFileStorage("").Load(name)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading session %q: %v\n", name, err)
		os.Exit(1)
	}

	if err := session.ShowSession(os.Stdout, sess, *verbose || *verboseLong); err != nil {
		fmt.Fprintf(os.Stderr, "Error showing session %q: %v\n", name, err)
		os.Exit(1)
	}
}

func sessionClear(args []string) {
	name, force, err := parseClearArgs(args, os.Stderr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		fmt.Fprintf(os.Stderr, "Usage: ilo-pana session clear [-f|-y|--force] <name>\n")
		os.Exit(1)
	}

	if !confirmClear(name, force) {
		fmt.Println("Cancelled")
		return
	}

	storage := session.NewFileStorage("")
	if err := storage.Delete(name); err != nil {
		fmt.Fprintf(os.Stderr, "Error clearing session: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Session %q cleared\n", name)
}

// parseClearArgs parses `session clear` arguments. Options must precede the
// session name (the flag package stops at the first non-flag).
func parseClearArgs(args []string, output io.Writer) (name string, force bool, err error) {
	fs := flag.NewFlagSet("session clear", flag.ContinueOnError)
	fs.SetOutput(output)
	long := fs.Bool("force", false, "Skip confirmation prompt")
	y := fs.Bool("y", false, "Skip confirmation prompt (alias for --force)")
	f := fs.Bool("f", false, "Skip confirmation prompt (alias for --force)")
	if err := fs.Parse(args); err != nil {
		return "", false, err
	}
	if fs.NArg() < 1 {
		return "", false, errors.New("session name required")
	}
	return fs.Arg(0), *long || *y || *f, nil
}

// confirmClear asks for confirmation before clearing a session unless forced.
func confirmClear(name string, force bool) bool {
	if force {
		return true
	}

	fmt.Printf("Are you sure you want to clear session %q? (y/N): ", name)
	var response string
	if _, err := fmt.Scanln(&response); err != nil {
		return false // empty or unreadable input means "no"
	}

	return response == "y" || response == "Y"
}
