# Test helper for tests/sites.tftest.hcl (docs/plans/naming-tags.md 3.16): calls the naming module at every site of
# contracts/sites.yaml with a session record that lists them all, and at every slot-0 site with a create record,
# each time for two generic names. A site added to sites.yaml is covered with no change here.

locals {
  sites = yamldecode(file("${path.module}/../../../../../../contracts/sites.yaml")).sites
  slot0 = sort([for code, s in local.sites : code if s.slot == 0])

  names = {
    vpc          = { type = "generic", component = "vpc" }
    controlplane = { type = "generic", component = "controlplane", tenant = "stream", qualifier = "abcd" }
  }

  session_record = {
    version     = 1
    id          = "s-20261215-01"
    kind        = "session"
    started_at  = "2026-12-15T18:00:00Z"
    planned_end = "2026-12-15T23:00:00Z"
    expires_at  = "2026-12-16T02:00:00Z"
    clouds      = ["aws", "azure", "gcp"]
    sites       = sort(keys(local.sites))
    instances = {
      for code in keys(local.sites) : "${code}-probe" => {
        class = "session", package = "naming-tags", generation = "s-20261215-01"
      }
    }
  }
  create_record = {
    version    = 1
    id         = "r-20261212-01"
    kind       = "create"
    started_at = "2026-12-12T09:00:00Z"
    clouds     = ["aws", "azure", "gcp"]
    instances = {
      for code in local.slot0 : "${code}-probe" => {
        class = "baseline", package = "naming-tags", generation = "r-20261212-01"
      }
    }
  }
}

module "session" {
  source   = "../../.."
  for_each = toset(keys(local.sites))

  run_record = local.session_record
  site       = each.key
  stack      = "probe"
  names      = local.names
}

module "baseline" {
  source   = "../../.."
  for_each = toset(local.slot0)

  run_record = local.create_record
  site       = each.key
  stack      = "probe"
  names      = local.names
}

output "sites" {
  description = "The site codes of contracts/sites.yaml."
  value       = sort(keys(local.sites))
}

output "session" {
  description = "Per site, the session call's names, tag maps and expires."
  value = { for site, m in module.session : site => {
    names    = m.names
    tag_maps = concat(values(m.tags), values(m.tags_by_tenant))
    expires  = m.expires
  } }
}

output "baseline" {
  description = "Per slot-0 site, the create call's names, tag maps and expires."
  value = { for site, m in module.baseline : site => {
    names    = m.names
    tag_maps = concat(values(m.tags), values(m.tags_by_tenant))
    expires  = m.expires
  } }
}
