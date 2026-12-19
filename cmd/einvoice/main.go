// Command einvoice validates electronic invoices against EN 16931 business rules.
package main

import (
	"fmt"
	"os"
	"runtime/debug"
)

// Version is set at build time with
// -ldflags "-X main.Version=...". Without it, version() falls back to the
// module version recorded by go install.
var Version = ""

const (
	exitOK         = 0 // Success
	exitError      = 1 // Error occurred (file not found, parse error, etc.)
	exitViolations = 2 // Invoice has validation violations (validate command only)
	exitNotChecked = 3 // Invoice was not checked because BT-24 is missing or unknown (validate command only)
)

func main() {
	os.Exit(run())
}

func run() int {
	// Check for subcommand
	if len(os.Args) < 2 {
		usage()
		return exitError
	}

	subcommand := os.Args[1]

	// Dispatch to subcommand
	switch subcommand {
	case "validate":
		return runValidate(os.Args[2:])
	case "info":
		return runInfo(os.Args[2:])
	case "version", "-version", "--version":
		fmt.Println("einvoice", version())
		return exitOK
	default:
		fmt.Fprintf(os.Stderr, "Error: unknown command %q\n", subcommand)
		usage()
		return exitError
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `Usage: einvoice <command> [options]

Commands:
  info        Display detailed information about an electronic invoice
  validate    Validate an electronic invoice against EN 16931 business rules
  version     Print the version

Use "einvoice <command> --help" for more information about a command.
`)
}

// version returns the version set at build time, the module version
// recorded by go install, or "dev".
func version() string {
	if Version != "" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
