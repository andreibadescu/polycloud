package adapter

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/marking"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/schema"
)

// Problem is a line of an adapter's output that breaks the schema or the protocol. Its text is built from fixed
// kinds, line numbers, message kinds that passed the schema's enum, and the profile's error strings with every
// document key the schema doesn't name reduced to *. So it never holds a value, nor a key, of the output (3.14).
type Problem struct {
	Line int
	Text string
}

func (p Problem) String() string { return "line " + strconv.Itoa(p.Line) + ": " + p.Text }

// keywords are the profile's error keywords that end an error string as one word.
var keywords = map[string]bool{
	"type": true, "pattern": true, "enum": true, "const": true, "minLength": true, "maxLength": true,
	"minimum": true, "maximum": true, "minItems": true, "maxItems": true, "uniqueItems": true,
	"minProperties": true, "additionalProperties": true, "propertyNames": true, "depth": true,
}

// schemaNames are the property names of contracts/inventory-record.schema.json, and schemaPaths the document
// pointers they form. Nothing else from a message's keys is printed.
var (
	schemaNames = map[string]bool{
		"version": true, "kind": true, "id": true, "type": true, "region": true, "scope": true, "name": true,
		"created_at": true, "step": true, "deleting": true, "marking": true, "source": true, "pairs": true,
		"text": true, "attributes": true, "count": true, "outcome": true, "code": true,
	}
	schemaPaths = []string{
		"/version", "/kind", "/id", "/type", "/region", "/scope", "/name", "/created_at", "/step", "/deleting",
		"/marking", "/marking/source", "/marking/pairs", "/marking/text", "/attributes", "/count", "/outcome", "/code",
	}
)

// Reduce turns a profile error string on adapter output (`<pointer> <keyword>`, or `<pointer> required <name>` and
// `<pointer> not <name>`) into fixed text: a pointer the schema names stays, the part of any other pointer below
// the longest such prefix becomes *, and a string of another form becomes `schema error`. It reads the keyword
// from the right, since a key of the document may hold spaces.
func Reduce(e string) string {
	i := strings.LastIndexByte(e, ' ')
	if i <= 0 {
		return "schema error"
	}
	if keywords[e[i+1:]] {
		return reducePointer(e[:i]) + " " + e[i+1:]
	}
	j := strings.LastIndexByte(e[:i], ' ')
	if j > 0 && (e[j+1:i] == "required" || e[j+1:i] == "not") && schemaNames[e[i+1:]] {
		return reducePointer(e[:j]) + " " + e[j+1:]
	}
	return "schema error"
}

func reducePointer(p string) string {
	if p == "(root)" {
		return p
	}
	best := ""
	for _, known := range schemaPaths {
		if p == known {
			return p
		}
		if strings.HasPrefix(p, known+"/") && len(known) > len(best) {
			best = known
		}
	}
	return best + "/*"
}

