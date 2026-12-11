# Names in every form at their longest, and one character over (docs/plans/naming-tags.md 3.10 and 3.16), with the
# session record S1 and an AWS account ID as the account scope. Over-long names fail; nothing is truncated.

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

run "scheme" {
  command = plan

  variables {
    site  = "aws1"
    stack = "network"
    names = {
      vpc     = { type = "aws_vpc", component = "vpc" }
      nat     = { type = "aws_nat_gateway", component = "nat", qualifier = "z2" }
      ingress = { type = "aws_lb", component = "ingress", qualifier = "01" }
      logs    = { type = "aws_s3_bucket", component = "logs", tenant = "shop" }
    }
  }

  assert {
    condition     = output.names.vpc == "pc-aws1-vpc" && output.names.nat == "pc-aws1-nat-z2"
    error_message = "vpc and nat: ${jsonencode(output.names)}."
  }
  assert {
    condition     = output.names.ingress == "pc-aws1-ingress-01"
    error_message = "ingress: ${output.names.ingress}."
  }
  assert {
    condition     = can(regex("^pc-aws1-shop-logs-[0-9a-z]{4}-123456789012-us-east-1-an$", output.names.logs))
    error_message = "logs: ${output.names.logs}."
  }
  assert {
    condition     = output.tags.logs.tenant == "shop" && output.tags.vpc.tenant == "platform"
    error_message = "tenants: ${jsonencode(output.tags)}."
  }
  assert {
    condition     = output.tags.vpc.Name == "pc-aws1-vpc" && output.tags.nat.Name == "pc-aws1-nat-z2"
    error_message = "Name tags: ${jsonencode(output.tags)}."
  }
}

run "longest_aws_lb" {
  command = plan

  variables {
    site  = "aws1"
    stack = "network"
    names = {
      lb = { type = "aws_lb", component = "controlplane", tenant = "stream", qualifier = "abcd" }
      tg = { type = "aws_lb_target_group", component = "controlplane", tenant = "stream", qualifier = "abcd" }
    }
  }

  assert {
    condition     = output.names.lb == "pc-aws1-stream-controlplane-abcd" && output.names.tg == output.names.lb
    error_message = "Names: ${jsonencode(output.names)}."
  }
  assert {
    condition     = length(output.names.lb) == 32
    error_message = "Length: ${length(output.names.lb)}."
  }
}

