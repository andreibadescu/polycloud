package source

import (
	"bytes"
	"encoding/json"
	"errors"
	"math/big"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
)

// The Google Cloud sources (plan 3.12).
const (
	SourceFocus    = "focus"
	SourceStandard = "standard"
)

// MaxRows is bq's --max_rows for the row query. A result of that many rows may be truncated, so it is refused.
const MaxRows = 100000

// outputName names a query's output in errors.
func outputName(source string) string {
	return "gcp " + source + " query output"
}

// rows decodes bq's JSON output: a list of objects. An empty output is no rows.
func rows(data []byte, file string) ([]map[string]json.RawMessage, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}
	var out []map[string]json.RawMessage
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, &ParseError{File: file, Problem: "not a JSON list of rows"}
	}
	return out, nil
}

// field reads one column of a row: a string, or absent or null. Anything else is an error.
func field(row map[string]json.RawMessage, column, file string, n int) (string, bool, error) {
	raw, ok := row[column]
	if !ok || string(raw) == "null" {
		return "", false, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false, &ParseError{File: file, Row: n, Column: column, Problem: "not a string"}
	}
	return s, true, nil
}

// ReadGCPRows reads the output of the FOCUS or standard row query (source) and emits each row whose period
// overlaps the read range [readStart, readEnd). On FOCUS, net is BilledCost, which already holds the credits, so
// gross is net minus credits; on the standard export, gross is cost (plan 3.7). Labels come as the session, site
// and tenant columns, null when the label is absent.
func ReadGCPRows(data []byte, source string, readStart, readEnd time.Time, emit func(*cost.Row) error) error {
	file := outputName(source)
	list, err := rows(data, file)
	if err != nil {
		return err
	}
	if len(list) >= MaxRows {
		return &ParseError{File: file, Problem: "100000 rows, possibly truncated"}
	}
	amountColumn := "net"
	if source == SourceStandard {
		amountColumn = "gross"
	}
	for i, row := range list {
		n := i + 1
		fail := func(column, problem string) error {
			return &ParseError{File: file, Row: n, Column: column, Problem: problem}
		}
		get := func(column string) (string, error) {
			v, ok, err := field(row, column, file, n)
			if err == nil && !ok {
				err = fail(column, "missing")
			}
			return v, err
		}
		var s [5]string
		for j, column := range []string{"period_start", "period_end", "currency", amountColumn, "credits"} {
			if s[j], err = get(column); err != nil {
				return err
			}
		}
		start, ok := cost.ParseChargeTime(s[0])
		if !ok {
			return fail("period_start", "not a timestamp")
		}
		end, ok := cost.ParseChargeTime(s[1])
		if !ok {
			return fail("period_end", "not a timestamp")
		}
		if !end.After(start) {
			return fail("period_end", "not after period_start")
		}
		if !cost.ValidCurrency(s[2]) {
			return fail("currency", "not a three-letter currency code")
		}
		amount, ok := cost.ParseAmount(s[3])
		if !ok {
			return fail(amountColumn, "not a decimal amount")
		}
		credits, ok := cost.ParseAmount(s[4])
		if !ok {
			return fail("credits", "not a decimal amount")
		}
		var tags [3]cost.Tag
		for j, column := range []string{"session", "site", "tenant"} {
			v, set, err := field(row, column, file, n)
			if err != nil {
				return err
			}
			tags[j] = cost.Tag{Value: v, Set: set}
		}
		if !start.Before(readEnd) || !end.After(readStart) {
			continue
		}
		gross := amount
		if source == SourceFocus {
			gross = new(big.Rat).Sub(amount, credits)
		}
		r := &cost.Row{
			Provider: cost.GCP,
			Start:    start,
			End:      end,
			Currency: s[2],
			Session:  tags[0],
			Site:     tags[1],
			Tenant:   tags[2],
			Gross:    gross,
			Credit:   credits,
		}
		if err := emit(r); err != nil {
			if errors.Is(err, cost.ErrSecondCurrency) {
				return fail("currency", "a second billing currency")
			}
			return err
		}
	}
	return nil
}

// ReadGCPAsOf reads the output of a timestamp query: one row whose as_of is the latest append time, or null when
// the table has no rows. ok is false for null.
func ReadGCPAsOf(data []byte, source string) (asOf time.Time, ok bool, err error) {
	file := outputName(source)
	list, err := rows(data, file)
	if err != nil {
		return time.Time{}, false, err
	}
	if len(list) != 1 {
		return time.Time{}, false, &ParseError{File: file, Problem: "not exactly one row"}
	}
	v, set, err := field(list[0], "as_of", file, 1)
	if err != nil || !set {
		return time.Time{}, false, err
	}
	t, valid := cost.ParseChargeTime(v)
	if !valid {
		return time.Time{}, false, &ParseError{File: file, Row: 1, Column: "as_of", Problem: "not a timestamp"}
	}
	return t, true, nil
}
