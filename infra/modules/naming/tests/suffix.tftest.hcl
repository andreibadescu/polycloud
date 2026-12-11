# The suffix of globally unique names (docs/plans/naming-tags.md 3.10 and 3.16): it differs between two sessions,
# between two account scopes and between two generations of a persistent instance, and is stable within one.

variables {
  account_scope = "123456789012"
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

run "session_one" {
  command = plan

  variables {
    site  = "aws1"
    stack = "network"
    names = {
      logs = { type = "aws_s3_bucket", component = "logs" }
    }
  }

  assert {
    condition     = can(regex("^pc-aws1-logs-[0-9a-z]{4}-123456789012-us-east-1-an$", output.names.logs))
    error_message = "Name: ${output.names.logs}."
  }
}

run "session_two" {
  command = plan

  variables {
    site  = "aws1"
    stack = "network"
    names = {
      logs = { type = "aws_s3_bucket", component = "logs" }
    }
    run_record = {
      version     = 1
      id          = "s-20261215-02"
      kind        = "session"
      started_at  = "2026-12-15T18:00:00Z"
      planned_end = "2026-12-15T23:00:00Z"
      expires_at  = "2026-12-16T02:00:00Z"
      clouds      = ["aws", "azure", "gcp"]
      sites       = ["aws1", "az1", "az2", "gcp1", "mac1"]
      instances = {
        "aws1-network"                 = { class = "session", package = "naming-tags", generation = "s-20261215-02" }
        "az1-network"                  = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az1-abcdefghijklmnopqrstuvwx" = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az2-abcdefghijklmnopqrstuv"   = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "az2-abcdefghijklmnopqrstuvw"  = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "gcp1-network"                 = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
        "mac1-network"                 = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
      }
    }
  }

  assert {
    condition     = can(regex("^pc-aws1-logs-[0-9a-z]{4}-123456789012-us-east-1-an$", output.names.logs))
    error_message = "Name: ${output.names.logs}."
  }
  assert {
    condition     = output.names.logs != run.session_one.names.logs
    error_message = "Two sessions must give different suffixes: ${output.names.logs}."
  }
}

run "session_one_again" {
  command = plan

  variables {
    site  = "aws1"
    stack = "network"
    names = {
      logs = { type = "aws_s3_bucket", component = "logs" }
    }
  }

  assert {
    condition     = output.names.logs == run.session_one.names.logs
    error_message = "One session must give one suffix: ${output.names.logs}, ${run.session_one.names.logs}."
  }
}

run "scope_changed" {
  command = plan

  variables {
    site          = "aws1"
    stack         = "network"
    account_scope = "210987654321"
    names = {
      logs = { type = "aws_s3_bucket", component = "logs" }
    }
  }

  assert {
    condition     = can(regex("^pc-aws1-logs-[0-9a-z]{4}-210987654321-us-east-1-an$", output.names.logs))
    error_message = "Name: ${output.names.logs}."
  }
  assert {
    condition = (
      regex("^pc-aws1-logs-([0-9a-z]{4})-[0-9]{12}-us-east-1-an$", output.names.logs)[0] !=
      regex("^pc-aws1-logs-([0-9a-z]{4})-[0-9]{12}-us-east-1-an$", run.session_one.names.logs)[0]
    )
    error_message = "Two account scopes must give different suffixes: ${output.names.logs}, ${run.session_one.names.logs}."
  }
}

run "create_first" {
  command = plan

  variables {
    site  = "gcp0"
    stack = "bootstrap"
    names = {
      persist = { type = "google_project", component = "persist" }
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

  assert {
    condition     = can(regex("^pc-gcp0-persist-[0-9a-z]{4}$", output.names.persist))
    error_message = "Name: ${output.names.persist}."
  }
}

run "create_rebuilt" {
  command = plan

  variables {
    site  = "gcp0"
    stack = "bootstrap"
    names = {
      persist = { type = "google_project", component = "persist" }
    }
    run_record = {
      version    = 1
      id         = "r-20261212-01"
      kind       = "create"
      started_at = "2026-12-12T09:00:00Z"
      clouds     = ["aws", "azure", "gcp"]
      instances = {
        "aws0-bootstrap" = { class = "bootstrap", package = "naming-tags", generation = "r-20261210-01" }
        "gcp0-bootstrap" = { class = "bootstrap", package = "naming-tags", generation = "r-20261212-01" }
        "aws0-account"   = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
        "az0-account"    = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
        "gcp0-account"   = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
      }
    }
  }

  assert {
    condition     = can(regex("^pc-gcp0-persist-[0-9a-z]{4}$", output.names.persist))
    error_message = "Name: ${output.names.persist}."
  }
  assert {
    condition     = output.names.persist != run.create_first.names.persist
    error_message = "A new generation must give a new suffix: ${output.names.persist}."
  }
}

run "create_later_same_generation" {
  command = plan

  variables {
    site  = "gcp0"
    stack = "bootstrap"
    names = {
      persist = { type = "google_project", component = "persist" }
    }
    run_record = {
      version    = 1
      id         = "r-20261214-01"
      kind       = "create"
      started_at = "2026-12-14T09:00:00Z"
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

  assert {
    condition     = output.names.persist == run.create_first.names.persist
    error_message = "A later create run with the same generation must keep the suffix: ${output.names.persist}."
  }
}
