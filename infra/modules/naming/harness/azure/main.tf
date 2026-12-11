# The Azure harness (docs/plans/naming-tags.md 3.15): resources that take the naming module's names, tags and
# fallbacks (descriptions, metadata and pc- names), run only by tests/mocked.tftest.hcl with a mocked provider, so
# the pinned provider's own validation checks them. The provider pins an explicit documentation tenant and
# subscription.

provider "azurerm" {
  features {}
  tenant_id       = "11111111-1111-1111-1111-111111111111"
  subscription_id = "00000000-0000-0000-0000-000000000000"
}

locals {
  subscription = "/subscriptions/00000000-0000-0000-0000-000000000000"

  # A create record in the form of contracts/examples/runs/create.yaml.
  create_record = {
    version    = 1
    id         = "r-20261212-01"
    kind       = "create"
    started_at = "2026-12-12T09:00:00Z"
    clouds     = ["azure"]
    instances = {
      "az0-account" = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
    }
  }
}

module "naming" {
  source = "../.."

  run_record    = local.create_record
  site          = "az0"
  stack         = "account"
  account_scope = "00000000-0000-0000-0000-000000000000"
  names = {
    rg      = { type = "azurerm_resource_group" }
    exports = { type = "azurerm_storage_account", component = "exports" }
    cleanup = { type = "azurerm_role_definition", component = "cleanup" }
    policy  = { type = "azurerm_subscription_policy_assignment", component = "tags" }
    gross   = { type = "azurerm_consumption_budget_subscription", qualifier = "gross" }
    focus   = { type = "azurerm_subscription_cost_management_export", qualifier = "focus" }
  }
}

resource "azurerm_resource_group" "account" {
  name     = module.naming.names.rg
  location = "eastus2"
  tags     = module.naming.tags.rg
}

resource "azurerm_storage_account" "exports" {
  name                     = module.naming.names.exports
  resource_group_name      = module.naming.names.rg
  location                 = "eastus2"
  account_tier             = "Standard"
  account_replication_type = "LRS"
  tags                     = module.naming.tags.exports
}

# Role definitions and role assignments have no tags: the description carries the seven pairs.
resource "azurerm_role_definition" "cleanup" {
  name              = module.naming.names.cleanup
  scope             = local.subscription
  assignable_scopes = [local.subscription]
  description       = module.naming.description_by_tenant.platform

  permissions {
    actions = ["Microsoft.Resources/subscriptions/resourceGroups/read"]
  }
}

resource "azurerm_role_assignment" "cleanup" {
  scope              = local.subscription
  role_definition_id = "${local.subscription}/providers/Microsoft.Authorization/roleDefinitions/11111111-1111-1111-1111-111111111111"
  principal_id       = "33333333-3333-3333-3333-333333333333"
  description        = module.naming.description_by_tenant.platform
}

# Policy assignments have no tags: the metadata carries the seven pairs.
resource "azurerm_subscription_policy_assignment" "tags" {
  name                 = module.naming.names.policy
  subscription_id      = local.subscription
  policy_definition_id = "/providers/Microsoft.Authorization/policyDefinitions/00000000-0000-0000-0000-000000000000"
  metadata             = module.naming.metadata_by_tenant.platform
}

# Budgets and exports have no tags: the pc- name carries the site and the stack. The contact is a documentation
# address.
resource "azurerm_consumption_budget_subscription" "gross" {
  name            = module.naming.names.gross
  subscription_id = local.subscription
  amount          = 25
  time_grain      = "Monthly"

  time_period {
    start_date = "2026-12-01T00:00:00Z"
  }

  notification {
    enabled        = true
    threshold      = 25
    operator       = "GreaterThan"
    threshold_type = "Actual"
    contact_emails = ["owner@example.com"]
  }
}

resource "azurerm_subscription_cost_management_export" "focus" {
  name                         = module.naming.names.focus
  subscription_id              = local.subscription
  recurrence_type              = "Daily"
  recurrence_period_start_date = "2030-01-01T00:00:00Z"
  recurrence_period_end_date   = "2031-01-01T00:00:00Z"

  export_data_storage_location {
    container_id     = "${local.subscription}/resourceGroups/${module.naming.names.rg}/providers/Microsoft.Storage/storageAccounts/${module.naming.names.exports}/blobServices/default/containers/exports"
    root_folder_path = "focus"
  }

  export_data_options {
    type       = "ActualCost"
    time_frame = "MonthToDate"
  }
}
