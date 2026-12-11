# Every site of contracts/sites.yaml (docs/plans/naming-tags.md 3.16), through tests/helpers/all-sites: a session
# call at each site and a create call at each slot-0 site, each naming two generic resources, give names and tags
# that meet design sections 3.3 and 3.4.

run "all_sites" {
  command = plan

  module {
    source = "./tests/helpers/all-sites"
  }

  assert {
    condition     = jsonencode(sort(keys(output.session))) == jsonencode(output.sites) && length(output.sites) == 24
    error_message = "Every site of sites.yaml must be covered: ${jsonencode(keys(output.session))}."
  }

  assert {
    condition     = jsonencode(sort(keys(output.baseline))) == jsonencode(["aws0", "az0", "gcp0", "gh0"])
    error_message = "Every slot-0 site gets a create call: ${jsonencode(keys(output.baseline))}."
  }

  assert {
    condition = alltrue(flatten([for calls in [output.session, output.baseline] : [
      for site, c in calls : [
        for n in values(c.names) : can(regex("^[a-z][a-z0-9]*(-[a-z0-9]+)*$", n)) && startswith(n, "pc-${site}-") && length(n) <= 32
      ]
    ]]))
    error_message = "Every name must be of the hyphen form, start with pc-<site>- and fit 32 characters."
  }

  assert {
    condition = alltrue(flatten([for calls in [output.session, output.baseline] : [
      for site, c in calls : length(c.names) == 2 && c.names.vpc == "pc-${site}-vpc" && c.names.controlplane == "pc-${site}-stream-controlplane-abcd"
    ]]))
    error_message = "Each call names vpc and controlplane at its site."
  }

  assert {
    condition = alltrue(flatten([for calls in [output.session, output.baseline] : [
      for site, c in calls : [
        for tags in c.tag_maps : jsonencode(sort(keys(tags))) == jsonencode(["expires", "package", "project", "session", "site", "stack", "tenant"])
      ]
    ]]))
    error_message = "Every tag map has exactly the seven keys."
  }

  assert {
    condition = alltrue(flatten([for calls in [output.session, output.baseline] : [
      for site, c in calls : [
        for tags in c.tag_maps : [
          for v in values(tags) : can(regex("^[a-z]([-a-z0-9]*[a-z0-9])?$", v)) && length(v) <= 63
        ]
      ]
    ]]))
    error_message = "Every tag value matches tag_value and fits 63 characters."
  }

  assert {
    condition = alltrue(flatten([for calls in [output.session, output.baseline] : [
      for site, c in calls : [for tags in c.tag_maps : tags.site == site && tags.stack == "${site}-probe"]
    ]]))
    error_message = "Every tag map carries its site and <site>-probe."
  }

  assert {
    condition = (
      alltrue([for site, c in output.session : c.expires == "utc-20261216-0200"]) &&
      alltrue([for site, c in output.baseline : c.expires == "idle"])
    )
    error_message = "Session calls expire at utc-20261216-0200 and baseline calls at idle."
  }
}
