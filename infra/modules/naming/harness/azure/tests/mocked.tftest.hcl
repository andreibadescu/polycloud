# The Azure harness with a mocked provider (docs/plans/naming-tags.md 3.15 and 3.16): tags and names from the naming
# module, descriptions and metadata that decode to the platform tenant's tags, and budget and export names that
# decode to az0 and account, all accepted by the pinned provider's validation.

mock_provider "azurerm" {}

run "mocked" {
  command = apply

  assert {
    condition = (
      jsonencode(azurerm_resource_group.account.tags) == jsonencode(module.naming.tags.rg) &&
      jsonencode(azurerm_storage_account.exports.tags) == jsonencode(module.naming.tags.exports) &&
      jsonencode(sort(keys(azurerm_resource_group.account.tags))) == jsonencode(["expires", "package", "project", "session", "site", "stack", "tenant"]) &&
      jsonencode(sort(keys(azurerm_storage_account.exports.tags))) == jsonencode(["expires", "package", "project", "session", "site", "stack", "tenant"])
    )
    error_message = "The resource group's and storage account's tags are the module's seven: ${jsonencode(module.naming.tags)}."
  }

  assert {
    condition = (
      azurerm_resource_group.account.name == module.naming.names.rg && azurerm_resource_group.account.name == "pc-az0-account" &&
      azurerm_storage_account.exports.name == module.naming.names.exports
    )
    error_message = "The resource group's and storage account's names are the module's: ${jsonencode(module.naming.names)}."
  }

  assert {
    condition     = can(regex("^pcaz0exports[0-9a-z]{4}$", azurerm_storage_account.exports.name))
    error_message = "The storage account's name, with the subscription as account_scope: ${azurerm_storage_account.exports.name}."
  }

  assert {
    condition = alltrue([
      for d in [azurerm_role_definition.cleanup.description, azurerm_role_assignment.cleanup.description] : jsonencode({
        for pair in split(" ", trimprefix(d, "polycloud: ")) : split("=", pair)[0] => split("=", pair)[1]
      }) == jsonencode(module.naming.tags_by_tenant.platform)
    ])
    error_message = "The role definition's and role assignment's descriptions decode to the platform tags: ${azurerm_role_definition.cleanup.description}."
  }

  assert {
    condition     = jsonencode(jsondecode(azurerm_subscription_policy_assignment.tags.metadata)) == jsonencode(module.naming.tags_by_tenant.platform)
    error_message = "The policy assignment's metadata decodes to the platform tags: ${azurerm_subscription_policy_assignment.tags.metadata}."
  }

  assert {
    condition = alltrue([
      for n in [azurerm_consumption_budget_subscription.gross.name, azurerm_subscription_cost_management_export.focus.name] :
      jsonencode(slice(regex("^pc-([a-z]{2,3}[0-9])-(.+)-([a-z][a-z0-9]{0,9})$", n), 0, 2)) == jsonencode(["az0", "account"])
    ])
    error_message = "The budget and export names decode to az0 and account: ${azurerm_consumption_budget_subscription.gross.name}, ${azurerm_subscription_cost_management_export.focus.name}."
  }
}
