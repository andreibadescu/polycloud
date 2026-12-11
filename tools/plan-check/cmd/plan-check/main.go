// Command plan-check checks Terraform plans, the contracts they rely on and the stacks' sources
// (docs/plans/plan-check.md):
//
//	plan-check -repo <dir> -examples
//	plan-check -repo <dir> -preinit
//	plan-check -repo <dir> -stack <provider>/<stack> -site <site> -run <run.yaml> <plan.json>
package main

import (
	"os"

	plancheck "github.com/andreibadescu/polycloud/tools/plan-check"
)

func main() {
	os.Exit(plancheck.Run(os.Args[1:], os.Stdout, os.Stderr))
}
