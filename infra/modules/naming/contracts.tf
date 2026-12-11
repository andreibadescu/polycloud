# The contracts the module reads (docs/plans/naming-tags.md 3.7 and 3.13): rules.yaml next to the module, and
# contracts/sites.yaml, tenants.yaml, cost-policy.yaml and run.schema.json. A file that can't be read or lacks a
# section the module needs is an entry in errors.
#
# Every value read from a contract or the run record is converted to its type, with a typed fallback, before any
# function sees it: a function given a null of no type returns an unknown value instead of failing, and an unknown
# error list would defer the names precondition past the plan.

locals {
  contracts_dir = "${path.module}/../../../contracts"

  rules       = try(yamldecode(file("${path.module}/rules.yaml")), null)
  sites_file  = try(yamldecode(file("${local.contracts_dir}/sites.yaml")), null)
  tenants     = try(yamldecode(file("${local.contracts_dir}/tenants.yaml")), null)
  cost_policy = try(yamldecode(file("${local.contracts_dir}/cost-policy.yaml")), null)
  run_schema  = try(jsondecode(file("${local.contracts_dir}/run.schema.json")), null)

  # From sites.yaml, only each site's provider, slot and region (plan section 2).
  sites = try({ for code, s in local.sites_file.sites : code => {
    provider = tostring(s.provider)
    slot     = tonumber(s.slot)
    region   = try(tostring(s.region), tostring(null))
  } }, {})
  site_codes = sort(keys(local.sites))

  tenant_codes  = try(sort(keys(local.tenants.tenants)), [])
  shared_tenant = try(tostring(local.tenants.shared), tostring(null))

  patterns           = try({ for k, v in local.rules.patterns : k => tostring(v) }, {})
  tag_keys           = try([for k in local.rules.tag_keys : tostring(k)], [])
  description_prefix = try(tostring(local.rules.description_prefix), "")
  scopes             = try([for s in local.rules.scopes : tostring(s)], [])
  limits             = try({ for k, v in local.rules.limits : k => tonumber(v) }, {})
  components         = try([for c in local.rules.components : tostring(c)], [])
  types              = try(local.rules.types, {})
  defaults           = try(local.rules.defaults, null)

  expiry_margin_hours = try(tonumber(local.cost_policy.session.expiry_margin_hours), tonumber(null))
  expiry_cap_hours    = try(tonumber(local.cost_policy.session.expiry_cap_hours), tonumber(null))

  contract_errors = [for c in [
    {
      msg = "contracts: infra/modules/naming/rules.yaml lacks a section the module needs"
      bad = !can([
        local.rules.patterns.tag_value, local.rules.patterns.session_id, local.rules.patterns.run_id,
        local.rules.patterns.expires, local.rules.patterns.token, local.rules.patterns.component,
        local.rules.patterns.qualifier, local.rules.patterns.index, local.rules.patterns.suffix,
        local.rules.tag_keys[6], local.rules.description_prefix, local.rules.scopes[1], local.rules.limits.tag_value,
        local.rules.limits.stack, local.rules.limits.lab_tags, local.rules.components[0], local.rules.types.generic,
        local.rules.defaults.form,
      ])
    },
    { msg = "contracts: contracts/sites.yaml lacks its sites", bad = length(local.sites) == 0 },
    {
      msg = "contracts: contracts/tenants.yaml lacks its tenants or its shared tenant"
      bad = !try(contains(local.tenant_codes, local.shared_tenant), false)
    },
    {
      msg = "contracts: contracts/cost-policy.yaml lacks session.expiry_margin_hours or session.expiry_cap_hours"
      bad = !can(local.expiry_margin_hours + local.expiry_cap_hours)
    },
    { msg = "contracts: contracts/run.schema.json can't be read", bad = local.run_schema == null },
  ] : c.msg if c.bad]
}
