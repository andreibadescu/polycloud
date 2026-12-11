// Command cleanup is the cleanup core (docs/plans/cleanup-core.md 3.3). It finds the adapters as the executables
// cleanup-<cloud> in its own directory.
package main

import (
	"os"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