run "overlong_aws_lb" {
  command = plan

  variables {
    site  = "aws1"
    stack = "network"
    names = {
      lb = { type = "aws_lb", component = "controlplane", tenant = "stream", qualifier = "abcde" }
      tg = { type = "aws_lb_target_group", component = "controlplane", tenant = "stream", qualifier = "abcde" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.lb: pc-aws1-stream-controlplane-abcde is 33 characters, outside 1 to 32 for aws_lb", "names.tg: pc-aws1-stream-controlplane-abcde is 33 characters, outside 1 to 32 for aws_lb_target_group"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "longest_iam" {
  command = plan

  variables {
    site  = "aws1"
    stack = "network"
    names = {
      role = { type = "aws_iam_role", component = "controlplane", tenant = "stream", qualifier = "abcdefghij" }
      user = { type = "aws_iam_user", component = "controlplane", tenant = "stream", qualifier = "abcdefghij" }
    }
  }

  assert {
    condition     = output.names.role == "pc-aws1-stream-controlplane-abcdefghij" && output.names.user == output.names.role
    error_message = "Names: ${jsonencode(output.names)}."
  }
  assert {
    condition     = length(output.names.role) == 38
    error_message = "Length: ${length(output.names.role)}."
  }
}

run "longest_s3" {
  command = plan

  variables {
    site  = "aws1"
    stack = "network"
    names = {
      bucket = { type = "aws_s3_bucket", component = "controlplane", tenant = "stream", qualifier = "abcd" }
    }
  }

  assert {
    condition     = can(regex("^pc-aws1-stream-controlplane-abcd-[0-9a-z]{4}-123456789012-us-east-1-an$", output.names.bucket))
    error_message = "Name: ${output.names.bucket}."
  }
  assert {
    condition     = length(output.names.bucket) == 63
    error_message = "Length: ${length(output.names.bucket)}."
  }
}

run "overlong_s3" {
  command = plan

  variables {
    site  = "aws1"
    stack = "network"
    names = {
      bucket = { type = "aws_s3_bucket", component = "controlplane", tenant = "stream", qualifier = "abcde" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.bucket: pc-aws1-stream-controlplane-abcde-60wu-123456789012-us-east-1-an is 64 characters, outside 3 to 63 for aws_s3_bucket"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "longest_storage" {
  command = plan

  variables {
    site  = "az1"
    stack = "network"
    names = {
      exports = { type = "azurerm_storage_account", component = "exports", tenant = "shop", qualifier = "abcd" }
    }
  }

  assert {
    condition     = can(regex("^pcaz1shopexportsabcd[0-9a-z]{4}$", output.names.exports))
    error_message = "Name: ${output.names.exports}."
  }
  assert {
    condition     = length(output.names.exports) == 24
    error_message = "Length: ${length(output.names.exports)}."
  }
}

run "overlong_storage" {
  command = plan

  variables {
    site  = "az1"
    stack = "network"
    names = {
      exports = { type = "azurerm_storage_account", component = "exports", tenant = "shop", qualifier = "abcde" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.exports: pcaz1shopexportsabcde60wu is 25 characters, outside 3 to 24 for azurerm_storage_account"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "longest_key_vault" {
  command = plan

  variables {
    site  = "az1"
    stack = "network"
    names = {
      kv = { type = "azurerm_key_vault", component = "kv", tenant = "shop", qualifier = "abcd" }
    }
  }

  assert {
    condition     = can(regex("^pc-az1-shop-kv-abcd-[0-9a-z]{4}$", output.names.kv))
    error_message = "Name: ${output.names.kv}."
  }
  assert {
    condition     = length(output.names.kv) == 24
    error_message = "Length: ${length(output.names.kv)}."
  }
}

run "overlong_key_vault" {
  command = plan

  variables {
    site  = "az1"
    stack = "network"
    names = {
      kv = { type = "azurerm_key_vault", component = "kv", tenant = "shop", qualifier = "abcde" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.kv: pc-az1-shop-kv-abcde-60wu is 25 characters, outside 3 to 24 for azurerm_key_vault"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "longest_registry" {
  command = plan

  variables {
    site  = "az1"
    stack = "network"
    names = {
      acr = { type = "azurerm_container_registry", component = "controlplane", tenant = "stream", qualifier = "abcdefghij" }
    }
  }

  assert {
    condition     = can(regex("^pcaz1streamcontrolplaneabcdefghij[0-9a-z]{4}$", output.names.acr))
    error_message = "Name: ${output.names.acr}."
  }
  assert {
    condition     = length(output.names.acr) == 37
    error_message = "Length: ${length(output.names.acr)}."
  }
}

run "longest_resource_group" {
  command = plan

  variables {
    site  = "az1"
    stack = "abcdefghijklmnopqrstuvwx"
    names = {
      rg = { type = "azurerm_resource_group" }
    }
  }

  assert {
    condition     = output.names.rg == "pc-az1-abcdefghijklmnopqrstuvwx" && length(output.names.rg) == 31
    error_message = "Name: ${output.names.rg}."
  }
}

run "longest_aks" {
  command = plan

  variables {
    site  = "az2"
    stack = "abcdefghijklmnopqrstuv"
    names = {
      aks = { type = "azurerm_kubernetes_cluster", component = "controlplane", tenant = "stream", qualifier = "abcdefghij" }
    }
  }

  assert {
    condition     = output.names.aks == "pc-az2-stream-controlplane-abcdefghij" && length(output.names.aks) == 37
    error_message = "Name: ${output.names.aks}."
  }
  assert {
    condition     = length("MC_pc-az2-abcdefghijklmnopqrstuv_${output.names.aks}_centralus") == 80
    error_message = "The node resource group must be 80 characters."
  }
}

run "overlong_aks" {
  command = plan

  variables {
    site  = "az2"
    stack = "abcdefghijklmnopqrstuvw"
    names = {
      aks = { type = "azurerm_kubernetes_cluster", component = "controlplane", tenant = "stream", qualifier = "abcdefghij" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.aks: the node resource group MC_pc-az2-abcdefghijklmnopqrstuvw_pc-az2-stream-controlplane-abcdefghij_centralus is 81 characters, over 80"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "node_pools" {
  command = plan

  variables {
    site  = "az1"
    stack = "network"
    names = {
      system     = { type = "azurerm_kubernetes_cluster_node_pool", component = "system", qualifier = "01" }
      monitoring = { type = "azurerm_kubernetes_cluster_node_pool", component = "monitoring", qualifier = "01" }
    }
  }

  assert {
    condition     = output.names.system == "system01" && output.names.monitoring == "monitoring01"
    error_message = "Names: ${jsonencode(output.names)}."
  }
  assert {
    condition     = length(output.names.monitoring) == 12
    error_message = "Length: ${length(output.names.monitoring)}."
  }
}

run "overlong_node_pool" {
  command = plan

  variables {
    site  = "az1"
    stack = "network"
    names = {
      pool = { type = "azurerm_kubernetes_cluster_node_pool", component = "controlplane", qualifier = "01" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.pool: controlplane01 is 14 characters, outside 1 to 12 for azurerm_kubernetes_cluster_node_pool"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}

run "longest_gke" {
  command = plan

  variables {
    site  = "gcp1"
    stack = "network"
    names = {
      gke = { type = "google_container_cluster", component = "controlplane", tenant = "stream", qualifier = "abcdefghij" }
    }
  }

  assert {
    condition     = output.names.gke == "pc-gcp1-stream-controlplane-abcdefghij" && length(output.names.gke) == 38
    error_message = "Name: ${output.names.gke}."
  }
}

run "longest_gcs" {
  command = plan

  variables {
    site  = "gcp1"
    stack = "network"
    names = {
      bucket = { type = "google_storage_bucket", component = "controlplane", tenant = "stream", qualifier = "abcdefghij" }
    }
  }

  assert {
    condition     = can(regex("^pc-gcp1-stream-controlplane-abcdefghij-[0-9a-z]{4}$", output.names.bucket))
    error_message = "Name: ${output.names.bucket}."
  }
  assert {
    condition     = length(output.names.bucket) == 43
    error_message = "Length: ${length(output.names.bucket)}."
  }
}

run "longest_generic" {
  command = plan

  variables {
    site  = "mac1"
    stack = "network"
    names = {
      cp = { type = "generic", component = "controlplane", tenant = "stream", qualifier = "abcd" }
    }
  }

  assert {
    condition     = output.names.cp == "pc-mac1-stream-controlplane-abcd" && length(output.names.cp) == 32
    error_message = "Name: ${output.names.cp}."
  }
}

run "overlong_generic" {
  command = plan

  variables {
    site  = "mac1"
    stack = "network"
    names = {
      cp = { type = "generic", component = "controlplane", tenant = "stream", qualifier = "abcde" }
    }
  }

  expect_failures = [output.names]

  assert {
    condition     = jsonencode(output.errors) == jsonencode(["names.cp: pc-mac1-stream-controlplane-abcde is 33 characters, outside 1 to 32 for generic"])
    error_message = "Errors: ${jsonencode(output.errors)}."
  }
}
