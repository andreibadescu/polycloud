# The module's errors (docs/plans/naming-tags.md 3.12), each "<input path>: <problem>": the contracts, the inputs,
# the run record (run.tf), each names entry and its composed name (names.tf), and every generated tag map that
# fails the tag-set check (probes.tf). The names output's precondition fails the plan when there is any.

locals {
  input_errors = [for c in [
    { msg = "site: missing", bad = var.site == null },
    {
      msg = "site: ${local.shown.site} is not in contracts/sites.yaml"
      bad = try(var.site != null && !contains(local.site_codes, var.site), false)
    },
    { msg = "stack: missing", bad = var.stack == null },
    {
      msg = "stack: ${local.shown.stack} is not a token"
      bad = try(var.stack != null && length(regexall(local.patterns.token, var.stack)) == 0, var.stack != null)
    },
    {
      msg = "stack: ${local.shown.stack} is longer than ${try(local.limits.stack, "the limit of")} characters"
      bad = try(var.stack != null && length(var.stack) > local.limits.stack, var.stack != null)
    },
    {
      msg = "account_scope: ${var.account_scope} is malformed"
      bad = var.account_scope != "" && !can(regex("^[0-9A-Za-z][-0-9A-Za-z]{0,62}$", var.account_scope))
    },
  ] : c.msg if c.bad]

  inputs_ok = length(concat(local.contract_errors, local.input_errors, local.run_errors)) == 0

  tag_errors = concat(
    [
      for i, p in local.tag_pairs : "${p.set}.${p.key}: ${try(coalesce(tostring(p.value), "(none)"), "(none)")} is not valid"
      if contains(keys(local.generated_tag_maps), p.set) && !local.pair_valid[i]
    ],
    [
      for id, g in local.generated_tag_maps : "${id}: the keys are ${join(", ", sort(keys(g.tags)))}, not ${join(", ", sort(g.keys))}"
      if jsonencode(sort(keys(g.tags))) != jsonencode(sort(g.keys))
    ],
    [
      for id, g in local.generated_tag_maps : "${id}: more than ${try(local.limits.lab_tags, "the limit of")} tags"
      if try(length(keys(g.tags)) > local.limits.lab_tags, true)
    ],
    [
      for id, g in local.generated_tag_maps : "${id}: stack doesn't start with <site>- or k8s-, or session and expires disagree"
      if alltrue(local.pairs_by_set[id]) && !local.set_valid[id]
    ],
  )

  errors = sort(distinct(concat(
    local.contract_errors,
    local.input_errors,
    local.run_errors,
    flatten(values(local.entry_errors)),
    local.name_errors,
    local.tag_errors,
  )))
}
