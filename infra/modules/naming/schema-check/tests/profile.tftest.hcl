# The profile checker's tests (docs/plans/naming-tags.md 3.4 and 3.16): an inline schema and document per run, each
# asserting the exact list of errors. Runs that set no schema use the first one below; the conditional and depth runs
# use the other two.

variables {
  schema = {
    "$schema" = "https://json-schema.org/draft/2020-12/schema"
    "$id"     = "https://github.com/andreibadescu/polycloud/schema-check/profile-test"
    title     = "Profile test"
    type      = "object"
    required  = ["name"]
    properties = {
      name    = { type = "string", pattern = "^[a-z]+$", minLength = 2, maxLength = 5 }
      count   = { type = "integer", minimum = 1, maximum = 3 }
      color   = { type = "string", enum = ["red", "blue"] }
      fixed   = { type = "boolean", const = true }
      version = { type = "integer", const = 1 }
      tags    = { type = "array", minItems = 1, maxItems = 2, uniqueItems = true, items = { type = "string" } }
      labels = {
        type                 = "object"
        minProperties        = 1
        propertyNames        = { pattern = "^[a-z]+$" }
        additionalProperties = { type = "integer" }
      }
    }
    additionalProperties = false
  }
  document = { name = "abc" }

  # kind a requires id (pattern ^a-), forbids extra, and limits list items' cli and map values' class; any other kind
  # requires mode; kind b with mode m also requires extra.
  conditional = {
    type = "object"
    properties = {
      kind  = { type = "string", enum = ["a", "b"] }
      mode  = { type = "string" }
      id    = { type = "string" }
      extra = { type = "string" }
      list = {
        type  = "array"
        items = { type = "object", properties = { cli = { type = "string" } }, additionalProperties = false }
      }
      map = {
        type                 = "object"
        propertyNames        = { pattern = "^[a-z0-9]+$" }
        additionalProperties = { type = "object", properties = { class = { type = "string" } }, additionalProperties = false }
      }
    }
    additionalProperties = false
    allOf = [
      {
        "if" = { properties = { kind = { const = "a" } }, required = ["kind"] }
        "then" = {
          required = ["id"]
          "not"    = { anyOf = [{ required = ["extra"] }] }
          properties = {
            id   = { pattern = "^a-[a-z]+$" }
            list = { items = { properties = { cli = { enum = ["x"] } } } }
            map  = { additionalProperties = { properties = { class = { const = "c" } } } }
          }
        }
        "else" = { required = ["mode"] }
      },
      {
        "if"   = { properties = { kind = { const = "b" }, mode = { const = "m" } }, required = ["kind", "mode"] }
        "then" = { required = ["extra"] }
      },
    ]
  }

  # Four levels below the root; d, at the fourth, is an array whose items would be a fifth.
  deep = {
    type                 = "object"
    additionalProperties = false
    properties = {
      a = {
        type                 = "object"
        additionalProperties = false
        properties = {
          b = {
            type                 = "object"
            additionalProperties = false
            properties = {
              c = {
                type                 = "object"
                additionalProperties = false
                properties = {
                  d = { type = "array" }
                }
              }
            }
          }
        }
      }
    }
  }
}

run "valid" {
  command = plan

  variables {
    document = { name = "abc", count = 2, color = "red", fixed = true, version = 1, tags = ["a", "b"], labels = { x = 1 } }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode([]) && output.valid
    error_message = "A valid document gave ${jsonencode(output.errors)}."
  }
}

run "type" {
  command = plan

  variables {
    document = { name = 5, count = 1.5 }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/count type", "/name type"]) && !output.valid
    error_message = "A wrong type and an integer with a fraction gave ${jsonencode(output.errors)}."
  }
}

run "required" {
  command = plan

  variables {
    document = {}
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["(root) required name"])
    error_message = "A missing required property gave ${jsonencode(output.errors)}."
  }
}

run "additional_properties" {
  command = plan

  variables {
    document = { name = "abc", owner = "someone" }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/owner additionalProperties"])
    error_message = "An extra property gave ${jsonencode(output.errors)}."
  }
}