// decode reads one line: JSON with UseNumber, then the message schema. It returns the message, or the line's
// problems.
func decode(sc *schema.Schema, n int, data []byte) (map[string]any, []Problem) {
	v, err := schema.DecodeJSON(data)
	if err != nil {
		return nil, []Problem{{n, "not JSON"}}
	}
	if errs := sc.Validate(v); len(errs) > 0 {
		var out []Problem
		seen := map[string]bool{}
		for _, e := range errs {
			if r := Reduce(e); !seen[r] {
				seen[r] = true
				out = append(out, Problem{n, r})
			}
		}
		return nil, out
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, []Problem{{n, "(root) type"}}
	}
	return m, nil
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// countIs reports whether a message's count, which passed the schema, equals n.
func countIs(v any, n int) bool {
	num, ok := v.(json.Number)
	if !ok {
		return false
	}
	r, ok := new(big.Rat).SetString(string(num))
	return ok && r.Cmp(new(big.Rat).SetInt64(int64(n))) == 0
}

// step returns a message's step, which passed the schema (an integer from 1 to 7).
func step(v any) int {
	num, _ := v.(json.Number)
	f, _ := num.Float64()
	return int(f)
}

func strMap(v any) map[string]string {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, x := range m {
		out[k] = str(x)
	}
	return out
}

// toRecord converts a record that passed the schema. A created_at that matches TS but isn't a real date and time
// counts as absent.
func toRecord(m map[string]any, n int) Record {
	r := Record{
		ID: str(m["id"]), Type: str(m["type"]), Region: str(m["region"]), Scope: str(m["scope"]),
		Name: str(m["name"]), Step: step(m["step"]), Deleting: m["deleting"] == true,
		Attributes: strMap(m["attributes"]), Line: n,
	}
	if ts, ok := m["created_at"].(string); ok {
		if t, err := time.Parse(TimeLayout, ts); err == nil {
			r.CreatedAt, r.HasCreated = t, true
		}
	}
	mk, _ := m["marking"].(map[string]any)
	r.Marking = marking.Input{Source: str(mk["source"]), Pairs: strMap(mk["pairs"]), Text: str(mk["text"]), Name: r.Name}
	return r
}

// InventoryParser checks an inventory line by line: each line a message of the schema, record lines then one end
// whose count equals the records read, nothing after it, and no id twice (3.4).
type InventoryParser struct {
	schema  *schema.Schema
	records []Record
	ids     map[string]int
	end     int // the end's line, 0 before it
}

// NewInventoryParser returns a parser that checks messages against sc, contracts/inventory-record.schema.json.
func NewInventoryParser(sc *schema.Schema) *InventoryParser {
	return &InventoryParser{schema: sc, ids: map[string]int{}}
}

// Line checks line n.
func (p *InventoryParser) Line(n int, data []byte) []Problem {
	if p.end > 0 {
		return []Problem{{n, "line after end"}}
	}
	m, problems := decode(p.schema, n, data)
	if problems != nil {
		return problems
	}
	switch kind := str(m["kind"]); kind {
	case "record":
		r := toRecord(m, n)
		if first, dup := p.ids[r.ID]; dup {
			return []Problem{{n, "id repeats line " + strconv.Itoa(first)}}
		}
		p.ids[r.ID] = n
		p.records = append(p.records, r)
	case "end":
		p.end = n
		if !countIs(m["count"], len(p.records)) {
			return []Problem{{n, "end count differs from the records read"}}
		}
	default:
		return []Problem{{n, "kind " + kind + " in an inventory"}}
	}
	return nil
}

// EOF checks the end of the output, n being the number of lines read plus one.
func (p *InventoryParser) EOF(n int) []Problem {
	if p.end == 0 {
		return []Problem{{n, "no end"}}
	}
	return nil
}

// Records returns the records read.
func (p *InventoryParser) Records() []Record { return p.records }

// deleteParser checks delete output: one result per request of the call, in any order, then one end with the number
// of results, and nothing after it.
type deleteParser struct {
	schema    *schema.Schema
	requested map[string]bool
	results   map[string]Result
	lines     map[string]int
	end       int
}

func newDeleteParser(sc *schema.Schema, reqs []Request) *deleteParser {
	p := &deleteParser{schema: sc, requested: map[string]bool{}, results: map[string]Result{}, lines: map[string]int{}}
	for _, r := range reqs {
		p.requested[r.ID] = true
	}
	return p
}

func (p *deleteParser) line(n int, data []byte) []Problem {
	if p.end > 0 {
		return []Problem{{n, "line after end"}}
	}
	m, problems := decode(p.schema, n, data)
	if problems != nil {
		return problems
	}
	switch kind := str(m["kind"]); kind {
	case "result":
		id := str(m["id"])
		if !p.requested[id] {
			return []Problem{{n, "result for no request of this call"}}
		}
		if first, dup := p.lines[id]; dup {
			return []Problem{{n, "result repeats line " + strconv.Itoa(first)}}
		}
		p.lines[id] = n
		p.results[id] = Result{ID: id, Outcome: str(m["outcome"]), Code: str(m["code"])}
	case "end":
		p.end = n
		if !countIs(m["count"], len(p.results)) {
			return []Problem{{n, "end count differs from the results read"}}
		}
	default:
		return []Problem{{n, "kind " + kind + " in delete output"}}
	}
	return nil
}

func (p *deleteParser) eof(n int) []Problem {
	if p.end == 0 {
		return []Problem{{n, "no end"}}
	}
	if len(p.results) < len(p.requested) {
		return []Problem{{n, "requests without a result"}}
	}
	return nil
}

// selfRemoveParser checks self-remove output: step lines, then one end, and nothing after it.
type selfRemoveParser struct {
	schema *schema.Schema
	steps  []Step
	end    int
}

func (p *selfRemoveParser) line(n int, data []byte) []Problem {
	if p.end > 0 {
		return []Problem{{n, "line after end"}}
	}
	m, problems := decode(p.schema, n, data)
	if problems != nil {
		return problems
	}
	switch kind := str(m["kind"]); kind {
	case "step":
		p.steps = append(p.steps, Step{Name: str(m["name"]), Outcome: str(m["outcome"]), Code: str(m["code"])})
	case "end":
		p.end = n
	default:
		return []Problem{{n, "kind " + kind + " in self-remove output"}}
	}
	return nil
}

func (p *selfRemoveParser) eof(n int) []Problem {
	if p.end == 0 {
		return []Problem{{n, "no end"}}
	}
	return nil
}

// Scan reads r line by line, each line at most maxLine bytes without its LF and maxOutput bytes in all, and calls
// line for each until it returns false. It returns the number of lines read, the problem that stopped it when a
// limit did, and whether it stopped before EOF. It reads with a bufio.Reader, so a line over the limit stops it
// instead of an error after the fact.
func Scan(r io.Reader, maxLine int, maxOutput int64, line func(n int, data []byte) bool) (int, *Problem, bool) {
	br := bufio.NewReaderSize(r, maxLine+1)
	var total int64
	n := 0
	for {
		data, err := br.ReadSlice('\n')
		total += int64(len(data))
		if err == bufio.ErrBufferFull {
			return n, &Problem{n + 1, "line over the limit"}, true
		}
		if total > maxOutput {
			return n, &Problem{n + 1, "output over the limit"}, true
		}
		if len(data) > 0 {
			n++
			if !line(n, bytes.TrimSuffix(data, []byte{'\n'})) {
				return n, nil, true
			}
		}
		if err != nil {
			return n, nil, false
		}
	}
}
