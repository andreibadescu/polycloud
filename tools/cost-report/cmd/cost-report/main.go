// Command cost-report writes a session's cost report and runs its cost checks (cost-report plan 3.3).
package main

import (
	"os"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/app"
)

func main() {
	os.Exit(app.Main(os.Args[1:], os.Stdout, os.Stderr))
}
