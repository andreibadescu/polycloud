# Tags and their fallbacks (docs/plans/naming-tags.md 3.9, 3.11 and 3.16), with the session record S1 at aws1 unless a
# run says otherwise: the seven keys, Name on AWS entries only, the expiry from the record, idle for persistent
# instances, controller tags, and the description, metadata and fallback-name encodings decoding back to the tags.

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

run "session_tags" {
  command = plan

  assert {
    condition = jsonencode(output.tags_by_tenant.platform) == jsonencode({
      expires = "utc-20261216-0200"
      package = "naming-tags"
      project = "polycloud"
      session = "s-20261215-01"
      site    = "aws1"
      stack   = "aws1-network"
      tenant  = "platform"
    })
    error_message = "Tags: ${jsonencode(output.tags_by_tenant.platform)}."
  }
}

run "aws_name" {
  command = plan

  variables {
    names = {
      vpc  = { type = "aws_vpc", component = "vpc" }
      role = { type = "aws_iam_role", component = "deploy" }
    }
  }

  assert {
    condition = alltrue([
      for k, n in output.names : jsonencode(output.tags[k]) == jsonencode(merge(output.tags_by_tenant.platform, { Name = n }))
    ])
    error_message = "Each AWS entry has the seven tags and Name: ${jsonencode(output.tags)}."
  }
  assert {
    condition     = length(output.tags.vpc) == 8 && output.tags.vpc.Name == "pc-aws1-vpc" && output.tags.role.Name == "pc-aws1-deploy"
    error_message = "Name tags: ${jsonencode(output.tags)}."
  }
}

run "no_name_elsewhere" {
  command = plan

  variables {
    site  = "gcp1"
    stack = "network"
    names = {
      logs = { type = "google_storage_bucket", component = "logs" }
    }
  }

  assert {
    condition     = jsonencode(output.tags.logs) == jsonencode(output.tags_by_tenant.platform) && length(output.tags.logs) == 7
    error_message = "A Google Cloud entry has exactly the seven tags: ${jsonencode(output.tags.logs)}."
  }
}

run "baseline_idle" {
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
        "aws0-account"   = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
        "az0-account"    = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
        "gcp0-account"   = { class = "baseline", package = "naming-tags", generation = "r-20261212-01" }
      }
    }
  }

  assert {
    condition     = output.session == "persistent" && output.expires == "idle" && output.generation == "r-20261212-01"
    error_message = "Baseline: ${output.session}, ${output.expires}, ${output.generation}."
  }
  assert {
    condition     = output.tags_by_tenant.platform.session == "persistent" && output.tags_by_tenant.platform.expires == "idle"
    error_message = "Tags: ${jsonencode(output.tags_by_tenant.platform)}."
  }
}

run "bootstrap_idle" {
  command = plan

  variables {
    site  = "aws0"
    stack = "bootstrap"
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
    condition     = output.session == "persistent" && output.expires == "idle" && output.generation == "r-20261210-01"
    error_message = "Bootstrap: ${output.session}, ${output.expires}, ${output.generation}."
  }
  assert {
    condition     = output.class == "bootstrap" && output.tags_by_tenant.platform.expires == "idle"
    error_message = "Tags: ${jsonencode(output.tags_by_tenant.platform)}."
  }
}

