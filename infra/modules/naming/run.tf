# The run record (docs/plans/naming-tags.md 3.9): checked against contracts/run.schema.json, then the instance
# <site>-<stack> must be in it, with a class its kind may apply. Session instances take session = id and an expiry
# from expires_at, within the cost policy's margin and cap; bootstrap and baseline instances take persistent, idle
# and the generation the record gives them. The module never compares a time with the clock.

module "run_record_schema" {
  source = "./schema-check"

  schema   = local.run_schema
  document = var.run_record
}

locals {
  # The record's values, each converted to its type (contracts.tf explains why).
  record        = var.run_record
  kind          = try(tostring(local.record.kind), tostring(null))
  run_id        = try(tostring(local.record.id), tostring(null))
  started_at    = try(tostring(local.record.started_at), tostring(null))
  planned_end   = try(tostring(local.record.planned_end), tostring(null))
  expires_at    = try(tostring(local.record.expires_at), tostring(null))
  record_sites  = try([for s in local.record.sites : tostring(s)], [])
  record_clouds = try([for c in local.record.clouds : tostring(c)], [])

  stack_tag  = try("${var.site}-${var.stack}", tostring(null))
  instance   = try(local.record.instances[local.stack_tag], null)
  class      = try(tostring(local.instance.class), tostring(null))
  package    = try(tostring(local.instance.package), tostring(null))
  generation = try(tostring(local.instance.generation), tostring(null))

  # An instance whose class its run's kind may apply: session in a session run, bootstrap or baseline in a create run.
  session_instance    = try(local.kind == "session" && local.class == "session", false)
  persistent_instance = try(local.kind == "create" && contains(["bootstrap", "baseline"], local.class), false)
  site_slot           = try(local.sites[var.site].slot, tonumber(null))
  site_cloud          = try({ aws = "aws", az = "azure", gcp = "gcp" }[local.sites[var.site].provider], tostring(null))

  # Values as error messages show them, never null.
  shown = { for k, v in {
    kind       = local.kind
    class      = local.class
    run_id     = local.run_id
    generation = local.generation
    instance   = local.stack_tag
    site       = var.site
    stack      = var.stack
  } : k => try(coalesce(v, "(none)"), "(none)") }

  # A run ID or session ID as the number YYYYMMDDNN, and its date as an RFC 3339 timestamp.
  generation_number = try(tonumber("${substr(local.generation, 2, 8)}${substr(local.generation, 11, 2)}"), tonumber(null))
  run_id_number     = try(tonumber("${substr(local.run_id, 2, 8)}${substr(local.run_id, 11, 2)}"), tonumber(null))
  generation_valid = try(
    length(regexall(local.patterns.run_id, local.generation)) > 0 && can(formatdate("YYYY", format(
      "%s-%s-%sT00:00:00Z", substr(local.generation, 2, 4), substr(local.generation, 6, 2), substr(local.generation, 8, 2)
    ))), false
  )

  # started_at < planned_end <= expires_at <= min(planned_end + margin, started_at + cap). null where a time is invalid.
  window = {
    planned_end_after_start = try(timecmp(local.planned_end, local.started_at) > 0, tobool(null))
    expires_from_planned    = try(timecmp(local.expires_at, local.planned_end) >= 0, tobool(null))
    within_margin = try(
      timecmp(local.expires_at, timeadd(local.planned_end, "${local.expiry_margin_hours}h")) <= 0, tobool(null)
    )
    within_cap = try(timecmp(local.expires_at, timeadd(local.started_at, "${local.expiry_cap_hours}h")) <= 0, tobool(null))
  }

  session_tag = local.session_instance ? local.run_id : (local.persistent_instance ? "persistent" : tostring(null))
  expires_tag = local.session_instance ? try(formatdate("'utc-'YYYYMMDD'-'hhmm", local.expires_at), tostring(null)) : (
    local.persistent_instance ? "idle" : tostring(null)
  )

  instance_path = "run_record.instances.${local.shown.instance}"
  run_rules = [for c in [
    {
      msg = "${local.instance_path}.class: a session run applies only session instances, not ${local.shown.class}"
      bad = try(local.kind == "session" && !local.session_instance, false)
    },
    {
      msg = "${local.instance_path}.class: a create run applies only bootstrap and baseline instances, not ${local.shown.class}"
      bad = try(local.kind == "create" && !local.persistent_instance, false)
    },
    {
      msg = "${local.instance_path}.class: a ${local.shown.class} instance needs a slot-0 site, not ${local.shown.site}"
      bad = try(local.persistent_instance && local.site_slot != 0, false)
    },
    {
      msg = "run_record.sites: ${local.shown.site} is missing"
      bad = try(local.session_instance && !contains(local.record_sites, var.site), false)
    },
    {
      msg = "run_record.clouds: ${local.site_cloud == null ? "" : local.site_cloud} is missing for ${local.shown.site}"
      bad = try(local.session_instance && local.site_cloud != null && !contains(local.record_clouds, local.site_cloud), false)
    },
    {
      msg = "${local.instance_path}.generation: ${local.shown.generation} is not the run ID ${local.shown.run_id}"
      bad = try(local.session_instance && local.generation != local.run_id, false)
    },
    {
      msg = "run_record: started_at, planned_end and expires_at must be valid times"
      bad = try(local.session_instance && anytrue([for v in values(local.window) : v == null]), false)
    },
    {
      msg = "run_record.planned_end: must be after started_at"
      bad = try(local.session_instance && local.window.planned_end_after_start == false, false)
    },
    {
      msg = "run_record.expires_at: must not be before planned_end"
      bad = try(local.session_instance && local.window.expires_from_planned == false, false)
    },
    {
      msg = "run_record.expires_at: later than planned_end plus expiry_margin_hours (${local.expiry_margin_hours == null ? "" : local.expiry_margin_hours})"
      bad = try(local.session_instance && local.window.within_margin == false, false)
    },
    {
      msg = "run_record.expires_at: later than started_at plus expiry_cap_hours (${local.expiry_cap_hours == null ? "" : local.expiry_cap_hours})"
      bad = try(local.session_instance && local.window.within_cap == false, false)
    },
    {
      msg = "${local.instance_path}.generation: ${local.shown.generation} is not a valid run ID"
      bad = try(local.persistent_instance && !local.generation_valid, false)
    },
    {
      msg = "${local.instance_path}.generation: ${local.shown.generation} is later than the run ID ${local.shown.run_id}"
      bad = try(local.persistent_instance && local.generation_valid && !(local.generation_number <= local.run_id_number), false)
    },
  ] : c.msg if c.bad]

  # destroy and close runs apply nothing, so no stack plans under them.
  run_errors = local.record == null ? ["run_record: missing"] : concat(
    [for e in module.run_record_schema.errors : "run_record ${e}"],
    try(contains(["destroy", "close"], local.kind), false) ? ["run_record.kind: a ${local.shown.kind} run applies nothing"] : (
      local.stack_tag == null ? [] : (local.instance == null ? ["run_record.instances: ${local.stack_tag} is missing"] : local.run_rules)
    ),
  )
}
