// Command address-plan-check checks contracts/sites.yaml, the site registry and address plan:
//
//	address-plan-check [-list] <file>
package main

import (
	"os"

	addressplan "github.com/andreibadescu/polycloud/tools/address-plan-check"
)

func main() {
	os.Exit(addressplan.Run(os.Args[1:], os.Stdout, os.Stderr))
}
