package engine

import (
	"fmt"
	"io"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/adapter"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/report"
)

// CheckInventory is `cleanup check-inventory` (3.12): it reads one adapter's inventory output from r and checks it as
// run would (the line and output limits, the schema, the protocol checks of 3.4, the marking decoded). It prints
// each problem as `line <n>: <error>`, in fixed text and the profile's error strings with the output's own keys
// reduced to *, never values, then a summary line. It returns 0 when the inventory is valid, else 1.
func (e *Engine) CheckInventory(r io.Reader) int {
	w := report.New(e.Out)
	p := adapter.NewInventoryParser(e.Setup.RecordSchema)
	var problems []adapter.Problem
	n, limit, _ := adapter.Scan(r, e.Limits.MaxLine, e.Limits.MaxOutput, func(n int, data []byte) bool {
		problems = append(problems, p.Line(n, data)...)
		return true
	})
	if limit != nil {
		problems = append(problems, *limit)
	} else {
		problems = append(problems, p.EOF(n+1)...)
	}
	for _, pr := range problems {
		w.Text(pr.String())
	}
	marked := 0
	for _, rec := range p.Records() {
		if _, ok := e.Setup.Marking.Check(rec.Marking); ok {
			marked++
		}
	}
	if len(problems) > 0 {
		w.Text(fmt.Sprintf("inventory invalid: %d problems", len(problems)))
		return 1
	}
	w.Text(fmt.Sprintf("inventory valid: %d records, %d lab-marked", len(p.Records()), marked))
	return 0
}
