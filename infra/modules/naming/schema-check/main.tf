# schema-check checks a document against a JSON Schema of the Polycloud profile, and refuses any schema outside that
# profile (docs/plans/naming-tags.md 3.4). Terraform has no recursion, so the schema and the document are flattened
# level by level, unrolled to the profile's limit of four levels below the root. Every expression is total: a bad
# value becomes an entry in errors, never an evaluation error.

variable "schema" {
  description = "The decoded schema, such as jsondecode(file(\"contracts/run.schema.json\"))."
  type        = any
}

variable "document" {
  description = "The decoded document to check, such as yamldecode(file(\"contracts/examples/runs/session.yaml\"))."
  type        = any
}

locals {
  # A value's kind comes from the first character of its JSON text; anything else is a number.
  kinds = { "{" = "object", "[" = "array", "\"" = "string", "t" = "boolean", "f" = "boolean", "n" = "null" }
  draft = "https://json-schema.org/draft/2020-12/schema"

  # The profile: the keywords every node, the root and each type may hold, and the forms of their values.
  node_keywords = ["type", "title", "description", "$comment"]
  root_keywords = ["$schema", "$id"]
  type_keywords = {
    object  = ["properties", "required", "additionalProperties", "propertyNames", "minProperties", "allOf"]
    array   = ["items", "minItems", "maxItems", "uniqueItems"]
    string  = ["pattern", "enum", "const", "minLength", "maxLength"]
    integer = ["minimum", "maximum", "enum", "const"]
    boolean = ["const"]
  }
  string_keywords = ["$id", "title", "description", "$comment"]
  count_keywords  = ["minProperties", "minItems", "maxItems", "minLength", "maxLength"]
  leaf_keywords   = ["const", "enum", "pattern"]
  via_kinds       = { items = "array", additionalProperties = "object" }

  # Schema nodes by schema path: "#" for the root, then the JSON text of the name for a properties step and "*" for
  # an items or additionalProperties step, so no two paths collide whatever the names hold. Each level holds the
  # children of the level before; s5 only reports nodes beyond the limit.
  s0 = { "#" = { ptr = "", node = var.schema } }
  s1 = merge([for sp, n in local.s0 : merge(
    try({
      for k, c in n.node.properties : "${sp}${jsonencode(k)}" => { ptr = "${n.ptr}/properties/${k}", node = c }
      if n.node.type == "object" && (
        lookup(local.kinds, substr(jsonencode(n.node.properties), 0, 1), "number") == "object"
      )
    }, {}),
    try({
      for c in [n.node.items] : "${sp}*" => { ptr = "${n.ptr}/items", node = c }
      if n.node.type == "array" && lookup(local.kinds, substr(jsonencode(c), 0, 1), "number") == "object"
    }, {}),
    try({
      for c in [n.node.additionalProperties] : "${sp}*" => { ptr = "${n.ptr}/additionalProperties", node = c }
      if n.node.type == "object" && lookup(local.kinds, substr(jsonencode(c), 0, 1), "number") == "object"
    }, {}),
  )]...)
  s2 = merge([for sp, n in local.s1 : merge(
    try({
      for k, c in n.node.properties : "${sp}${jsonencode(k)}" => { ptr = "${n.ptr}/properties/${k}", node = c }
      if n.node.type == "object" && (
        lookup(local.kinds, substr(jsonencode(n.node.properties), 0, 1), "number") == "object"
      )
    }, {}),
    try({
      for c in [n.node.items] : "${sp}*" => { ptr = "${n.ptr}/items", node = c }
      if n.node.type == "array" && lookup(local.kinds, substr(jsonencode(c), 0, 1), "number") == "object"
    }, {}),
    try({
      for c in [n.node.additionalProperties] : "${sp}*" => { ptr = "${n.ptr}/additionalProperties", node = c }
      if n.node.type == "object" && lookup(local.kinds, substr(jsonencode(c), 0, 1), "number") == "object"
    }, {}),
  )]...)
  s3 = merge([for sp, n in local.s2 : merge(
    try({
      for k, c in n.node.properties : "${sp}${jsonencode(k)}" => { ptr = "${n.ptr}/properties/${k}", node = c }
      if n.node.type == "object" && (
        lookup(local.kinds, substr(jsonencode(n.node.properties), 0, 1), "number") == "object"
      )
    }, {}),
    try({
      for c in [n.node.items] : "${sp}*" => { ptr = "${n.ptr}/items", node = c }
      if n.node.type == "array" && lookup(local.kinds, substr(jsonencode(c), 0, 1), "number") == "object"
    }, {}),
    try({
      for c in [n.node.additionalProperties] : "${sp}*" => { ptr = "${n.ptr}/additionalProperties", node = c }
      if n.node.type == "object" && lookup(local.kinds, substr(jsonencode(c), 0, 1), "number") == "object"
    }, {}),
  )]...)
  s4 = merge([for sp, n in local.s3 : merge(
    try({
      for k, c in n.node.properties : "${sp}${jsonencode(k)}" => { ptr = "${n.ptr}/properties/${k}", node = c }
      if n.node.type == "object" && (
        lookup(local.kinds, substr(jsonencode(n.node.properties), 0, 1), "number") == "object"
      )
    }, {}),
    try({
      for c in [n.node.items] : "${sp}*" => { ptr = "${n.ptr}/items", node = c }
      if n.node.type == "array" && lookup(local.kinds, substr(jsonencode(c), 0, 1), "number") == "object"
    }, {}),
    try({
      for c in [n.node.additionalProperties] : "${sp}*" => { ptr = "${n.ptr}/additionalProperties", node = c }
      if n.node.type == "object" && lookup(local.kinds, substr(jsonencode(c), 0, 1), "number") == "object"
    }, {}),
  )]...)
  s5 = merge([for sp, n in local.s4 : merge(
    try({
      for k, c in n.node.properties : "${sp}${jsonencode(k)}" => { ptr = "${n.ptr}/properties/${k}", node = c }
      if n.node.type == "object" && (
        lookup(local.kinds, substr(jsonencode(n.node.properties), 0, 1), "number") == "object"
      )
    }, {}),
    try({
      for c in [n.node.items] : "${sp}*" => { ptr = "${n.ptr}/items", node = c }
      if n.node.type == "array" && lookup(local.kinds, substr(jsonencode(c), 0, 1), "number") == "object"
    }, {}),
    try({
      for c in [n.node.additionalProperties] : "${sp}*" => { ptr = "${n.ptr}/additionalProperties", node = c }
      if n.node.type == "object" && lookup(local.kinds, substr(jsonencode(c), 0, 1), "number") == "object"
    }, {}),
  )]...)
  snodes = merge(local.s0, local.s1, local.s2, local.s3, local.s4)

  # What the document side needs of each schema node.
  stype  = { for sp, n in local.snodes : sp => try(tostring(n.node.type), "") }
  sprops = { for sp, n in local.snodes : sp => try(keys(n.node.properties), []) }
  spn    = { for sp, n in local.snodes : sp => try(tostring(n.node.propertyNames.pattern), null) }
  sap = { for sp, n in local.snodes : sp => (
    lookup(local.kinds, substr(jsonencode(try(n.node.additionalProperties, null)), 0, 1), "number") == "object"
  ) }
  conds = { for sp, n in local.snodes : sp => try([
    for c in n.node.allOf : c if lookup(local.kinds, substr(jsonencode(c), 0, 1), "number") == "object"
  ], []) }

  # Document nodes by an ID built like the schema path (the JSON text of each key or index), with the node's JSON
  # Pointer, its schema path and its kind. A level's children are taken only from containers that passed their type
  # check, and only where the parent allows them: every array item, and a key in properties or one that an
  # additionalProperties node takes, if it passes propertyNames. d5 only reports nodes beyond the limit.
  d0 = {
    "#" = {
      ptr   = ""
      sp    = "#"
      value = var.document
      kind  = lookup(local.kinds, substr(jsonencode(var.document), 0, 1), "number")
    }
  }
  d1 = merge([for id, n in local.d0 : {
    for k, c in try({ for key, child in n.value : tostring(key) => child }, {}) : "${id}${jsonencode(k)}" => {
      ptr   = "${n.ptr}/${k}"
      sp    = n.kind == "object" && try(contains(local.sprops[n.sp], k), false) ? "${n.sp}${jsonencode(k)}" : "${n.sp}*"
      value = c
      kind  = lookup(local.kinds, substr(jsonencode(c), 0, 1), "number")
    }
    if n.kind == "array" || (
      try(contains(local.sprops[n.sp], k) || local.sap[n.sp], false) &&
      try(length(regexall(local.spn[n.sp], k)) > 0, try(local.spn[n.sp], null) == null)
    )
  } if try(local.stype[n.sp] == n.kind, false) && contains(["object", "array"], n.kind)]...)
  d2 = merge([for id, n in local.d1 : {
    for k, c in try({ for key, child in n.value : tostring(key) => child }, {}) : "${id}${jsonencode(k)}" => {
      ptr   = "${n.ptr}/${k}"
      sp    = n.kind == "object" && try(contains(local.sprops[n.sp], k), false) ? "${n.sp}${jsonencode(k)}" : "${n.sp}*"
      value = c
      kind  = lookup(local.kinds, substr(jsonencode(c), 0, 1), "number")
    }
    if n.kind == "array" || (
      try(contains(local.sprops[n.sp], k) || local.sap[n.sp], false) &&
      try(length(regexall(local.spn[n.sp], k)) > 0, try(local.spn[n.sp], null) == null)
    )
  } if try(local.stype[n.sp] == n.kind, false) && contains(["object", "array"], n.kind)]...)
  d3 = merge([for id, n in local.d2 : {
    for k, c in try({ for key, child in n.value : tostring(key) => child }, {}) : "${id}${jsonencode(k)}" => {
      ptr   = "${n.ptr}/${k}"
      sp    = n.kind == "object" && try(contains(local.sprops[n.sp], k), false) ? "${n.sp}${jsonencode(k)}" : "${n.sp}*"
      value = c
      kind  = lookup(local.kinds, substr(jsonencode(c), 0, 1), "number")
    }
    if n.kind == "array" || (
      try(contains(local.sprops[n.sp], k) || local.sap[n.sp], false) &&
      try(length(regexall(local.spn[n.sp], k)) > 0, try(local.spn[n.sp], null) == null)
    )
  } if try(local.stype[n.sp] == n.kind, false) && contains(["object", "array"], n.kind)]...)
  d4 = merge([for id, n in local.d3 : {
    for k, c in try({ for key, child in n.value : tostring(key) => child }, {}) : "${id}${jsonencode(k)}" => {
      ptr   = "${n.ptr}/${k}"
      sp    = n.kind == "object" && try(contains(local.sprops[n.sp], k), false) ? "${n.sp}${jsonencode(k)}" : "${n.sp}*"
      value = c
      kind  = lookup(local.kinds, substr(jsonencode(c), 0, 1), "number")
    }
    if n.kind == "array" || (
      try(contains(local.sprops[n.sp], k) || local.sap[n.sp], false) &&
      try(length(regexall(local.spn[n.sp], k)) > 0, try(local.spn[n.sp], null) == null)
    )
  } if try(local.stype[n.sp] == n.kind, false) && contains(["object", "array"], n.kind)]...)
  d5 = merge([for id, n in local.d4 : {
    for k, c in try({ for key, child in n.value : tostring(key) => child }, {}) : "${id}${jsonencode(k)}" => {
      ptr = "${n.ptr}/${k}"
    }
    if n.kind == "array" || (
      try(contains(local.sprops[n.sp], k) || local.sap[n.sp], false) &&
      try(length(regexall(local.spn[n.sp], k)) > 0, try(local.spn[n.sp], null) == null)
    )
  } if try(local.stype[n.sp] == n.kind, false) && contains(["object", "array"], n.kind)]...)
  dnodes = merge(local.d0, local.d1, local.d2, local.d3, local.d4)
  # Each document node that has a schema node, with that node (s), its type (t) and whether the value has that type.
  dchecked = { for id, n in local.dnodes : id => {
    ptr   = n.ptr
    p     = n.ptr == "" ? "(root)" : n.ptr
    sp    = n.sp
    kind  = n.kind
    value = n.value
    s     = local.snodes[n.sp].node
    t     = local.stype[n.sp]
    props = local.sprops[n.sp]
    ok = local.stype[n.sp] == n.kind || (
      local.stype[n.sp] == "integer" && n.kind == "number" && try(floor(n.value) == n.value, false)
    )
  } if contains(keys(local.snodes), n.sp) }

  node_errors = flatten([for id, n in local.dchecked : n.ok ? concat(
    [for kw, bad in {
      minProperties = n.t == "object" && try(length(keys(n.value)) < n.s.minProperties, false)
      minItems      = n.t == "array" && try(length(n.value) < n.s.minItems, false)
      maxItems      = n.t == "array" && try(length(n.value) > n.s.maxItems, false)
      uniqueItems = n.t == "array" && try(
        n.s.uniqueItems == true && length(distinct([for x in n.value : jsonencode(x)])) < length(n.value), false
      )
      pattern   = n.t == "string" && try(length(regexall(n.s.pattern, n.value)) == 0, false)
      minLength = n.t == "string" && try(length(n.value) < n.s.minLength, false)
      maxLength = n.t == "string" && try(length(n.value) > n.s.maxLength, false)
      minimum   = n.t == "integer" && try(n.value < n.s.minimum, false)
      maximum   = n.t == "integer" && try(n.value > n.s.maximum, false)
      enum      = try(!contains([for x in n.s.enum : jsonencode(x)], jsonencode(n.value)), false)
      const     = try(jsonencode(n.s.const) != jsonencode(n.value), false)
    } : "${n.p} ${kw}" if bad],
    n.t == "object" ? concat(
      try([for k in n.s.required : "${n.p} required ${k}" if !contains(keys(n.value), k)], []),
      [
        for k in keys(n.value) : "${n.ptr}/${k} additionalProperties"
        if !contains(n.props, k) && try(n.s.additionalProperties == false, false)
      ],
      [
        for k in keys(n.value) : "${n.ptr}/${k} propertyNames"
        if !try(length(regexall(n.s.propertyNames.pattern, k)) > 0, !can(n.s.propertyNames.pattern))
      ],
    ) : [],
  ) : ["${n.p} type"]])

  # Conditionals: each object node's allOf items, with the branch that applies (then when every const of if matches)
  # and the kind of each child that is a document node.
  branches = flatten([for id, n in local.dchecked : [
    for c in local.conds[n.sp] : {
      id          = id
      ptr         = n.ptr
      p           = n.p
      value       = n.value
      child_kinds = { for k, v in n.value : k => try(local.dchecked["${id}${jsonencode(k)}"].kind, "") }
      b = try(c[try(alltrue(concat(
        [for k in c["if"].required : contains(keys(n.value), k)],
        [
          for k, e in c["if"].properties :
          !contains(keys(n.value), k) || jsonencode(try(n.value[k], null)) == jsonencode(e.const)
        ],
      )), false) ? "then" : "else"], {})
    }
  ] if n.ok && n.kind == "object"])

  branch_errors = flatten([for b in local.branches : concat(
    try([for k in b.b.required : "${b.p} required ${k}" if !contains(keys(b.value), k)], []),
    try(flatten([
      for r in b.b["not"].anyOf : [for k in r.required : "${b.p} not ${k}" if contains(keys(b.value), k)]
    ]), []),
  )])

  # The const, enum and pattern rules a branch's properties place on document nodes, directly or through items or
  # additionalProperties and their properties. As in JSON Schema, items reaches only an array's items and
  # additionalProperties only an object's values. A rule applies only where its node exists and passed its type check.
  leaves = flatten([for b in local.branches : [
    for k, e in try(b.b.properties, {}) : concat(
      try([
        for x in [e] : { id = "${b.id}${jsonencode(k)}", ptr = "${b.ptr}/${k}", leaf = x }
        if !contains(keys(x), "items") && !contains(keys(x), "additionalProperties")
      ], []),
      try(flatten([for via in ["items", "additionalProperties"] : [
        for i, child in { for key, value in b.value[k] : tostring(key) => value } : concat(
          try([
            for k2, e2 in e[via].properties : {
              id   = "${b.id}${jsonencode(k)}${jsonencode(i)}${jsonencode(k2)}"
              ptr  = "${b.ptr}/${k}/${i}/${k2}"
              leaf = e2
            }
          ], []),
          try([
            for x in [e[via]] : { id = "${b.id}${jsonencode(k)}${jsonencode(i)}", ptr = "${b.ptr}/${k}/${i}", leaf = x }
            if !contains(keys(x), "properties")
          ], []),
        )
      ] if contains(keys(e), via) && try(b.child_kinds[k], "") == local.via_kinds[via]]), []),
    )
  ]])

  leaf_errors = flatten([for l in local.leaves : [
    for kw, bad in {
      const = try(jsonencode(local.dchecked[l.id].value) != jsonencode(l.leaf.const), false)
      enum  = try(!contains([for x in l.leaf.enum : jsonencode(x)], jsonencode(local.dchecked[l.id].value)), false)
      pattern = try(
        local.dchecked[l.id].kind == "string" &&
        length(regexall(l.leaf.pattern, local.dchecked[l.id].value)) == 0, false
      )
    } : "${l.ptr} ${kw}" if bad
  ] if try(local.dchecked[l.id].ok, false)])

  depth_errors = [for id, n in local.d5 : "${n.ptr} depth"]

  # The schema against the profile: each node's keywords allowed for its type, and each value in its form.
  schema_nodes = { for sp, n in local.snodes : sp => {
    p      = n.ptr == "" ? "(root)" : n.ptr
    ptr    = n.ptr
    node   = n.node
    root   = sp == "#"
    object = lookup(local.kinds, substr(jsonencode(n.node), 0, 1), "number") == "object"
    t      = local.stype[sp]
    kws    = try(keys(n.node), [])
    kk     = try({ for k, v in n.node : k => lookup(local.kinds, substr(jsonencode(v), 0, 1), "number") }, {})
    ap     = local.sap[sp]
  } }

  schema_node_errors = flatten([for sp, n in local.schema_nodes : n.object ? concat(
    [
      for k in n.kws : "schema ${n.p} ${k}"
      if !contains(concat(local.node_keywords, n.root ? local.root_keywords : [], try(local.type_keywords[n.t], [])), k)
    ],
    [for k in n.kws : "schema ${n.p} ${k}" if contains(local.string_keywords, k) && n.kk[k] != "string"],
    [
      for k in n.kws : "schema ${n.p} ${k}"
      if contains(local.count_keywords, k) && !try(
        n.kk[k] == "number" && n.node[k] >= 0 && floor(n.node[k]) == n.node[k], false
      )
    ],
    [for kw, bad in {
      "type"     = !contains(keys(local.type_keywords), n.t)
      "$schema"  = contains(n.kws, "$schema") && !try(n.node["$schema"] == local.draft, false)
      properties = contains(n.kws, "properties") && try(n.kk.properties != "object", true)
      required = contains(n.kws, "required") && !try(
        n.kk.required == "array" &&
        alltrue([for x in n.node.required : lookup(local.kinds, substr(jsonencode(x), 0, 1), "number") == "string"]) &&
        length(distinct(n.node.required)) == length(n.node.required), false
      )
      additionalProperties = n.t == "object" && !try(n.node.additionalProperties == false || n.ap, false)
      propertyNames = (contains(n.kws, "propertyNames") || (n.t == "object" && n.ap)) && !try(
        n.kk.propertyNames == "object" && length(keys(n.node.propertyNames)) == 1 &&
        lookup(local.kinds, substr(jsonencode(n.node.propertyNames.pattern), 0, 1), "number") == "string" &&
        can(regexall(n.node.propertyNames.pattern, "")), false
      )
      allOf = contains(n.kws, "allOf") && !try(
        n.kk.allOf == "array" &&
        alltrue([for c in n.node.allOf : lookup(local.kinds, substr(jsonencode(c), 0, 1), "number") == "object"]), false
      )
      items       = contains(n.kws, "items") && try(n.kk.items != "object", true)
      uniqueItems = contains(n.kws, "uniqueItems") && !try(n.node.uniqueItems == true, false)
      pattern = contains(n.kws, "pattern") && !try(
        n.kk.pattern == "string" && can(regexall(n.node.pattern, "")), false
      )
      enum = contains(n.kws, "enum") && !try(n.kk.enum == "array" && length(n.node.enum) > 0 && alltrue([
        for x in n.node.enum :
        lookup(local.kinds, substr(jsonencode(x), 0, 1), "number") == (n.t == "integer" ? "number" : n.t) &&
        (n.t != "integer" || try(floor(x) == x, false))
      ]), false)
      const = contains(n.kws, "const") && !try(
        n.kk.const == (n.t == "integer" ? "number" : n.t) &&
        (n.t != "integer" || floor(n.node.const) == n.node.const), false
      )
      minimum = contains(n.kws, "minimum") && try(n.kk.minimum != "number", true)
      maximum = contains(n.kws, "maximum") && try(n.kk.maximum != "number", true)
    } : "schema ${n.p} ${kw}" if bad],
  ) : ["schema ${n.p} type"]])

  schema_depth_errors = [for sp, n in local.s5 : "schema ${n.ptr} depth"]

  # The conditionals against their own row of the profile. Each part must be an object holding only the keywords it
  # may hold; an if needs both of its keywords, and every one of its const properties listed in its required.
  cond_items = flatten([for sp, n in local.schema_nodes : [
    for i, c in n.node.allOf : { ptr = "${n.ptr}/allOf/${i}", c = c }
    if lookup(local.kinds, substr(jsonencode(c), 0, 1), "number") == "object"
  ] if n.object && try(n.kk.allOf == "array", false)])
  cond_ifs = flatten([for c in local.cond_items : [
    for k, x in c.c : { ptr = "${c.ptr}/if", owner = c.ptr, obj = x } if k == "if"
  ]])
  cond_branches = flatten([for c in local.cond_items : [
    for k, x in c.c : { ptr = "${c.ptr}/${k}", owner = c.ptr, kw = k, obj = x } if contains(["then", "else"], k)
  ]])
  cond_entries = flatten([for b in local.cond_branches : try([
    for k, e in b.obj.properties : {
      ptr   = "${b.ptr}/properties/${k}"
      owner = "${b.ptr}/properties"
      kw    = k
      obj   = e
      allowed = try(
        contains(keys(e), "items") ? ["items"] : (
          contains(keys(e), "additionalProperties") ? ["additionalProperties"] : local.leaf_keywords
        ),
        local.leaf_keywords
      )
    }
  ], [])])
  cond_vias = flatten([for e in local.cond_entries : try([
    for k, v in e.obj : {
      ptr     = "${e.ptr}/${k}"
      owner   = e.ptr
      kw      = k
      obj     = v
      allowed = try(contains(keys(v), "properties") ? ["properties"] : ["pattern", "enum"], ["pattern", "enum"])
    } if contains(["items", "additionalProperties"], k)
  ], [])])
  cond_via_entries = flatten([for v in local.cond_vias : try([
    for k, e in v.obj.properties : {
      ptr     = "${v.ptr}/properties/${k}"
      owner   = "${v.ptr}/properties"
      kw      = k
      obj     = e
      allowed = local.leaf_keywords
    }
  ], [])])

  cond_parts = concat(
    [
      for c in local.cond_items :
      { ptr = c.ptr, owner = c.ptr, kw = "allOf", obj = c.c, allowed = ["if", "then", "else"], needed = ["if"] }
    ],
    [
      for x in local.cond_ifs : {
        ptr     = x.ptr
        owner   = x.owner
        kw      = "if"
        obj     = x.obj
        allowed = ["properties", "required"]
        needed  = ["properties", "required"]
      }
    ],
    [
      for x in local.cond_branches :
      { ptr = x.ptr, owner = x.owner, kw = x.kw, obj = x.obj, allowed = ["required", "not", "properties"], needed = [] }
    ],
    flatten([for x in local.cond_ifs : try([
      for k, e in x.obj.properties : {
        ptr     = "${x.ptr}/properties/${k}"
        owner   = "${x.ptr}/properties"
        kw      = k
        obj     = e
        allowed = ["const"]
        needed  = ["const"]
      }
    ], [])]),
    [for x in local.cond_entries : merge(x, { needed = [] })],
    [for x in local.cond_vias : merge(x, { needed = [] })],
    [for x in local.cond_via_entries : merge(x, { needed = [] })],
  )
  cond_part_errors = flatten([
    for x in local.cond_parts : lookup(local.kinds, substr(jsonencode(x.obj), 0, 1), "number") == "object" ? try(concat(
      [for k in keys(x.obj) : "schema ${x.ptr} ${k}" if !contains(x.allowed, k)],
      [for k in x.needed : "schema ${x.ptr} ${k}" if !contains(keys(x.obj), k)],
    ), []) : ["schema ${x.owner} ${x.kw}"]
  ])

  cond_if_errors = flatten([for x in local.cond_ifs : [
    for kw, bad in {
      properties = try(
        lookup(local.kinds, substr(jsonencode(x.obj.properties), 0, 1), "number") != "object" ||
        length(x.obj.properties) == 0, false
      )
      required = can(x.obj.required) && !try(alltrue(concat(
        [for k in x.obj.required : lookup(local.kinds, substr(jsonencode(k), 0, 1), "number") == "string"],
        [for k, e in x.obj.properties : contains(x.obj.required, k)],
      )), false)
    } : "schema ${x.ptr} ${kw}" if bad
  ]])

  cond_branch_errors = flatten([for x in local.cond_branches : [
    for kw, bad in {
      required = can(x.obj.required) && !try(alltrue([
        for k in x.obj.required : lookup(local.kinds, substr(jsonencode(k), 0, 1), "number") == "string"
      ]), false)
      not = can(x.obj["not"]) && !try(
        length(keys(x.obj["not"])) == 1 && length(x.obj["not"].anyOf) > 0 && alltrue([
          for r in x.obj["not"].anyOf :
          length(keys(r)) == 1 && length(r.required) == 1 &&
          lookup(local.kinds, substr(jsonencode(r.required[0]), 0, 1), "number") == "string"
        ]), false
      )
      properties = can(x.obj.properties) && try(
        lookup(local.kinds, substr(jsonencode(x.obj.properties), 0, 1), "number") != "object", true
      )
    } : "schema ${x.ptr} ${kw}" if bad
  ]])

  # The values of const, enum and pattern wherever a conditional's branch holds them.
  cond_leaves = concat(
    [for x in local.cond_entries : x if !contains(x.allowed, "items") && !contains(x.allowed, "additionalProperties")],
    [for x in local.cond_vias : x if !contains(x.allowed, "properties")],
    local.cond_via_entries,
  )
  cond_leaf_errors = flatten([for x in local.cond_leaves : [
    for kw, bad in {
      enum = can(x.obj.enum) && !try(
        lookup(local.kinds, substr(jsonencode(x.obj.enum), 0, 1), "number") == "array" && length(x.obj.enum) > 0, false
      )
      pattern = can(x.obj.pattern) && !try(
        lookup(local.kinds, substr(jsonencode(x.obj.pattern), 0, 1), "number") == "string" &&
        can(regexall(x.obj.pattern, "")), false
      )
    } : "schema ${x.ptr} ${kw}" if bad
  ]])

  errors = sort(distinct(concat(
    local.node_errors,
    local.branch_errors,
    local.leaf_errors,
    local.depth_errors,
    local.schema_node_errors,
    local.schema_depth_errors,
    local.cond_part_errors,
    local.cond_if_errors,
    local.cond_branch_errors,
    local.cond_leaf_errors,
  )))
}
