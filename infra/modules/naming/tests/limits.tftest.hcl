# Every type in rules.yaml at its maximum length and one over (docs/plans/naming-tags.md 3.7 and 3.16), through
# tests/helpers/limits, and design 3.3's per-type table as rules.yaml holds it.

run "limits" {
  command = plan

  module {
    source = "./tests/helpers/limits"
  }

  assert {
    condition     = alltrue([for type, p in output.probes : p.longest_length == output.types[type].max && p.overlong_length == output.types[type].max + 1])
    error_message = "Each probe must be exactly the maximum length and one over: ${jsonencode(output.probes)}."
  }

  assert {
    condition     = alltrue([for type, p in output.probes : p.longest_valid])
    error_message = "Every maximum-length name must be valid: ${jsonencode([for type, p in output.probes : p.longest if !p.longest_valid])}."
  }

  assert {
    condition     = alltrue([for type, p in output.probes : !p.overlong_valid])
    error_message = "Every name one character over must be invalid: ${jsonencode([for type, p in output.probes : p.overlong if p.overlong_valid])}."
  }

  assert {
    condition     = length(output.probes) == length(output.types) && contains(keys(output.probes), "aws_vpc")
    error_message = "Every type of rules.yaml and defaults (as aws_vpc) must be probed: ${jsonencode(keys(output.probes))}."
  }

  assert {
    condition = jsonencode({ for type, rule in output.types : type => rule.max if contains([
      "aws_lb", "aws_lb_target_group", "aws_iam_role", "aws_iam_user", "aws_s3_bucket", "azurerm_storage_account",
      "azurerm_key_vault", "azurerm_resource_group", "azurerm_kubernetes_cluster", "azurerm_kubernetes_cluster_node_pool",
      "google_container_cluster", "google_project", "google_service_account",
      ], type) }) == jsonencode({
      aws_lb                               = 32
      aws_lb_target_group                  = 32
      aws_iam_role                         = 64
      aws_iam_user                         = 64
      aws_s3_bucket                        = 63
      azurerm_storage_account              = 24
      azurerm_key_vault                    = 24
      azurerm_resource_group               = 90
      azurerm_kubernetes_cluster           = 63
      azurerm_kubernetes_cluster_node_pool = 12
      google_container_cluster             = 40
      google_project                       = 30
      google_service_account               = 30
    })
    error_message = "The maxima of design 3.3's 13 types: ${jsonencode({ for type, rule in output.types : type => rule.max })}."
  }

  assert {
    condition = alltrue([
      for type, min in {
        aws_s3_bucket = 3, azurerm_storage_account = 3, azurerm_key_vault = 3, google_project = 6, google_service_account = 6
      } : output.types[type].min == min
    ])
    error_message = "The minima of design 3.3: 3 for S3, storage and Key Vault, 6 for projects and service accounts."
  }

  assert {
    condition     = output.types.azurerm_kubernetes_cluster.node_resource_group_max == 80
    error_message = "AKS's node resource group limit is 80."
  }
}
