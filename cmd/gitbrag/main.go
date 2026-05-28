// Command gitbrag mines git history for forgotten engineering accomplishments
// and renders them as STAR-format bullets. See gitbrag-PRD.md for the full spec.
package main

import (
	"fmt"
	"os"
)

// version is overwritten at link time by goreleaser; the default suits dev builds.
var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "gitbrag:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	// Cobra wiring lands in feat-002. For now, surface the version so the
	// binary is testable end-to-end and `./init.sh` produces a working artifact.
	if len(args) > 0 && (args[0] == "--version" || args[0] == "-v" || args[0] == "version") {
		fmt.Println("gitbrag", version)
		return nil
	}
	fmt.Println("gitbrag", version, "— CLI not wired yet (feat-002). See features.json.")
	return nil
}