run "seconds_rounded" {
  command = plan

  variables {
    run_record = {
      version     = 1
      id          = "s-20261215-01"
      kind        = "session"
      started_at  = "2026-12-15T18:00:37Z"
      planned_end = "2026-12-16T05:00:00Z"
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

  assert {
    condition     = output.expires == "utc-20261216-0600"
    error_message = "expires: ${output.expires}."
  }
}

run "non_cloud_session" {
  command = plan

  variables {
    site  = "mac1"
    stack = "network"
    run_record = {
      version     = 1
      id          = "s-20261215-01"
      kind        = "session"
      started_at  = "2026-12-15T18:00:00Z"
      planned_end = "2026-12-15T23:00:00Z"
      expires_at  = "2026-12-16T02:00:00Z"
      sites       = ["mac1"]
      instances = {
        "mac1-network" = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
      }
    }
  }

  assert {
    condition     = length(output.errors) == 0 && output.tags_by_tenant.platform.site == "mac1"
    error_message = "A session at a non-cloud site needs no clouds: ${jsonencode(output.errors)}."
  }
}

run "by_tenant" {
  command = plan

  assert {
    condition     = jsonencode(sort(keys(output.tags_by_tenant))) == jsonencode(["bank", "platform", "shop", "social", "stream"])
    error_message = "Tenants: ${jsonencode(keys(output.tags_by_tenant))}."
  }
  assert {
    condition     = alltrue([for t, tags in output.tags_by_tenant : tags.tenant == t && length(tags) == 7])
    error_message = "Each tenant's tags carry its code: ${jsonencode(output.tags_by_tenant)}."
  }
}

run "controller" {
  command = plan

  variables {
    names = {
      eks = { type = "aws_eks_cluster", component = "eks" }
    }
  }

  assert {
    condition     = output.controller_tags.eks.stack == "k8s-pc-aws1-eks"
    error_message = "Controller stack: ${output.controller_tags.eks.stack}."
  }
  assert {
    condition     = !contains(keys(output.controller_tags.eks), "Name") && length(output.controller_tags.eks) == 7
    error_message = "Controller tags have no Name: ${jsonencode(output.controller_tags.eks)}."
  }
}

run "controller_aks" {
  command = plan

  variables {
    site  = "az1"
    stack = "network"
    names = {
      aks = { type = "azurerm_kubernetes_cluster", component = "aks" }
    }
  }

  assert {
    condition = jsonencode(output.controller_tags.aks) == jsonencode(merge(
      output.tags_by_tenant.platform, { stack = "k8s-pc-az1-aks" }
    ))
    error_message = "Controller tags: ${jsonencode(output.controller_tags.aks)}."
  }
}

run "controller_gke" {
  command = plan

  variables {
    site  = "gcp1"
    stack = "network"
    names = {
      gke = { type = "google_container_cluster", component = "gke" }
    }
  }

  assert {
    condition = jsonencode(output.controller_tags.gke) == jsonencode(merge(
      output.tags_by_tenant.platform, { stack = "k8s-pc-gcp1-gke" }
    ))
    error_message = "Controller tags: ${jsonencode(output.controller_tags.gke)}."
  }
}

run "description_roundtrip" {
  command = plan

  assert {
    condition     = jsonencode(sort(keys(output.description_by_tenant))) == jsonencode(sort(keys(output.tags_by_tenant)))
    error_message = "One description per tenant: ${jsonencode(output.description_by_tenant)}."
  }
  assert {
    condition = alltrue([
      for t, d in output.description_by_tenant : jsonencode({
        for pair in split(" ", trimprefix(d, "polycloud: ")) : split("=", pair)[0] => split("=", pair)[1]
      }) == jsonencode(output.tags_by_tenant[t])
    ])
    error_message = "Each description decodes to its tenant's tags: ${jsonencode(output.description_by_tenant)}."
  }
}

run "metadata_roundtrip" {
  command = plan

  assert {
    condition     = jsonencode(sort(keys(output.metadata_by_tenant))) == jsonencode(sort(keys(output.tags_by_tenant)))
    error_message = "One metadata object per tenant: ${jsonencode(output.metadata_by_tenant)}."
  }
  assert {
    condition = alltrue([
      for t, m in output.metadata_by_tenant : jsonencode(jsondecode(m)) == jsonencode(output.tags_by_tenant[t])
    ])
    error_message = "Each metadata object decodes to its tenant's tags: ${jsonencode(output.metadata_by_tenant)}."
  }
}

# fallback_roundtrip, in two runs because each run calls the module at one site: az0 and gcp0.
run "fallback_roundtrip_az0" {
  command = plan

  variables {
    site  = "az0"
    stack = "account"
    names = {
      gross = { type = "azurerm_consumption_budget_subscription", qualifier = "gross" }
      focus = { type = "azurerm_subscription_cost_management_export", qualifier = "focus" }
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
    condition = alltrue([
      for k, q in { gross = "gross", focus = "focus" } :
      jsonencode(regex("^pc-([a-z]{2,3}[0-9])-(.+)-([a-z][a-z0-9]{0,9})$", output.names[k])) == jsonencode(["az0", "account", q])
    ])
    error_message = "Each fallback name decodes to az0, account and its qualifier: ${jsonencode(output.names)}."
  }
  assert {
    condition = alltrue([
      for k, n in output.names :
      join("-", slice(regex("^pc-([a-z]{2,3}[0-9])-(.+)-([a-z][a-z0-9]{0,9})$", n), 0, 2)) == output.tags_by_tenant.platform.stack
    ])
    error_message = "Each fallback name's <site>-<stack> is the stack tag: ${jsonencode(output.names)}."
  }
}

run "fallback_roundtrip_gcp0" {
  command = plan

  variables {
    site  = "gcp0"
    stack = "account"
    names = {
      net = { type = "google_billing_budget", qualifier = "net" }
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
    condition     = jsonencode(regex("^pc-([a-z]{2,3}[0-9])-(.+)-([a-z][a-z0-9]{0,9})$", output.names.net)) == jsonencode(["gcp0", "account", "net"])
    error_message = "The budget name decodes to gcp0, account and net: ${output.names.net}."
  }
  assert {
    condition = join("-", slice(regex("^pc-([a-z]{2,3}[0-9])-(.+)-([a-z][a-z0-9]{0,9})$", output.names.net), 0, 2)) == (
      output.tags_by_tenant.platform.stack
    )
    error_message = "The budget name's <site>-<stack> is the stack tag: ${output.names.net}."
  }
}
