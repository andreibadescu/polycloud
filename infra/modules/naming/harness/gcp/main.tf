# The Google Cloud harness (docs/plans/naming-tags.md 3.15): resources that take the naming module's names, labels and
# descriptions, run only by tests/mocked.tftest.hcl with a mocked provider, so the pinned provider's own validation
# checks them. The provider has no account pin: the harness names only the documentation billing account. It adds no
# goog- attribution label (plan 3.11).

provider "google" {
  add_terraform_attribution_label = false
}

locals {
  billing_account = "012345-567890-ABCDEF"

  # A create record and a session record in the forms of contracts/examples/runs/create.yaml and session.yaml.
  create_record = {
    version    = 1
    id         = "r-20261212-01"
    kind       = "create"
    started_at = "2026-12-12T09:00:00Z"
    clouds     = ["gcp"]
    instances = {
      "gcp0-bootstrap" = { class = "bootstrap", package = "naming-tags", generation = "r-20261210-01" }
      "gcp0-account"   = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
    }
  }
  session_record = {
    version     = 1
    id          = "s-20261215-01"
    kind        = "session"
    started_at  = "2026-12-15T18:00:00Z"
    planned_end = "2026-12-15T23:00:00Z"
    expires_at  = "2026-12-16T02:00:00Z"
    clouds      = ["gcp"]
    sites       = ["gcp0", "gcp1"]
    instances = {
      "gcp0-network" = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
      "gcp1-storage" = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
    }
  }
}

module "bootstrap" {
  source = "../.."

  run_record    = local.create_record
  site          = "gcp0"
  stack         = "bootstrap"
  account_scope = local.billing_account
  names = {
    persist = { type = "google_project", component = "persist" }
    lab     = { type = "google_project", component = "lab" }
  }
}

module "account" {
  source = "../.."

  run_record    = local.create_record
  site          = "gcp0"
  stack         = "account"
  account_scope = local.billing_account
  names = {
    net     = { type = "google_billing_budget", qualifier = "net" }
    billing = { type = "google_bigquery_dataset", component = "billing" }
  }
}

module "network" {
  source = "../.."

  run_record    = local.session_record
  site          = "gcp0"
  stack         = "network"
  account_scope = local.billing_account
  names = {
    vpc = { type = "google_compute_network", component = "vpc" }
  }
}

module "storage" {
  source = "../.."

  run_record    = local.session_record
  site          = "gcp1"
  stack         = "storage"
  account_scope = local.billing_account
  names = {
    logs = { type = "google_storage_bucket", component = "logs" }
  }
}

resource "google_project" "persist" {
  name                = module.bootstrap.names.persist
  project_id          = module.bootstrap.names.persist
  billing_account     = local.billing_account
  auto_create_network = false
  deletion_policy     = "DELETE"
  labels              = module.bootstrap.tags.persist
}

# Budgets have no labels: the pc- display name carries the site and the stack.
resource "google_billing_budget" "net" {
  billing_account = local.billing_account
  display_name    = module.account.names.net

  amount {
    specified_amount {
      currency_code = "USD"
      units         = "35"
    }
  }
}

resource "google_bigquery_dataset" "billing" {
  dataset_id = module.account.names.billing
  project    = module.bootstrap.names.persist
  location   = "US"
  labels     = module.account.tags.billing
}

# Networks have no labels: the description carries the seven pairs.
resource "google_compute_network" "vpc" {
  name                    = module.network.names.vpc
  project                 = module.bootstrap.names.lab
  auto_create_subnetworks = false
  description             = module.network.description_by_tenant.platform
}

resource "google_storage_bucket" "logs" {
  name     = module.storage.names.logs
  project  = module.bootstrap.names.lab
  location = "US"
  labels   = module.storage.tags.logs
}