run "map" {
  command = plan

  variables {
    document = { name = "abc", labels = { ok = 1, Bad = 2, n = "x" } }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/labels/Bad propertyNames", "/labels/n type"])
    error_message = "A map with a bad key and a bad value gave ${jsonencode(output.errors)}."
  }
}

run "min_properties" {
  command = plan

  variables {
    document = { name = "abc", labels = {} }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/labels minProperties"])
    error_message = "An empty map gave ${jsonencode(output.errors)}."
  }
}

run "pattern" {
  command = plan

  variables {
    document = { name = "ab1" }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/name pattern"])
    error_message = "A string outside its pattern gave ${jsonencode(output.errors)}."
  }
}

run "enum" {
  command = plan

  variables {
    document = { name = "abc", color = "green" }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/color enum"])
    error_message = "A value outside its enum gave ${jsonencode(output.errors)}."
  }
}

run "const" {
  command = plan

  variables {
    document = { name = "abc", fixed = false, version = 2 }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/fixed const", "/version const"])
    error_message = "A boolean and an integer that differ from their const gave ${jsonencode(output.errors)}."
  }
}

run "min_length" {
  command = plan

  variables {
    document = { name = "a" }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/name minLength"])
    error_message = "A short string gave ${jsonencode(output.errors)}."
  }
}

run "max_length" {
  command = plan

  variables {
    document = { name = "abcdef" }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/name maxLength"])
    error_message = "A long string gave ${jsonencode(output.errors)}."
  }
}

run "minimum" {
  command = plan

  variables {
    document = { name = "abc", count = 0 }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/count minimum"])
    error_message = "An integer below its minimum gave ${jsonencode(output.errors)}."
  }
}

run "maximum" {
  command = plan

  variables {
    document = { name = "abc", count = 4 }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/count maximum"])
    error_message = "An integer above its maximum gave ${jsonencode(output.errors)}."
  }
}

run "items" {
  command = plan

  variables {
    document = { name = "abc", tags = ["a", 1] }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/tags/1 type"])
    error_message = "An array item of the wrong type gave ${jsonencode(output.errors)}."
  }
}

run "min_items" {
  command = plan

  variables {
    document = { name = "abc", tags = [] }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/tags minItems"])
    error_message = "An empty array gave ${jsonencode(output.errors)}."
  }
}

run "max_items" {
  command = plan

  variables {
    document = { name = "abc", tags = ["a", "b", "c"] }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/tags maxItems"])
    error_message = "A long array gave ${jsonencode(output.errors)}."
  }
}

run "unique_items" {
  command = plan

  variables {
    document = { name = "abc", tags = ["a", "a"] }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/tags uniqueItems"])
    error_message = "A repeated array item gave ${jsonencode(output.errors)}."
  }
}

run "null_value" {
  command = plan

  variables {
    document = { name = "abc", count = null }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/count type"])
    error_message = "A null value gave ${jsonencode(output.errors)}."
  }
}

run "then_required" {
  command = plan

  variables {
    schema   = var.conditional
    document = { kind = "a" }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["(root) required id"])
    error_message = "A then branch's required gave ${jsonencode(output.errors)}."
  }
}

run "else_required" {
  command = plan

  variables {
    schema   = var.conditional
    document = { kind = "b" }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["(root) required mode"])
    error_message = "An else branch's required gave ${jsonencode(output.errors)}."
  }
}

run "then_not" {
  command = plan

  variables {
    schema   = var.conditional
    document = { kind = "a", id = "a-x", extra = "e" }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["(root) not extra"])
    error_message = "A then branch's not gave ${jsonencode(output.errors)}."
  }
}

run "then_pattern" {
  command = plan

  variables {
    schema   = var.conditional
    document = { kind = "a", id = "b-x" }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/id pattern"])
    error_message = "A then branch's properties pattern gave ${jsonencode(output.errors)}."
  }
}

