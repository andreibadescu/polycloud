# Missing and malformed inputs (docs/plans/naming-tags.md 3.8, 3.9, 3.12 and 3.16): each run has exactly one defect
# and fails the plan through the names output's precondition, and its errors name that defect. Runs use the session
# record S1 at aws1, with an AWS account ID as the account scope, unless they change them.

variables {
  account_scope = "123456789012"
  site          = "aws1"
  stack         = "network"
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

run "run_record_null" {
  command = plan

  variables {
    run_record = null
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record: missing"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "site_null" {
  command = plan

  variables {
    site = null
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["site: missing"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "stack_null" {
  command = plan

  variables {
    stack = null
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["stack: missing"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "unknown_site" {
  command = plan

  variables {
    site = "aws9"
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record.instances: aws9-network is missing", "site: aws9 is not in contracts/sites.yaml"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "stack_not_a_token" {
  command = plan

  variables {
    stack = "Network"
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record.instances: aws1-Network is missing", "stack: Network is not a token"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "stack_too_long" {
  command = plan

  variables {
    stack = "abcdefghijklmnopqrstuvwxy"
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
        "aws1-network"                   = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az1-network"                    = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az1-abcdefghijklmnopqrstuvwx"   = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az2-abcdefghijklmnopqrstuv"     = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az2-abcdefghijklmnopqrstuvw"    = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "gcp1-network"                   = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "mac1-network"                   = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "aws1-abcdefghijklmnopqrstuvwxy" = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
      }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["stack: abcdefghijklmnopqrstuvwxy is longer than 24 characters"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "no_expires_at" {
  command = plan

  variables {
    run_record = {
      version     = 1
      id          = "s-20261215-01"
      kind        = "session"
      started_at  = "2026-12-15T18:00:00Z"
      planned_end = "2026-12-15T23:00:00Z"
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

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record (root) required expires_at", "run_record: started_at, planned_end and expires_at must be valid times"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "expires_at_not_a_time" {
  command = plan

  variables {
    run_record = {
      version     = 1
      id          = "s-20261215-01"
      kind        = "session"
      started_at  = "2026-12-15T18:00:00Z"
      planned_end = "2026-12-15T23:00:00Z"
      expires_at  = "2026-12-16 02:00"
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

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record /expires_at pattern", "run_record: started_at, planned_end and expires_at must be valid times"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "expires_before_start" {
  command = plan

  variables {
    run_record = {
      version     = 1
      id          = "s-20261215-01"
      kind        = "session"
      started_at  = "2026-12-15T18:00:00Z"
      planned_end = "2026-12-15T23:00:00Z"
      expires_at  = "2026-12-15T17:00:00Z"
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

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record.expires_at: must not be before planned_end"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "over_the_cap" {
  command = plan

  variables {
    run_record = {
      version     = 1
      id          = "s-20261215-01"
      kind        = "session"
      started_at  = "2026-12-15T18:00:00Z"
      planned_end = "2026-12-16T05:00:00Z"
      expires_at  = "2026-12-16T06:01:00Z"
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

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record.expires_at: later than started_at plus expiry_cap_hours (12)"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "over_the_margin" {
  command = plan

  variables {
    run_record = {
      version     = 1
      id          = "s-20261215-01"
      kind        = "session"
      started_at  = "2026-12-15T18:00:00Z"
      planned_end = "2026-12-15T23:00:00Z"
      expires_at  = "2026-12-16T02:01:00Z"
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

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record.expires_at: later than planned_end plus expiry_margin_hours (3)"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "planned_end_before_start" {
  command = plan

  variables {
    run_record = {
      version     = 1
      id          = "s-20261215-01"
      kind        = "session"
      started_at  = "2026-12-15T18:00:00Z"
      planned_end = "2026-12-15T17:00:00Z"
      expires_at  = "2026-12-15T19:00:00Z"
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

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record.planned_end: must be after started_at"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "planned_end_after_cap" {
  command = plan

  variables {
    run_record = {
      version     = 1
      id          = "s-20261215-01"
      kind        = "session"
      started_at  = "2026-12-15T18:00:00Z"
      planned_end = "2026-12-16T07:00:00Z"
      expires_at  = "2026-12-16T06:00:00Z"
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

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record.expires_at: must not be before planned_end"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "instance_missing" {
  command = plan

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
        "az1-network"                  = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az1-abcdefghijklmnopqrstuvwx" = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az2-abcdefghijklmnopqrstuv"   = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az2-abcdefghijklmnopqrstuvw"  = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "gcp1-network"                 = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "mac1-network"                 = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
      }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record.instances: aws1-network is missing"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "site_not_in_sites" {
  command = plan

  variables {
    run_record = {
      version     = 1
      id          = "s-20261215-01"
      kind        = "session"
      started_at  = "2026-12-15T18:00:00Z"
      planned_end = "2026-12-15T23:00:00Z"
      expires_at  = "2026-12-16T02:00:00Z"
      clouds      = ["aws", "azure", "gcp"]
      sites       = ["az1", "az2", "gcp1", "mac1"]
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

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record.sites: aws1 is missing"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "clouds_without_aws" {
  command = plan

  variables {
    run_record = {
      version     = 1
      id          = "s-20261215-01"
      kind        = "session"
      started_at  = "2026-12-15T18:00:00Z"
      planned_end = "2026-12-15T23:00:00Z"
      expires_at  = "2026-12-16T02:00:00Z"
      clouds      = ["azure", "gcp"]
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

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record.clouds: aws is missing for aws1"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "kind_destroy" {
  command = plan

  variables {
    run_record = {
      version    = 1
      id         = "r-20261220-01"
      kind       = "destroy"
      started_at = "2026-12-20T08:00:00Z"
      ended_at   = "2026-12-20T08:31:12Z"
      clouds     = ["aws", "azure", "gcp"]
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record.kind: a destroy run applies nothing"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "kind_close" {
  command = plan

  variables {
    run_record = {
      version    = 1
      id         = "r-20261216-01"
      kind       = "close"
      started_at = "2026-12-16T10:00:00Z"
      clouds     = ["aws", "gcp"]
      closes     = "s-20261215-01"
      checks     = { export-check = "passed" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record.kind: a close run applies nothing"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "create_with_session_instance" {
  command = plan

  variables {
    site  = "aws0"
    stack = "account"
    run_record = {
      version    = 1
      id         = "r-20261212-01"
      kind       = "create"
      started_at = "2026-12-12T09:00:00Z"
      clouds     = ["aws", "azure", "gcp"]
      instances = {
        "aws0-bootstrap" = { class = "bootstrap", package = "naming-tags", generation = "r-20261210-01" }
        "gcp0-bootstrap" = { class = "bootstrap", package = "naming-tags", generation = "r-20261210-01" }
        "aws0-account"   = { class = "session", package = "naming-tags", generation = "r-20261212-01" }
        "az0-account"    = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
        "gcp0-account"   = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
      }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record /instances/aws0-account/class enum", "run_record.instances.aws0-account.class: a create run applies only bootstrap and baseline instances, not session"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "session_with_baseline_instance" {
  command = plan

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
        "aws1-network"                 = { class = "baseline", package = "naming-tags", generation = "s-20261215-01" }
        "az1-network"                  = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az1-abcdefghijklmnopqrstuvwx" = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az2-abcdefghijklmnopqrstuv"   = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az2-abcdefghijklmnopqrstuvw"  = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "gcp1-network"                 = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "mac1-network"                 = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
      }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record /instances/aws1-network/class const", "run_record.instances.aws1-network.class: a session run applies only session instances, not baseline"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "session_generation_not_run_id" {
  command = plan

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
        "aws1-network"                 = { class = "session", package = "naming-tags", generation = "s-20261214-01" }
        "az1-network"                  = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az1-abcdefghijklmnopqrstuvwx" = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az2-abcdefghijklmnopqrstuv"   = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az2-abcdefghijklmnopqrstuvw"  = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "gcp1-network"                 = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "mac1-network"                 = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
      }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record.instances.aws1-network.generation: s-20261214-01 is not the run ID s-20261215-01"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "persistent_generation_later" {
  command = plan

  variables {
    site  = "aws0"
    stack = "account"
    run_record = {
      version    = 1
      id         = "r-20261212-01"
      kind       = "create"
      started_at = "2026-12-12T09:00:00Z"
      clouds     = ["aws", "azure", "gcp"]
      instances = {
        "aws0-bootstrap" = { class = "bootstrap", package = "naming-tags", generation = "r-20261210-01" }
        "gcp0-bootstrap" = { class = "bootstrap", package = "naming-tags", generation = "r-20261210-01" }
        "aws0-account"   = { class = "baseline", package = "naming-tags", generation = "r-20261213-01" }
        "az0-account"    = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
        "gcp0-account"   = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
      }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record.instances.aws0-account.generation: r-20261213-01 is later than the run ID r-20261212-01"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "baseline_at_region_site" {
  command = plan

  variables {
    run_record = {
      version    = 1
      id         = "r-20261212-01"
      kind       = "create"
      started_at = "2026-12-12T09:00:00Z"
      clouds     = ["aws", "azure", "gcp"]
      instances = {
        "aws0-bootstrap" = { class = "bootstrap", package = "naming-tags", generation = "r-20261210-01" }
        "gcp0-bootstrap" = { class = "bootstrap", package = "naming-tags", generation = "r-20261210-01" }
        "aws0-account"   = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
        "az0-account"    = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
        "gcp0-account"   = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
        "aws1-network"   = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
      }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["run_record.instances.aws1-network.class: a baseline instance needs a slot-0 site, not aws1"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "unknown_tenant" {
  command = plan

  variables {
    names = {
      vpc = { type = "aws_vpc", component = "vpc", tenant = "retail" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.vpc: tenant retail is not in contracts/tenants.yaml"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "unknown_component" {
  command = plan

  variables {
    names = {
      bucket = { type = "aws_s3_bucket", component = "logx" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.bucket: component logx is not in rules.yaml"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "malformed_qualifier" {
  command = plan

  variables {
    names = {
      nat = { type = "aws_nat_gateway", component = "nat", qualifier = "Z1" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.nat: qualifier Z1 is malformed"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "s3_at_gcp_site" {
  command = plan

  variables {
    site = "gcp1"
    names = {
      logs = { type = "aws_s3_bucket", component = "logs" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.logs: type aws_s3_bucket needs a site of provider aws, not gcp1"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "global_without_scope" {
  command = plan

  variables {
    site          = "az1"
    account_scope = ""
    names = {
      kv = { type = "azurerm_key_vault", component = "kv" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.kv: type azurerm_key_vault is globally unique and needs account_scope"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "malformed_scope" {
  command = plan

  variables {
    account_scope = "bad scope"
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["account_scope: bad scope is malformed"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "s3_scope_not_an_account" {
  command = plan

  variables {
    account_scope = "00000000-0000-0000-0000-000000000000"
    names = {
      logs = { type = "aws_s3_bucket", component = "logs" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.logs: aws_s3_bucket needs account_scope to be the 12-digit AWS account ID"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "project_not_a_scope" {
  command = plan

  variables {
    site  = "gcp0"
    stack = "bootstrap"
    names = {
      logs = { type = "google_project", component = "logs" }
    }
    run_record = {
      version    = 1
      id         = "r-20261212-01"
      kind       = "create"
      started_at = "2026-12-12T09:00:00Z"
      clouds     = ["aws", "azure", "gcp"]
      instances = {
        "aws0-bootstrap" = { class = "bootstrap", package = "naming-tags", generation = "r-20261210-01" }
        "gcp0-bootstrap" = { class = "bootstrap", package = "naming-tags", generation = "r-20261210-01" }
        "aws0-account"   = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
        "az0-account"    = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
        "gcp0-account"   = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
      }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.logs: a google_project component must be one of persist, lab, not logs"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "node_pool_without_index" {
  command = plan

  variables {
    site = "az1"
    names = {
      pool = { type = "azurerm_kubernetes_cluster_node_pool", component = "system" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.pool: form node-pool needs a qualifier"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "fallback_without_qualifier" {
  command = plan

  variables {
    site = "az1"
    names = {
      budget = { type = "azurerm_consumption_budget_subscription" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.budget: form fallback needs a qualifier"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "resource_group_with_component" {
  command = plan

  variables {
    site = "az1"
    names = {
      rg = { type = "azurerm_resource_group", component = "vnet" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.rg: form resource-group takes no component"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}
