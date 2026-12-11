# Names (docs/plans/naming-tags.md 3.10): each names entry's type gives its form, limits and whether it is globally
# unique, from rules.yaml; the form gives the name's parts. Globally unique types end with a 4-character suffix from
# the account scope and the instance's generation. A name outside its type's rules fails; nothing is truncated.

locals {
  hyphen_form = "^[a-z][a-z0-9]*(-[a-z0-9]+)*$"
  alnum_form  = "^[a-z][a-z0-9]*$"
  form_patterns = {
    "hyphen"              = local.hyphen_form
    "alnum"               = local.alnum_form
    "resource-group"      = local.hyphen_form
    "node-pool"           = local.alnum_form
    "fallback"            = local.hyphen_form
    "s3-account-regional" = local.hyphen_form
  }
  # Forms whose name holds the component, and forms that need a qualifier. resource-group and fallback take no
  # component, and resource-group no qualifier.
  component_forms = ["hyphen", "alnum", "node-pool", "s3-account-regional"]
  qualifier_forms = ["node-pool", "fallback"]
  region_forms    = ["s3-account-regional"]

  # The site provider a type prefix needs; generic fits any site (plan 3.7).
  type_providers = { aws_ = "aws", azurerm_ = "az", google_ = "gcp" }

  site_provider = try(local.sites[var.site].provider, tostring(null))
  site_region   = try(local.sites[var.site].region, tostring(null))

  # The suffix: four base-36 digits of the first 32 bits of sha256("<account_scope>/<generation>").
  suffix_number = try(parseint(substr(sha256("${var.account_scope}/${local.generation}"), 0, 8), 16), tonumber(null))
  suffix = try(join("", [
    for i in [3, 2, 1, 0] : substr("0123456789abcdefghijklmnopqrstuvwxyz", floor(local.suffix_number / pow(36, i)) % 36, 1)
  ]), tostring(null))

  entries = { for k, e in var.names : k => {
    type      = e.type
    component = e.component
    qualifier = e.qualifier
    tenant    = e.tenant == null ? local.shared_tenant : e.tenant
    provider  = try(tostring(one([for prefix, p in local.type_providers : p if startswith(e.type, prefix)])), tostring(null))
  } }
  entry_rules = { for k, e in local.entries : k => try(local.types[e.type], e.provider == null ? null : local.defaults) }
  entry_info = { for k, e in local.entries : k => {
    known     = local.entry_rules[k] != null
    form      = try(tostring(local.entry_rules[k].form), tostring(null))
    min       = try(tonumber(local.entry_rules[k].min), 1)
    max       = try(tonumber(local.entry_rules[k].max), tonumber(null))
    global    = try(local.entry_rules[k].global == true, false)
    forbidden = try([for f in local.entry_rules[k].forbidden : tostring(f)], [])
    nrg_max   = try(tonumber(local.entry_rules[k].node_resource_group_max), tonumber(null))
  } }
  # Values as error messages show them, never null.
  entry_shown = { for k, e in local.entries : k => { for f, v in {
    type      = e.type
    component = e.component
    qualifier = e.qualifier
    tenant    = e.tenant
    form      = local.entry_info[k].form
    provider  = e.provider
    } : f => try(coalesce(tostring(v), "(none)"), "(none)")
  } }

  # What an entry's fields must be before its name can be composed.
  entry_errors = { for k, e in local.entries : k => [for c in [
    { msg = "the key must match ^[a-z][a-z0-9_]*$", bad = !can(regex("^[a-z][a-z0-9_]*$", k)) },
    {
      msg = "type ${local.entry_shown[k].type} is not in rules.yaml and has no provider prefix"
      bad = !local.entry_info[k].known
    },
    {
      msg = "form ${local.entry_shown[k].form} is unknown"
      bad = try(
        local.entry_info[k].known && !contains(keys(local.form_patterns), local.entry_info[k].form), local.entry_info[k].known
      )
    },
    {
      msg = "type ${local.entry_shown[k].type} needs a site of provider ${local.entry_shown[k].provider}, not ${local.shown.site}"
      bad = try(e.provider != null && e.provider != local.site_provider, false)
    },
    {
      msg = "form ${local.entry_shown[k].form} needs a component"
      bad = try(contains(local.component_forms, local.entry_info[k].form) && e.component == null, false)
    },
    {
      msg = "form ${local.entry_shown[k].form} takes no component"
      bad = try(!contains(local.component_forms, local.entry_info[k].form) && e.component != null, false)
    },
    {
      msg = "component ${local.entry_shown[k].component} is not in rules.yaml"
      bad = try(e.component != null && !contains(local.components, e.component), false)
    },
    {
      msg = "tenant ${local.entry_shown[k].tenant} is not in contracts/tenants.yaml"
      bad = try(!contains(local.tenant_codes, e.tenant), true)
    },
    {
      msg = "qualifier ${local.entry_shown[k].qualifier} is malformed"
      bad = try(e.qualifier != null && length(regexall(local.patterns.qualifier, e.qualifier)) == 0, false)
    },
    {
      msg = "form resource-group takes no qualifier"
      bad = try(local.entry_info[k].form == "resource-group" && e.qualifier != null, false)
    },
    {
      msg = "form ${local.entry_shown[k].form} needs a qualifier"
      bad = try(contains(local.qualifier_forms, local.entry_info[k].form) && e.qualifier == null, false)
    },
    {
      msg = "qualifier ${local.entry_shown[k].qualifier} is not an index, which form node-pool needs"
      bad = try(
        local.entry_info[k].form == "node-pool" && e.qualifier != null && length(regexall(local.patterns.index, e.qualifier)) == 0,
        false
      )
    },
    {
      msg = "qualifier ${local.entry_shown[k].qualifier} is an index, but form fallback needs a purpose"
      bad = try(local.entry_info[k].form == "fallback" && length(regexall(local.patterns.index, e.qualifier)) > 0, false)
    },
    {
      msg = "type ${local.entry_shown[k].type} is globally unique and needs account_scope"
      bad = local.entry_info[k].global && var.account_scope == ""
    },
    {
      msg = "aws_s3_bucket needs account_scope to be the 12-digit AWS account ID"
      bad = e.type == "aws_s3_bucket" && var.account_scope != "" && !can(regex("^[0-9]{12}$", var.account_scope))
    },
    {
      msg = "a google_project component must be one of ${join(", ", local.scopes)}, not ${local.entry_shown[k].component}"
      bad = try(e.type == "google_project" && e.component != null && !contains(local.scopes, e.component), false)
    },
    {
      msg = "site ${local.shown.site} has no region in contracts/sites.yaml"
      bad = try(
        (contains(local.region_forms, local.entry_info[k].form) || local.entry_info[k].nrg_max != null) && local.site_region == null,
        false
      )
    },
  ] : "names.${k}: ${c.msg}" if c.bad] }

  # Names are composed only from valid fields, and globally unique ones only once the suffix is known.
  composable = {
    for k, e in local.entries : k => length(local.entry_errors[k]) == 0 && (!local.entry_info[k].global || local.suffix != null)
  }
  scheme_parts = { for k, e in local.entries : k => compact([
    "pc", var.site, e.tenant == local.shared_tenant ? null : e.tenant, e.component, e.qualifier,
    local.entry_info[k].global ? local.suffix : null,
  ]) if local.composable[k] }
  names = { for k, parts in local.scheme_parts : k => try(
    local.entry_info[k].form == "hyphen" ? join("-", parts) :
    local.entry_info[k].form == "alnum" ? join("", parts) :
    local.entry_info[k].form == "resource-group" ? "pc-${var.site}-${var.stack}" :
    local.entry_info[k].form == "node-pool" ? "${local.entries[k].component}${local.entries[k].qualifier}" :
    local.entry_info[k].form == "fallback" ? "pc-${var.site}-${var.stack}-${local.entries[k].qualifier}" :
    "${join("-", parts)}-${var.account_scope}-${local.site_region}-an",
    null
  ) }

  # An AKS cluster's generated node resource group, MC_<resource group>_<cluster>_<region>.
  node_resource_groups = { for k, n in local.names : k => try("MC_pc-${var.site}-${var.stack}_${n}_${local.site_region}", tostring(null)) }

  # The checks on every composed name (plan 3.10).
  name_errors = flatten([for k, n in local.names : [for c in [
    {
      msg = try(
        "${n} is ${length(n)} characters, outside ${local.entry_info[k].min} to ${local.entry_info[k].max} for ${local.entries[k].type}",
        "${n} is outside the length range of ${local.entries[k].type}"
      )
      bad = try(length(n) < local.entry_info[k].min || length(n) > local.entry_info[k].max, true)
    },
    {
      msg = "${n} doesn't match the ${local.entry_shown[k].form} form"
      bad = try(length(regexall(local.form_patterns[local.entry_info[k].form], n)) == 0, true)
    },
    {
      msg = "${n} isn't an account regional name of ${local.shown.site}: pc-${local.shown.site}-...-<12 digits>-<its region>-an"
      bad = try(local.entry_info[k].form == "s3-account-regional" && !(
        startswith(n, "pc-${var.site}-") && length(regexall("-[0-9]{12}-${local.site_region}-an$", n)) > 0
      ), local.entry_info[k].form == "s3-account-regional")
    },
    {
      msg = try(
        "${n} holds ${join(", ", [for f in local.entry_info[k].forbidden : f if strcontains(n, f)])}, which ${local.entries[k].type} forbids",
        "${n} holds a substring its type forbids"
      )
      bad = try(anytrue([for f in local.entry_info[k].forbidden : strcontains(n, f)]), true)
    },
    {
      msg = try(
        "the node resource group ${local.node_resource_groups[k]} is ${length(local.node_resource_groups[k])} characters, over ${local.entry_info[k].nrg_max}",
        "the node resource group is too long"
      )
      bad = try(
        local.entry_info[k].nrg_max != null && length(local.node_resource_groups[k]) > local.entry_info[k].nrg_max,
        local.entry_info[k].nrg_max != null
      )
    },
  ] : "names.${k}: ${c.msg}" if c.bad] if n != null])
}