run "if_two_consts" {
  command = plan

  variables {
    schema   = var.conditional
    document = { kind = "b", mode = "m" }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["(root) required extra"])
    error_message = "An if whose two consts match gave ${jsonencode(output.errors)}."
  }
}

run "if_two_consts_one_differs" {
  command = plan

  variables {
    schema   = var.conditional
    document = { kind = "b", mode = "n" }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode([])
    error_message = "An if with one of its two consts not matching gave ${jsonencode(output.errors)}."
  }
}

run "then_array_items" {
  command = plan

  variables {
    schema   = var.conditional
    document = { kind = "a", id = "a-x", list = [{ cli = "x" }, { cli = "y" }] }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/list/1/cli enum"])
    error_message = "A then branch reaching array items' properties gave ${jsonencode(output.errors)}."
  }
}

run "then_map_values" {
  command = plan

  variables {
    schema   = var.conditional
    document = { kind = "a", id = "a-x", map = { a1 = { class = "d" } } }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/map/a1/class const"])
    error_message = "A then branch reaching map values' properties gave ${jsonencode(output.errors)}."
  }
}

run "then_wrong_container" {
  command = plan

  variables {
    schema = {
      type = "object"
      properties = {
        kind = { type = "string" }
        list = {
          type  = "array"
          items = { type = "object", properties = { cli = { type = "string" } }, additionalProperties = false }
        }
        map = {
          type                 = "object"
          propertyNames        = { pattern = "^[a-z0-9]+$" }
          additionalProperties = { type = "object", properties = { class = { type = "string" } }, additionalProperties = false }
        }
      }
      additionalProperties = false
      allOf = [
        {
          "if" = { properties = { kind = { const = "a" } }, required = ["kind"] }
          "then" = {
            properties = {
              list = { additionalProperties = { properties = { cli = { enum = ["x"] } } } }
              map  = { items = { properties = { class = { const = "c" } } } }
            }
          }
        },
      ]
    }
    document = { kind = "a", list = [{ cli = "y" }], map = { a1 = { class = "d" } } }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode([])
    error_message = "additionalProperties on an array and items on a map gave ${jsonencode(output.errors)}."
  }
}

run "depth_four" {
  command = plan

  variables {
    schema   = var.deep
    document = { a = { b = { c = { d = [] } } } }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode([])
    error_message = "A document four levels deep gave ${jsonencode(output.errors)}."
  }
}

run "depth_five" {
  command = plan

  variables {
    schema   = var.deep
    document = { a = { b = { c = { d = ["e"] } } } }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["/a/b/c/d/0 depth"])
    error_message = "A document five levels deep gave ${jsonencode(output.errors)}."
  }
}

run "schema_depth" {
  command = plan

  variables {
    schema = {
      type                 = "object"
      additionalProperties = false
      properties = {
        a = {
          type                 = "object"
          additionalProperties = false
          properties = {
            b = {
              type                 = "object"
              additionalProperties = false
              properties = {
                c = {
                  type                 = "object"
                  additionalProperties = false
                  properties = {
                    d = { type = "array", items = { type = "string" } }
                  }
                }
              }
            }
          }
        }
      }
    }
    document = {}
  }

  assert {
    condition = jsonencode(output.errors) == jsonencode([
      "schema /properties/a/properties/b/properties/c/properties/d/items depth",
    ])
    error_message = "A schema nested five levels deep gave ${jsonencode(output.errors)}."
  }
}

run "schema_one_of" {
  command = plan

  variables {
    schema = {
      type                 = "object"
      additionalProperties = false
      properties = {
        a = { type = "string", oneOf = [{ const = "x" }] }
      }
    }
    document = { a = "x" }
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["schema /properties/a oneOf"])
    error_message = "oneOf under properties.a gave ${jsonencode(output.errors)}."
  }
}

run "schema_examples" {
  command = plan

  variables {
    schema = {
      type                 = "object"
      additionalProperties = false
      examples             = [{}]
    }
    document = {}
  }

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["schema (root) examples"])
    error_message = "examples at the root gave ${jsonencode(output.errors)}."
  }
}
