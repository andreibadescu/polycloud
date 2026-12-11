# contracts/tag-examples.yaml against the module's probes (docs/plans/naming-tags.md 3.14 and 3.16), through
# tests/helpers/tag-examples with the session record S1: every valid entry gives true and every invalid one false,
# in each section, and every valid fallback name decodes to its site and stack.

variables {
  run_record = {
    version     = 1
    id          = "s-20261215-01"
    kind        = "session"
    started_at  = "2026-12-15T18:00:00Z"
    planned_end = "2026-12-15T23:00:00Z"
    expires_at  = "2026-12-16T02:00:00Z"
    clouds      = ["aws", "azure", "gcp"]
    sites       = ["aws1", "az1", "az2", "gcp1", "mac1"]
    instances = {
      "aws1-network"                 = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
      "az1-network"                  = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
      "az1-abcdefghijklmnopqrstuvwx" = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
      "az2-abcdefghijklmnopqrstuv"   = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
      "az2-abcdefghijklmnopqrstuvw"  = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
      "gcp1-network"                 = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
      "mac1-network"                 = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
    }
  }
}

run "tag_examples" {
  command = plan

  module {
    source = "./tests/helpers/tag-examples"
  }

  assert {
    condition = jsonencode(sort(keys(output.sections))) == jsonencode(["descriptions", "fallback_names", "metadata", "names", "tags"]) && alltrue([
      for s, n in output.sections : n.valid > 0 && n.invalid > 0
    ])
    error_message = "The five sections, each with valid and invalid entries: ${jsonencode(output.sections)}."
  }

  assert {
    condition     = alltrue([for s, entries in output.invalid_without_why : length(entries) == 0])
    error_message = "Every invalid entry has a why: ${jsonencode(output.invalid_without_why)}."
  }

  assert {
    condition     = alltrue([for e in output.results.tags : e.valid == e.expected])
    error_message = "tags: ${jsonencode([for e in output.results.tags : e if e.valid != e.expected])}."
  }

  assert {
    condition     = alltrue([for e in output.results.names : e.valid == e.expected])
    error_message = "names: ${jsonencode([for e in output.results.names : e if e.valid != e.expected])}."
  }

  assert {
    condition     = alltrue([for e in output.results.descriptions : e.valid == e.expected])
    error_message = "descriptions: ${jsonencode([for e in output.results.descriptions : e if e.valid != e.expected])}."
  }

  assert {
    condition     = alltrue([for e in output.results.metadata : e.valid == e.expected])
    error_message = "metadata: ${jsonencode([for e in output.results.metadata : e if e.valid != e.expected])}."
  }

  assert {
    condition     = alltrue([for e in output.results.fallback_names : e.valid == e.expected])
    error_message = "fallback_names: ${jsonencode([for e in output.results.fallback_names : e if e.valid != e.expected])}."
  }

  assert {
    condition = alltrue([
      for e in output.fallback_names :
      jsonencode(slice(regex("^pc-([a-z]{2,3}[0-9])-(.+)-([a-z][a-z0-9]{0,9})$", e.name), 0, 2)) == jsonencode([e.site, e.stack])
    ])
    error_message = "Each valid fallback name decodes to its site and stack: ${jsonencode(output.fallback_names)}."
  }
}
