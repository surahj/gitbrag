// Command gitbrag mines git history for forgotten engineering accomplishments
// and renders them as STAR-format bullets. See gitbrag-PRD.md for the full spec.
package main

import (
	"os"

	"github.com/odebodeopeyemi/gitbrag/internal/cli"
)

// version is overwritten at link time by goreleaser; the default suits dev builds.
var version = "dev"

func main() {
	cli.Version = version
	os.Exit(cli.Execute(os.Stderr))
}
