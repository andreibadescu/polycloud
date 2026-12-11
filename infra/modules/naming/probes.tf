# Probes (docs/plans/naming-tags.md 3.12): values checked without failing, for the contract tests, and the same
# per-pair and tag-set checks applied to every tag map the module generates (checks.tf).

locals {
  # ^polycloud: project=(...) session=(...) ... expires=(...)$, built from rules.yaml (plan 3.7).
  description_pattern = "^${local.description_prefix}${join(" ", [for key in local.tag_keys : "${key}=([a-z0-9-]+)"])}$"

  probe_descriptions = [for d in var.probes.descriptions : try(zipmap(local.tag_keys, regex(local.description_pattern, d)), null)]
  # The seven keys of each metadata object, which must all be present; a value that isn't a string becomes null and
  # fails its key's check.
  probe_metadata = [for m in var.probes.metadata : try({
    for key in local.tag_keys : key => (
      substr(jsonencode(jsondecode(m)[key]), 0, 1) == "\"" ? tostring(jsondecode(m)[key]) : tostring(null)
    )
  }, null)]

  # Every map the tag-set check applies to: the generated maps (only once the inputs are valid, so a bad input gives
  # its own error rather than a cascade), and the decoded descriptions and metadata.
  generated_tag_maps = { for id, g in merge(
    { for t, m in local.tags_by_tenant : "tags_by_tenant.${t}" => { tags = m, keys = local.tag_keys } },
    {
      for k, m in local.entry_tags : "tags.${k}" => {
        tags = m
        keys = concat(
          local.tag_keys,
          local.entries[k].provider == "aws" ? ["Name"] : [],
          local.entries[k].type == "google_project" ? ["scope"] : [],
        )
      }
    },
    { for k, m in local.controller_tags : "controller_tags.${k}" => { tags = m, keys = local.tag_keys } },
  ) : id => g if local.inputs_ok }
  tag_sets = merge(
    { for id, g in local.generated_tag_maps : id => g.tags },
    { for i, m in local.probe_descriptions : "probes.descriptions.${i}" => m if m != null },
    { for i, m in local.probe_metadata : "probes.metadata.${i}" => m if m != null },
  )

  tag_pairs = concat(
    [for i, p in var.probes.tags : { set = "probes.tags.${i}", key = p.key, value = p.value }],
    flatten([for id, m in local.tag_sets : [for key, value in m : { set = id, key = key, value = value }]]),
  )

  # Each pair against its key's rule. Name is the one key outside tag_value: the hyphen form, at most 64 characters,
  # starting with pc-<site>- for a site whose provider is aws. Any other key is false.
  pair_valid = [for p in local.tag_pairs : try(
    p.key == "Name" ? (
      length(p.value) <= 64 && length(regexall(local.hyphen_form, p.value)) > 0 &&
      startswith(p.value, "pc-${split("-", p.value)[1]}-") && local.sites[split("-", p.value)[1]].provider == "aws"
      ) : (
      length(regexall(local.patterns.tag_value, p.value)) > 0 && length(p.value) <= local.limits.tag_value && (
        p.key == "project" ? p.value == "polycloud" :
        p.key == "session" ? (p.value == "persistent" || (
          length(regexall(local.patterns.session_id, p.value)) > 0 && can(formatdate("YYYY", format(
            "%s-%s-%sT00:00:00Z", substr(p.value, 2, 4), substr(p.value, 6, 2), substr(p.value, 8, 2)
          )))
        )) :
        p.key == "site" ? contains(local.site_codes, p.value) :
        p.key == "tenant" ? contains(local.tenant_codes, p.value) :
        p.key == "package" ? length(regexall(local.patterns.token, p.value)) > 0 :
        p.key == "stack" ? (
          length(regexall(local.patterns.token, p.value)) > 0 && length(split("-", p.value)) > 1 &&
          contains(concat(local.site_codes, ["k8s"]), split("-", p.value)[0])
        ) :
        p.key == "expires" ? (p.value == "idle" || (
          length(regexall(local.patterns.expires, p.value)) > 0 && can(formatdate("YYYY", format(
            "%s-%s-%sT%s:%s:00Z", substr(p.value, 4, 4), substr(p.value, 8, 2), substr(p.value, 10, 2),
            substr(p.value, 13, 2), substr(p.value, 15, 2)
          )))
        )) :
        p.key == "scope" ? contains(local.scopes, p.value) :
        false
      )
    ),
    false
  )]
  pairs_by_set = { for i, p in local.tag_pairs : p.set => local.pair_valid[i]... }

  # The tag-set check: every pair valid, stack starting with <site>- or k8s-, and session = persistent exactly when
  # expires = idle.
  set_valid = { for id, m in local.tag_sets : id => try(
    alltrue(local.pairs_by_set[id]) &&
    (startswith(m.stack, "${m.site}-") || startswith(m.stack, "k8s-")) &&
    (m.session == "persistent") == (m.expires == "idle"),
    false
  ) }

  # Names: the type's rule (or defaults), length, form and forbidden substrings; a pc-<known site> start, that site's
  # provider for a prefixed type; the fallback shape; and the account regional ending of the same site's region.
  probe_name_types = [for p in var.probes.names : {
    type     = p.type
    name     = p.name
    provider = try(tostring(one([for prefix, pr in local.type_providers : pr if startswith(p.type, prefix)])), tostring(null))
  }]
  probe_name_rules = [for p in local.probe_name_types : merge(p, {
    rule = try(local.types[p.type], p.provider == null ? null : local.defaults)
  })]
  probe_name_parts = [for p in local.probe_name_rules : merge(p, {
    form      = try(tostring(p.rule.form), tostring(null))
    min       = try(tonumber(p.rule.min), 1)
    max       = try(tonumber(p.rule.max), tonumber(null))
    forbidden = try([for f in p.rule.forbidden : tostring(f)], [])
    site = try(tostring(
      p.rule.form == "node-pool" ? null :
      p.rule.form == "alnum" ? one([for s in local.site_codes : s if startswith(p.name, "pc${s}")]) :
      startswith(p.name, "pc-") ? split("-", p.name)[1] : null
    ), tostring(null))
  })]
  probe_name_valid = [for p in local.probe_name_parts : try(
    length(p.name) >= p.min && length(p.name) <= p.max &&
    length(regexall(local.form_patterns[p.form], p.name)) > 0 &&
    !anytrue([for f in p.forbidden : strcontains(p.name, f)]) &&
    (p.form == "node-pool" ? true : (
      contains(local.site_codes, p.site) &&
      (p.form == "alnum" ? startswith(p.name, "pc${p.site}") : startswith(p.name, "pc-${p.site}-")) &&
      (p.provider == null ? true : local.sites[p.site].provider == p.provider)
    )) &&
    (p.form == "fallback" ? length(regexall("^pc-${p.site}-[a-z][a-z0-9]*(-[a-z0-9]+)*-[a-z][a-z0-9]{0,9}$", p.name)) > 0 : true) &&
    (p.form == "s3-account-regional" ? length(regexall("-[0-9]{12}-${local.sites[p.site].region}-an$", p.name)) > 0 : true),
    false
  )]

  probe_results = {
    tags         = [for i, p in var.probes.tags : try(alltrue(local.pairs_by_set["probes.tags.${i}"]), false)]
    names        = local.probe_name_valid
    descriptions = [for i, m in local.probe_descriptions : try(local.set_valid["probes.descriptions.${i}"], false)]
    metadata     = [for i, m in local.probe_metadata : try(local.set_valid["probes.metadata.${i}"], false)]
  }
}
