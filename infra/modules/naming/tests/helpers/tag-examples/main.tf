# Test helper for tests/tag-examples.tftest.hcl (docs/plans/naming-tags.md 3.14 and 3.16): passes every entry of
# contracts/tag-examples.yaml to the naming module's probes, metadata encoded with jsonencode, and returns each
# entry with whether it should be valid and whether the module finds it valid. Fallback names are probed as names.

variable "run_record" {
  description = "The session record the module is called with (S1 in docs/plans/naming-tags.md 3.16)."
  type        = any
}

locals {
  examples = yamldecode(file("${path.module}/../../../../../../contracts/tag-examples.yaml"))

  # Every entry, valid ones first, in file order.
  tags = concat(
    [for e in local.examples.tags.valid : { key = e.key, value = e.value, expected = true }],
    [for e in local.examples.tags.invalid : { key = e.key, value = e.value, expected = false }],
  )
  names = concat(
    [for e in local.examples.names.valid : { section = "names", type = e.type, name = e.name, expected = true }],
    [for e in local.examples.names.invalid : { section = "names", type = e.type, name = e.name, expected = false }],
    [for e in local.examples.fallback_names.valid : { section = "fallback_names", type = e.type, name = e.name, expected = true }],
    [for e in local.examples.fallback_names.invalid : { section = "fallback_names", type = e.type, name = e.name, expected = false }],
  )
  descriptions = concat(
    [for e in local.examples.descriptions.valid : { value = e.value, expected = true }],
    [for e in local.examples.descriptions.invalid : { value = e.value, expected = false }],
  )
  metadata = concat(
    [for e in local.examples.metadata.valid : { value = jsonencode(e.pairs), expected = true }],
    [for e in local.examples.metadata.invalid : { value = jsonencode(e.pairs), expected = false }],
  )
}

module "naming" {
  source = "../../.."

  run_record = var.run_record
  site       = "aws1"
  stack      = "network"
  probes = {
    tags         = [for e in local.tags : { key = e.key, value = e.value }]
    names        = [for e in local.names : { type = e.type, name = e.name }]
    descriptions = [for e in local.descriptions : e.value]
    metadata     = [for e in local.metadata : e.value]
  }
}

output "sections" {
  description = "The sections of tag-examples.yaml, each with the number of its valid and invalid entries."
  value = { for s, v in local.examples : s => {
    valid   = length(v.valid)
    invalid = length(v.invalid)
  } if s != "version" }
}

output "invalid_without_why" {
  description = "Every invalid entry, by section, that has no why."
  value = { for s, v in local.examples : s => [
    for e in v.invalid : e if try(trimspace(e.why), "") == ""
  ] if s != "version" }
}

output "results" {
  description = "Per section, every entry with whether it should be valid (expected) and the module's probe result (valid)."
  value = {
    tags = [for i, e in local.tags : merge(e, { valid = module.naming.probe_results.tags[i] })]
    names = [
      for i, e in local.names : { type = e.type, name = e.name, expected = e.expected, valid = module.naming.probe_results.names[i] }
      if e.section == "names"
    ]
    fallback_names = [
      for i, e in local.names : { type = e.type, name = e.name, expected = e.expected, valid = module.naming.probe_results.names[i] }
      if e.section == "fallback_names"
    ]
    descriptions = [for i, e in local.descriptions : merge(e, { valid = module.naming.probe_results.descriptions[i] })]
    metadata     = [for i, e in local.metadata : merge(e, { valid = module.naming.probe_results.metadata[i] })]
  }
}

output "fallback_names" {
  description = "The valid fallback names, each with the site and stack it must decode to."
  value       = local.examples.fallback_names.valid
}
