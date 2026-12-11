// Package source reads each provider's cost data into normalised rows (cost-report plan 3.10 to 3.12): the AWS and
// Azure FOCUS CSV files, and the output of the two Google Cloud queries, whose text it also holds.
package source

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
)

// ParseError is a problem in one file read from a cloud. It names the file only by provider, month and index, or
// as a query's output, and gives the row and column; never a value from the file or a library's error text.
type ParseError struct {
	File    string // such as "aws data file 2 of 3, 2026-12" or "gcp focus query output"
	Row     int    // 0 when the problem isn't in a row
	Column  string // empty when the problem isn't in one column
	Problem string
}

func (e *ParseError) Error() string {
	var b strings.Builder
	b.WriteString(e.File)
	if e.Row > 0 {
		fmt.Fprintf(&b, ", row %d", e.Row)
	}
	if e.Column != "" {
		b.WriteString(", column " + e.Column)
	}
	b.WriteString(": " + e.Problem)
	return b.String()
}

// The FOCUS columns read (plan 3.10). Every other column is ignored.
const (
	colBilledCost = "BilledCost"
	colCurrency   = "BillingCurrency"
	colCategory   = "ChargeCategory"
	colStart      = "ChargePeriodStart"
	colEnd        = "ChargePeriodEnd"
	colTags       = "Tags"
)

var focusColumns = []string{colBilledCost, colCurrency, colCategory, colStart, colEnd, colTags}

// creditCategory is the FOCUS ChargeCategory of credits; every other category is cost before credits.
const creditCategory = "Credit"

var bom = []byte{0xef, 0xbb, 0xbf}

// ReadFOCUSCSV reads one AWS or Azure FOCUS CSV file, named file in errors, and emits each row whose charge period
// overlaps the read range [readStart, readEnd). Every row is checked, inside the range or not. A byte-order mark at
// the start is dropped. An error from emit stops the read; cost.ErrSecondCurrency becomes a ParseError on the row.
func ReadFOCUSCSV(r io.Reader, provider, file string, readStart, readEnd time.Time, emit func(*cost.Row) error) error {
	br := bufio.NewReader(r)
	if head, err := br.Peek(len(bom)); err == nil && bytes.Equal(head, bom) {
		if _, err := br.Discard(len(bom)); err != nil {
			return &ParseError{File: file, Problem: "can't be read"}
		}
	}
	cr := csv.NewReader(br)
	cr.ReuseRecord = true
	header, err := cr.Read()
	if errors.Is(err, io.EOF) {
		return &ParseError{File: file, Row: 1, Problem: "no header"}
	}
	if err != nil {
		return &ParseError{File: file, Row: 1, Problem: "not a valid CSV row"}
	}
	index := map[string]int{}
	for _, want := range focusColumns {
		count := 0
		for i, name := range header {
			if name == want {
				index[want] = i
				count++
			}
		}
		switch count {
		case 0:
			return &ParseError{File: file, Row: 1, Column: want, Problem: "missing"}
		case 1:
		default:
			return &ParseError{File: file, Row: 1, Column: want, Problem: "repeated"}
		}
	}
	for row := 2; ; row++ {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return &ParseError{File: file, Row: row, Problem: "not a valid CSV row"}
		}
		fail := func(column, problem string) error {
			return &ParseError{File: file, Row: row, Column: column, Problem: problem}
		}
		start, ok := cost.ParseChargeTime(rec[index[colStart]])
		if !ok {
			return fail(colStart, "not a timestamp")
		}
		end, ok := cost.ParseChargeTime(rec[index[colEnd]])
		if !ok {
			return fail(colEnd, "not a timestamp")
		}
		if !end.After(start) {
			return fail(colEnd, "not after "+colStart)
		}
		amount, ok := cost.ParseAmount(rec[index[colBilledCost]])
		if !ok {
			return fail(colBilledCost, "not a decimal amount")
		}
		currency := rec[index[colCurrency]]
		if !cost.ValidCurrency(currency) {
			return fail(colCurrency, "not a three-letter currency code")
		}
		tags, ok := parseTags(rec[index[colTags]])
		if !ok {
			return fail(colTags, "not a JSON object")
		}
		if !start.Before(readEnd) || !end.After(readStart) {
			continue
		}
		out := &cost.Row{
			Provider: provider,
			Start:    start,
			End:      end,
			Currency: currency,
			Gross:    amount,
			Credit:   new(big.Rat),
		}
		if rec[index[colCategory]] == creditCategory {
			out.Gross, out.Credit = out.Credit, out.Gross
		}
		out.Session, out.Site, out.Tenant = cost.ReadTags(provider, tags)
		if err := emit(out); err != nil {
			if errors.Is(err, cost.ErrSecondCurrency) {
				return fail(colCurrency, "a second billing currency")
			}
			return err
		}
	}
}

// parseTags reads a FOCUS Tags value: empty is no tags; a value that doesn't start with { gets the braces Cost
// Management leaves out; then it must be exactly one JSON object. Keys are kept in order, repeats included.
func parseTags(s string) ([]cost.KV, bool) {
	if s == "" {
		return nil, true
	}
	if s[0] != '{' {
		s = "{" + s + "}"
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, false
	}
	var out []cost.KV
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, false
		}
		key, ok := tok.(string)
		if !ok {
			return nil, false
		}
		var v any
		if err := dec.Decode(&v); err != nil {
			return nil, false
		}
		out = append(out, cost.KV{Key: key, Value: v})
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return nil, false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, false
	}
	return out, true
}
