package schema

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The helpers below mirror the Terraform expressions of infra/modules/naming/schema-check/main.tf over the generic
// values: map[string]any, []any, string, bool, nil, and numbers as int64, int, float64 or json.Number.

// kind is a value's JSON kind, as the Terraform module reads it from the first character of its JSON text.
func kind(v any) string {
	switch v.(type) {
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case bool:
		return "boolean"
	case nil:
		return "null"
	case int, int64, float64, json.Number:
		return "number"
	}
	return "unknown"
}

// number returns a number's exact value. As Terraform's < and > do, it also converts a string written as a number.
func number(v any) (*big.Rat, bool) {
	switch n := v.(type) {
	case int:
		return new(big.Rat).SetInt64(int64(n)), true
	case int64:
		return new(big.Rat).SetInt64(n), true
	case float64:
		r := new(big.Rat)
		if r.SetFloat64(n) == nil {
			return nil, false
		}
		return r, true
	case json.Number:
		return new(big.Rat).SetString(string(n))
	case string:
		if numberText.MatchString(n) {
			return new(big.Rat).SetString(n)
		}
	}
	return nil, false
}

var numberText = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][-+]?[0-9]+)?$`)

// integral reports whether v is a number with no fraction.
func integral(v any) bool {
	if kind(v) != "number" {
		return false
	}
	r, ok := number(v)
	return ok && r.IsInt()
}

// nonNegativeInteger reports whether v is a number, at least 0, with no fraction.
func nonNegativeInteger(v any) bool {
	r, ok := number(v)
	return ok && kind(v) == "number" && r.IsInt() && r.Sign() >= 0
}

// tfString mirrors tostring(): a string as it is, a number or a boolean as its text.
func tfString(v any) (string, bool) {
	switch s := v.(type) {
	case string:
		return s, true
	case bool:
		return strconv.FormatBool(s), true
	case json.Number:
		return string(s), true
	case int:
		return strconv.Itoa(s), true
	case int64:
		return strconv.FormatInt(s, 10), true
	case float64:
		return strconv.FormatFloat(s, 'f', -1, 64), true
	}
	return "", false
}

// canon is a canonical JSON text, so that two values are equal exactly when their texts are, as jsonencode compares
// them: object keys sorted, and numbers by their exact value.
func canon(v any) string {
	switch x := v.(type) {
	case map[string]any:
		keys := sortedKeys(x)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = strconv.Quote(k) + ":" + canon(x[k])
		}
		return "{" + strings.Join(parts, ",") + "}"
	case []any:
		parts := make([]string, len(x))
		for i, item := range x {
			parts[i] = canon(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case string:
		return strconv.Quote(x)
	case bool:
		return strconv.FormatBool(x)
	case nil:
		return "null"
	}
	if kind(v) == "number" {
		if r, ok := number(v); ok {
			return r.RatString()
		}
	}
	return "?"
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// get mirrors v.k: ok is false when v isn't an object or doesn't hold k.
func get(v any, k string) (any, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, false
	}
	x, ok := m[k]
	return x, ok
}

// has mirrors contains(keys(v), k) for an object.
func has(v any, k string) bool {
	_, ok := get(v, k)
	return ok
}

// pair is one step of a two-variable for expression.
type pair struct {
	key string
	val any
}

// pairs mirrors `for k, v in coll`: an array's indexes as decimal text, or an object's keys in order.
func pairs(v any) ([]pair, bool) {
	switch x := v.(type) {
	case []any:
		out := make([]pair, len(x))
		for i, item := range x {
			out[i] = pair{strconv.Itoa(i), item}
		}
		return out, true
	case map[string]any:
		keys := sortedKeys(x)
		out := make([]pair, len(keys))
		for i, k := range keys {
			out[i] = pair{k, x[k]}
		}
		return out, true
	}
	return nil, false
}

// elems mirrors `for v in coll`: an array's items, or an object's values in key order.
func elems(v any) ([]any, bool) {
	ps, ok := pairs(v)
	if !ok {
		return nil, false
	}
	out := make([]any, len(ps))
	for i, p := range ps {
		out[i] = p.val
	}
	return out, true
}

// length mirrors length(): an array's or an object's size, or a string's characters.
func length(v any) (int, bool) {
	switch x := v.(type) {
	case []any:
		return len(x), true
	case map[string]any:
		return len(x), true
	case string:
		return utf8.RuneCountInString(x), true
	}
	return 0, false
}

// stringsOf mirrors a for expression that turns every element of coll into text: ok is false when coll isn't a
// collection or an element has no text.
func stringsOf(coll any) ([]string, bool) {
	vs, ok := elems(coll)
	if !ok {
		return nil, false
	}
	out := make([]string, len(vs))
	for i, v := range vs {
		s, ok := tfString(v)
		if !ok {
			return nil, false
		}
		out[i] = s
	}
	return out, true
}

// DecodeJSON decodes one JSON document into the generic values, numbers as json.Number. Anything after the first
// value, other than white space, is an error.
func DecodeJSON(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("data after the JSON value")
	}
	return v, nil
}
