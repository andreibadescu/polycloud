package schema

import (
	"reflect"
	"strings"
	"testing"
)

func mustJSON(t *testing.T, text string) any {
	t.Helper()
	v, err := DecodeJSON([]byte(text))
	if err != nil {
		t.Fatalf("bad test JSON %s: %v", text, err)
	}
	return v
}

func expect(t *testing.T, got []string, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got == nil {
		got = []string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("errors %q, want %q", got, want)
	}
}

// The schemas of infra/modules/naming/schema-check/tests/profile.tftest.hcl, written as JSON.
const (
	profileSchema = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://github.com/andreibadescu/polycloud/schema-check/profile-test",
  "title": "Profile test",
  "type": "object",
  "required": ["name"],
  "properties": {
    "name": {"type": "string", "pattern": "^[a-z]+$", "minLength": 2, "maxLength": 5},
    "count": {"type": "integer", "minimum": 1, "maximum": 3},
    "color": {"type": "string", "enum": ["red", "blue"]},
    "fixed": {"type": "boolean", "const": true},
    "version": {"type": "integer", "const": 1},
    "tags": {"type": "array", "minItems": 1, "maxItems": 2, "uniqueItems": true, "items": {"type": "string"}},
    "labels": {
      "type": "object",
      "minProperties": 1,
      "propertyNames": {"pattern": "^[a-z]+$"},
      "additionalProperties": {"type": "integer"}
    }
  },
  "additionalProperties": false
}`
	conditionalSchema = `{
  "type": "object",
  "properties": {
    "kind": {"type": "string", "enum": ["a", "b"]},
    "mode": {"type": "string"},
    "id": {"type": "string"},
    "extra": {"type": "string"},
    "list": {
      "type": "array",
      "items": {"type": "object", "properties": {"cli": {"type": "string"}}, "additionalProperties": false}
    },
    "map": {
      "type": "object",
      "propertyNames": {"pattern": "^[a-z0-9]+$"},
      "additionalProperties": {"type": "object", "properties": {"class": {"type": "string"}}, "additionalProperties": false}
    }
  },
  "additionalProperties": false,
  "allOf": [
    {
      "if": {"properties": {"kind": {"const": "a"}}, "required": ["kind"]},
      "then": {
        "required": ["id"],
        "not": {"anyOf": [{"required": ["extra"]}]},
        "properties": {
          "id": {"pattern": "^a-[a-z]+$"},
          "list": {"items": {"properties": {"cli": {"enum": ["x"]}}}},
          "map": {"additionalProperties": {"properties": {"class": {"const": "c"}}}}
        }
      },
      "else": {"required": ["mode"]}
    },
    {
      "if": {"properties": {"kind": {"const": "b"}, "mode": {"const": "m"}}, "required": ["kind", "mode"]},
      "then": {"required": ["extra"]}
    }
  ]
}`
	deepSchema = `{
  "type": "object", "additionalProperties": false,
  "properties": {"a": {
    "type": "object", "additionalProperties": false,
    "properties": {"b": {
      "type": "object", "additionalProperties": false,
      "properties": {"c": {
        "type": "object", "additionalProperties": false,
        "properties": {"d": {"type": "array"}}
      }}
    }}
  }}
}`
	wrongContainerSchema = `{
  "type": "object",
  "properties": {
    "kind": {"type": "string"},
    "list": {
      "type": "array",
      "items": {"type": "object", "properties": {"cli": {"type": "string"}}, "additionalProperties": false}
    },
    "map": {
      "type": "object",
      "propertyNames": {"pattern": "^[a-z0-9]+$"},
      "additionalProperties": {"type": "object", "properties": {"class": {"type": "string"}}, "additionalProperties": false}
    }
  },
  "additionalProperties": false,
  "allOf": [
    {
      "if": {"properties": {"kind": {"const": "a"}}, "required": ["kind"]},
      "then": {
        "properties": {
          "list": {"additionalProperties": {"properties": {"cli": {"enum": ["x"]}}}},
          "map": {"items": {"properties": {"class": {"const": "c"}}}}
        }
      }
    }
  ]
}`
	schemaDepthSchema = `{
  "type": "object", "additionalProperties": false,
  "properties": {"a": {
    "type": "object", "additionalProperties": false,
    "properties": {"b": {
      "type": "object", "additionalProperties": false,
      "properties": {"c": {
        "type": "object", "additionalProperties": false,
        "properties": {"d": {"type": "array", "items": {"type": "string"}}}
      }}
    }}
  }}
}`
)

// TestProfile runs every case of infra/modules/naming/schema-check/tests/profile.tftest.hcl, with the same documents
// and the same expected errors, so the Go and Terraform checkers are shown to agree.
func TestProfile(t *testing.T) {
	cases := []struct {
		name, schema, doc string
		want              []string
	}{
		{"valid", profileSchema, `{"name": "abc", "count": 2, "color": "red", "fixed": true, "version": 1, "tags": ["a", "b"], "labels": {"x": 1}}`, nil},
		{"type", profileSchema, `{"name": 5, "count": 1.5}`, []string{"/count type", "/name type"}},
		{"required", profileSchema, `{}`, []string{"(root) required name"}},
		{"additional_properties", profileSchema, `{"name": "abc", "owner": "someone"}`, []string{"/owner additionalProperties"}},
		{"map", profileSchema, `{"name": "abc", "labels": {"ok": 1, "Bad": 2, "n": "x"}}`, []string{"/labels/Bad propertyNames", "/labels/n type"}},
		{"min_properties", profileSchema, `{"name": "abc", "labels": {}}`, []string{"/labels minProperties"}},
		{"pattern", profileSchema, `{"name": "ab1"}`, []string{"/name pattern"}},
		{"enum", profileSchema, `{"name": "abc", "color": "green"}`, []string{"/color enum"}},
		{"const", profileSchema, `{"name": "abc", "fixed": false, "version": 2}`, []string{"/fixed const", "/version const"}},
		{"min_length", profileSchema, `{"name": "a"}`, []string{"/name minLength"}},
		{"max_length", profileSchema, `{"name": "abcdef"}`, []string{"/name maxLength"}},
		{"minimum", profileSchema, `{"name": "abc", "count": 0}`, []string{"/count minimum"}},
		{"maximum", profileSchema, `{"name": "abc", "count": 4}`, []string{"/count maximum"}},
		{"items", profileSchema, `{"name": "abc", "tags": ["a", 1]}`, []string{"/tags/1 type"}},
		{"min_items", profileSchema, `{"name": "abc", "tags": []}`, []string{"/tags minItems"}},
		{"max_items", profileSchema, `{"name": "abc", "tags": ["a", "b", "c"]}`, []string{"/tags maxItems"}},
		{"unique_items", profileSchema, `{"name": "abc", "tags": ["a", "a"]}`, []string{"/tags uniqueItems"}},
		{"null_value", profileSchema, `{"name": "abc", "count": null}`, []string{"/count type"}},
		{"then_required", conditionalSchema, `{"kind": "a"}`, []string{"(root) required id"}},
		{"else_required", conditionalSchema, `{"kind": "b"}`, []string{"(root) required mode"}},
		{"then_not", conditionalSchema, `{"kind": "a", "id": "a-x", "extra": "e"}`, []string{"(root) not extra"}},
		{"then_pattern", conditionalSchema, `{"kind": "a", "id": "b-x"}`, []string{"/id pattern"}},
		{"if_two_consts", conditionalSchema, `{"kind": "b", "mode": "m"}`, []string{"(root) required extra"}},
		{"if_two_consts_one_differs", conditionalSchema, `{"kind": "b", "mode": "n"}`, nil},
		{"then_array_items", conditionalSchema, `{"kind": "a", "id": "a-x", "list": [{"cli": "x"}, {"cli": "y"}]}`, []string{"/list/1/cli enum"}},
		{"then_map_values", conditionalSchema, `{"kind": "a", "id": "a-x", "map": {"a1": {"class": "d"}}}`, []string{"/map/a1/class const"}},
		{"then_wrong_container", wrongContainerSchema, `{"kind": "a", "list": [{"cli": "y"}], "map": {"a1": {"class": "d"}}}`, nil},
		{"depth_four", deepSchema, `{"a": {"b": {"c": {"d": []}}}}`, nil},
		{"depth_five", deepSchema, `{"a": {"b": {"c": {"d": ["e"]}}}}`, []string{"/a/b/c/d/0 depth"}},
		{"schema_depth", schemaDepthSchema, `{}`, []string{"schema /properties/a/properties/b/properties/c/properties/d/items depth"}},
		{"schema_one_of", `{"type": "object", "additionalProperties": false, "properties": {"a": {"type": "string", "oneOf": [{"const": "x"}]}}}`, `{"a": "x"}`, []string{"schema /properties/a oneOf"}},
		{"schema_examples", `{"type": "object", "additionalProperties": false, "examples": [{}]}`, `{}`, []string{"schema (root) examples"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expect(t, New(mustJSON(t, c.schema)).Validate(mustJSON(t, c.doc)), c.want...)
		})
	}
}

// TestProfileRefusals has one case per refusal of a schema outside the profile (`schema <pointer> <keyword>`).
func TestProfileRefusals(t *testing.T) {
	prop := func(name, node string) string {
		return `{"type": "object", "additionalProperties": false, "properties": {"` + name + `": ` + node + `}}`
	}
	cond := func(c string) string {
		return `{"type": "object", "additionalProperties": false, "properties": {"kind": {"type": "string"}, "id": {"type": "string"}}, "allOf": [` + c + `]}`
	}
	const okIf = `"if": {"properties": {"kind": {"const": "a"}}, "required": ["kind"]}`
	cases := []struct {
		name, schema string
		want         []string
	}{
		{"unknown_keyword", `{"type": "object", "additionalProperties": false, "examples": [{}]}`, []string{"schema (root) examples"}},
		{"root_keyword_below_root", prop("a", `{"type": "string", "$id": "x"}`), []string{"schema /properties/a $id"}},
		{"keyword_of_another_type", prop("a", `{"type": "integer", "pattern": "^a$"}`), []string{"schema /properties/a pattern"}},
		{"string_keyword_not_string", prop("a", `{"type": "string", "title": 5}`), []string{"schema /properties/a title"}},
		{"count_negative", prop("a", `{"type": "string", "minLength": -1}`), []string{"schema /properties/a minLength"}},
		{"count_fraction", prop("l", `{"type": "array", "maxItems": 1.5}`), []string{"schema /properties/l maxItems"}},
		{"type_missing", prop("a", `{"description": "x"}`), []string{"schema /properties/a type"}},
		{"type_outside_profile", prop("a", `{"type": "number"}`), []string{"schema /properties/a type"}},
		{"node_not_object", prop("a", `"string"`), []string{"schema /properties/a type"}},
		{"schema_draft", `{"$schema": "http://json-schema.org/draft-07/schema#", "type": "object", "additionalProperties": false}`, []string{"schema (root) $schema"}},
		{"properties_not_object", `{"type": "object", "additionalProperties": false, "properties": []}`, []string{"schema (root) properties"}},
		{"required_repeated", `{"type": "object", "additionalProperties": false, "required": ["a", "a"], "properties": {"a": {"type": "string"}}}`, []string{"schema (root) required"}},
		{"additional_properties_missing", prop("a", `{"type": "object"}`), []string{"schema /properties/a additionalProperties"}},
		{"additional_properties_true", `{"type": "object", "additionalProperties": true}`, []string{"schema (root) additionalProperties"}},
		{"map_without_property_names", prop("m", `{"type": "object", "additionalProperties": {"type": "string"}}`), []string{"schema /properties/m propertyNames"}},
		{"property_names_extra_keyword", prop("m", `{"type": "object", "propertyNames": {"pattern": "^a$", "maxLength": 3}, "additionalProperties": {"type": "string"}}`), []string{"schema /properties/m propertyNames"}},
		{"property_names_not_compiling", prop("m", `{"type": "object", "propertyNames": {"pattern": "^(a$"}, "additionalProperties": {"type": "string"}}`), []string{"schema /properties/m propertyNames"}},
		{"all_of_not_array", `{"type": "object", "additionalProperties": false, "allOf": {}}`, []string{"schema (root) allOf"}},
		{"items_not_object", prop("l", `{"type": "array", "items": [{"type": "string"}]}`), []string{"schema /properties/l items"}},
		{"unique_items_false", prop("l", `{"type": "array", "uniqueItems": false, "items": {"type": "string"}}`), []string{"schema /properties/l uniqueItems"}},
		{"pattern_not_compiling", prop("a", `{"type": "string", "pattern": "^(a$"}`), []string{"schema /properties/a pattern"}},
		{"enum_empty", prop("a", `{"type": "string", "enum": []}`), []string{"schema /properties/a enum"}},
		{"enum_wrong_kind", prop("a", `{"type": "integer", "enum": [1, "2"]}`), []string{"schema /properties/a enum"}},
		{"const_fraction", prop("a", `{"type": "integer", "const": 1.5}`), []string{"schema /properties/a const"}},
		{"minimum_not_number", prop("a", `{"type": "integer", "minimum": "1"}`), []string{"schema /properties/a minimum"}},
		{"conditional_unknown_keyword", cond(`{` + okIf + `, "then": {"required": ["id"]}, "oneOf": []}`), []string{"schema /allOf/0 oneOf"}},
		{"conditional_without_if", cond(`{"then": {"required": ["id"]}}`), []string{"schema /allOf/0 if"}},
		{"if_without_required", cond(`{"if": {"properties": {"kind": {"const": "a"}}}, "then": {"required": ["id"]}}`), []string{"schema /allOf/0/if required"}},
		{"if_enum", cond(`{"if": {"properties": {"kind": {"enum": ["a"]}}, "required": ["kind"]}, "then": {"required": ["id"]}}`), []string{"schema /allOf/0/if/properties/kind const", "schema /allOf/0/if/properties/kind enum"}},
		{"if_const_not_required", cond(`{"if": {"properties": {"kind": {"const": "a"}}, "required": []}, "then": {"required": ["id"]}}`), []string{"schema /allOf/0/if required"}},
		{"if_properties_empty", cond(`{"if": {"properties": {}, "required": ["kind"]}, "then": {"required": ["id"]}}`), []string{"schema /allOf/0/if properties"}},
		{"branch_keyword", cond(`{` + okIf + `, "then": {"type": "object"}}`), []string{"schema /allOf/0/then type"}},
		{"branch_not_object", cond(`{` + okIf + `, "then": "x"}`), []string{"schema /allOf/0 then"}},
		{"branch_not_form", cond(`{` + okIf + `, "then": {"not": {"required": ["id"]}}}`), []string{"schema /allOf/0/then not"}},
		{"branch_required_not_strings", cond(`{` + okIf + `, "then": {"required": [1]}}`), []string{"schema /allOf/0/then required"}},
		{"branch_properties_not_object", cond(`{` + okIf + `, "then": {"properties": []}}`), []string{"schema /allOf/0/then properties"}},
		{"branch_entry_keyword", cond(`{` + okIf + `, "then": {"properties": {"id": {"type": "string"}}}}`), []string{"schema /allOf/0/then/properties/id type"}},
		{"branch_entry_enum_empty", cond(`{` + okIf + `, "then": {"properties": {"id": {"enum": []}}}}`), []string{"schema /allOf/0/then/properties/id enum"}},
		{"branch_entry_pattern_not_compiling", cond(`{` + okIf + `, "then": {"properties": {"id": {"pattern": "^(a$"}}}}`), []string{"schema /allOf/0/then/properties/id pattern"}},
		{"branch_entry_items_and_additional_properties", cond(`{` + okIf + `, "then": {"properties": {"id": {"items": {"enum": ["x"]}, "additionalProperties": {"enum": ["y"]}}}}}`), []string{"schema /allOf/0/then/properties/id additionalProperties"}},
		{"branch_via_keyword", cond(`{` + okIf + `, "then": {"properties": {"id": {"items": {"properties": {"cli": {"enum": ["x"]}}, "pattern": "^a$"}}}}}`), []string{"schema /allOf/0/then/properties/id/items pattern"}},
		{"branch_via_entry_keyword", cond(`{` + okIf + `, "then": {"properties": {"id": {"additionalProperties": {"properties": {"class": {"type": "string"}}}}}}}`), []string{"schema /allOf/0/then/properties/id/additionalProperties/properties/class type"}},
		{"schema_depth", schemaDepthSchema, []string{"schema /properties/a/properties/b/properties/c/properties/d/items depth"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := New(mustJSON(t, c.schema))
			expect(t, s.ProfileErrors(), c.want...)
			got := strings.Join(s.Validate(map[string]any{}), "\n") + "\n"
			for _, e := range c.want {
				if !strings.Contains(got, e+"\n") {
					t.Errorf("a document checked against the schema lacks %q", e)
				}
			}
		})
	}
}

// TestNumbers covers the value forms the decoders produce: YAML integers as int64, JSON numbers as json.Number.
func TestNumbers(t *testing.T) {
	s := New(mustJSON(t, profileSchema))
	expect(t, s.Validate(map[string]any{"name": "abc", "count": int64(2), "version": int64(1)}))
	expect(t, s.Validate(map[string]any{"name": "abc", "count": int64(9)}), "/count maximum")
	expect(t, s.Validate(mustJSON(t, `{"name": "abc", "count": 2.0, "version": 1e0}`)))
	expect(t, s.Validate(mustJSON(t, `{"name": "abc", "count": "2"}`)), "/count type")
	expect(t, s.Validate(mustJSON(t, `{"name": "abc", "tags": ["a", "b"], "labels": {"x": 1.0}}`)))
}

func TestDecodeJSON(t *testing.T) {
	for _, bad := range []string{``, `{`, `{} x`, `{} {}`, `{"a": 1}]`} {
		if _, err := DecodeJSON([]byte(bad)); err == nil {
			t.Errorf("%q decoded", bad)
		}
	}
	if _, err := DecodeJSON([]byte("{\"a\": 1}\n")); err != nil {
		t.Errorf("a document with a final newline gave %v", err)
	}
}
