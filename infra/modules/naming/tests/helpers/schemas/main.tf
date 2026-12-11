# Test helper for tests/schemas.tftest.hcl (docs/plans/naming-tags.md 3.16): reads the three schemas, every example
# under contracts/examples and every fixture under testdata/invalid, and checks each with schema-check.

locals {
  contracts = "${path.module}/../../../../../../contracts"
  invalid   = "${path.module}/../../../testdata/invalid"

  # Each kind of document, with the schema file that defines it.
  schema_files = { runs = "run.schema.json", accounts = "accounts.schema.json", stacks = "stack.schema.json" }
  schemas      = { for kind, file in local.schema_files : kind => jsondecode(file("${local.contracts}/${file}")) }

  # Documents by "<kind>/<file name without .yaml>".
  examples = merge([for kind in keys(local.schema_files) : {
    for f in fileset("${local.contracts}/examples/${kind}", "*.yaml") : "${kind}/${trimsuffix(f, ".yaml")}" => {
      kind     = kind
      document = yamldecode(file("${local.contracts}/examples/${kind}/${f}"))
    }
  }]...)
  fixtures = merge([for kind in keys(local.schema_files) : {
    for f in fileset("${local.invalid}/${kind}", "*.yaml") : "${kind}/${trimsuffix(f, ".yaml")}" => {
      kind     = kind
      document = yamldecode(file("${local.invalid}/${kind}/${f}"))
    }
  }]...)
}

# Each schema on its own, with an empty document, so only its profile errors matter.
module "schema" {
  source   = "../../../schema-check"
  for_each = toset(keys(local.schemas))

  schema   = local.schemas[each.key]
  document = {}
}

module "example" {
  source   = "../../../schema-check"
  for_each = toset(keys(local.examples))

  schema   = local.schemas[local.examples[each.key].kind]
  document = local.examples[each.key].document
}

module "fixture" {
  source   = "../../../schema-check"
  for_each = toset(keys(local.fixtures))

  schema   = local.schemas[local.fixtures[each.key].kind]
  document = local.fixtures[each.key].document
}

output "schema_drafts" {
  description = "Each schema's $schema."
  value       = { for kind, s in local.schemas : kind => try(s["$schema"], null) }
}

output "schema_errors" {
  description = "Each schema's errors against the profile."
  value       = { for kind, m in module.schema : kind => [for e in m.errors : e if startswith(e, "schema ")] }
}

output "examples" {
  description = "Each example's errors."
  value       = { for key, m in module.example : key => m.errors }
}

output "fixtures" {
  description = "Each invalid fixture's errors."
  value       = { for key, m in module.fixture : key => m.errors }
}
