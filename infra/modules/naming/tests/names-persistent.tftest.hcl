# Names of persistent instances (docs/plans/naming-tags.md 3.10 and 3.16), with the create record C1: bootstrap and
# baseline stacks at slot-0 sites, their globally unique names suffixed from the instance's generation.

variables {
  account_scope = "123456789012"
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

run "azure_account" {
  command = plan

  variables {
    site          = "az0"
    stack         = "account"
    account_scope = "00000000-0000-0000-0000-000000000000"
    names = {
      rg      = { type = "azurerm_resource_group" }
      gross   = { type = "azurerm_consumption_budget_subscription", qualifier = "gross" }
      focus   = { type = "azurerm_subscription_cost_management_export", qualifier = "focus" }
      exports = { type = "azurerm_storage_account", component = "exports" }
    }
  }

  assert {
    condition     = output.names.rg == "pc-az0-account"
    error_message = "Resource group: ${output.names.rg}."
  }
  assert {
    condition     = output.names.gross == "pc-az0-account-gross" && output.names.focus == "pc-az0-account-focus"
    error_message = "Budget and export: ${jsonencode(output.names)}."
  }
  assert {
    condition     = can(regex("^pcaz0exports[0-9a-z]{4}$", output.names.exports))
    error_message = "Storage account: ${output.names.exports}."
  }
}

run "gcp_bootstrap" {
  command = plan

  variables {
    site  = "gcp0"
    stack = "bootstrap"
    names = {
      persist = { type = "google_project", component = "persist" }
      lab     = { type = "google_project", component = "lab" }
      cleanup = { type = "google_service_account", component = "cleanup" }
    }
  }

  assert {
    condition     = can(regex("^pc-gcp0-persist-[0-9a-z]{4}$", output.names.persist))
    error_message = "persist: ${output.names.persist}."
  }
  assert {
    condition     = can(regex("^pc-gcp0-lab-[0-9a-z]{4}$", output.names.lab))
    error_message = "lab: ${output.names.lab}."
  }
  assert {
    condition     = trimprefix(output.names.persist, "pc-gcp0-persist-") == trimprefix(output.names.lab, "pc-gcp0-lab-")
    error_message = "Both projects must have the same suffix: ${jsonencode(output.names)}."
  }
  assert {
    condition     = output.names.cleanup == "pc-gcp0-cleanup"
    error_message = "cleanup: ${output.names.cleanup}."
  }
  assert {
    condition     = output.tags.persist.scope == "persist" && output.tags.lab.scope == "lab"
    error_message = "scope labels: ${jsonencode(output.tags)}."
  }
  assert {
    condition     = !contains(keys(output.tags.cleanup), "scope")
    error_message = "A service account has no scope label: ${jsonencode(output.tags.cleanup)}."
  }
}

run "longest_project" {
  command = plan

  variables {
    site  = "gcp0"
    stack = "bootstrap"
    names = {
      persist = { type = "google_project", component = "persist", qualifier = "abcdefghi" }
    }
  }

  assert {
    condition     = can(regex("^pc-gcp0-persist-abcdefghi-[0-9a-z]{4}$", output.names.persist))
    error_message = "Name: ${output.names.persist}."
  }
  assert {
    condition     = length(output.names.persist) == 30
    error_message = "Length: ${length(output.names.persist)}."
  }
}

run "overlong_project" {
  command = plan

  variables {
    site  = "gcp0"
    stack = "bootstrap"
    names = {
      persist = { type = "google_project", component = "persist", qualifier = "abcdefghij" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.persist: pc-gcp0-persist-abcdefghij-aql3 is 31 characters, outside 6 to 30 for google_project"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "forbidden_project" {
  command = plan

  variables {
    site  = "gcp0"
    stack = "bootstrap"
    names = {
      persist = { type = "google_project", component = "persist", qualifier = "ssl" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.persist: pc-gcp0-persist-ssl-aql3 holds ssl, which google_project forbids"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "longest_service_account" {
  command = plan

  variables {
    site  = "gcp0"
    stack = "bootstrap"
    names = {
      sa = { type = "google_service_account", component = "controlplane", tenant = "stream", qualifier = "ab" }
    }
  }

  assert {
    condition     = output.names.sa == "pc-gcp0-stream-controlplane-ab" && length(output.names.sa) == 30
    error_message = "Name: ${output.names.sa}."
  }
}

run "overlong_service_account" {
  command = plan

  variables {
    site  = "gcp0"
    stack = "bootstrap"
    names = {
      sa = { type = "google_service_account", component = "controlplane", tenant = "stream", qualifier = "abc" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.sa: pc-gcp0-stream-controlplane-abc is 31 characters, outside 6 to 30 for google_service_account"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "gcp_account" {
  command = plan

  variables {
    site  = "gcp0"
    stack = "account"
    names = {
      net     = { type = "google_billing_budget", qualifier = "net" }
      billing = { type = "google_bigquery_dataset", component = "billing" }
    }
  }

  assert {
    condition     = output.names.net == "pc-gcp0-account-net" && output.names.billing == "pcgcp0billing"
    error_message = "Names: ${jsonencode(output.names)}."
  }
}

run "aws_owner" {
  command = plan

  variables {
    site  = "aws0"
    stack = "bootstrap"
    names = {
      owner = { type = "aws_iam_user", component = "owner" }
    }
  }

  assert {
    condition     = output.names.owner == "pc-aws0-owner"
    error_message = "Name: ${output.names.owner}."
  }
}

run "custom_role" {
  command = plan

  variables {
    site  = "gcp0"
    stack = "bootstrap"
    names = {
      role = { type = "google_project_iam_custom_role", component = "cleanup" }
    }
  }

  assert {
    condition     = can(regex("^pcgcp0cleanup[0-9a-z]{4}$", output.names.role))
    error_message = "Name: ${output.names.role}."
  }
}
