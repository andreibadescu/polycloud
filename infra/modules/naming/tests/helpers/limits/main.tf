# Test helper for tests/limits.tftest.hcl (docs/plans/naming-tags.md 3.16): for every type in rules.yaml, and for
# defaults (as aws_vpc), builds a name of exactly the type's maximum length in its form, padded with a, and one a
# longer, and probes both through the naming module.

locals {
  rules = yamldecode(file("${path.module}/../../../rules.yaml"))
  pad   = join("", [for i in range(80) : "aaaaaaaaaaaaaaaa"])

  types = merge(local.rules.types, { aws_vpc = local.rules.defaults })
  cases = { for type, rule in local.types : type => {
    form = rule.form
    max  = rule.max
    site = (
      type == "generic" ? "mac1" : startswith(type, "aws_") ? "aws1" : startswith(type, "azurerm_") ? "az1" : "gcp1"
    )
  } }

  # The fixed parts of each form around the padding, at the case's site.
  frames = { for type, c in local.cases : type => (
    c.form == "alnum" ? { head = "pc${c.site}", tail = "" } :
    c.form == "node-pool" ? { head = "", tail = "" } :
    c.form == "fallback" ? { head = "pc-${c.site}-", tail = "-q" } :
    c.form == "s3-account-regional" ? { head = "pc-${c.site}-", tail = "-123456789012-us-east-1-an" } :
    { head = "pc-${c.site}-", tail = "" }
  ) }
  longest = { for type, f in local.frames : type => (
    "${f.head}${substr(local.pad, 0, local.cases[type].max - length(f.head) - length(f.tail))}${f.tail}"
  ) }
  overlong = { for type, f in local.frames : type => (
    "${f.head}${substr(local.pad, 0, local.cases[type].max + 1 - length(f.head) - length(f.tail))}${f.tail}"
  ) }

  order = sort(keys(local.cases))
}

module "naming" {
  source = "../../.."

  run_record = {
    version     = 1
    id          = "s-20261215-01"
    kind        = "session"
    started_at  = "2026-12-15T18:00:00Z"
    planned_end = "2026-12-15T23:00:00Z"
    expires_at  = "2026-12-16T02:00:00Z"
    clouds      = ["aws"]
    sites       = ["aws1"]
    instances   = { "aws1-network" = { class = "session", package = "naming-tags", generation = "s-20261215-01" } }
  }
  site  = "aws1"
  stack = "network"
  probes = {
    names = concat(
      [for type in local.order : { type = type, name = local.longest[type] }],
      [for type in local.order : { type = type, name = local.overlong[type] }],
    )
  }
}

output "types" {
  description = "The per-type rules of rules.yaml, and defaults as aws_vpc."
  value       = local.types
}

output "probes" {
  description = "Per type, each probed name with its length and whether the module finds it valid."
  value = { for i, type in local.order : type => {
    longest         = local.longest[type]
    longest_length  = length(local.longest[type])
    longest_valid   = module.naming.probe_results.names[i]
    overlong        = local.overlong[type]
    overlong_length = length(local.overlong[type])
    overlong_valid  = module.naming.probe_results.names[length(local.order) + i]
  } }
}
