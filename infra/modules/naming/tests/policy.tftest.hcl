# contracts/cost-policy.yaml and contracts/tenants.yaml (docs/plans/naming-tags.md 3.13 and 3.16), as the module
# reads them: every key and value, net budgets within COST-1's 100 dollars, gross alerting, the idle period and the
# per-cloud guardrails, with Azure's Free Trial spending limit as an alternative.

variables {
  site  = "aws1"
  stack = "network"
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

run "policy" {
  command = plan

  assert {
    condition = jsonencode(output.cost_policy) == jsonencode({
      version  = 1
      currency = "USD"
      budgets = {
        aws   = { gross_monthly = 40, net_monthly = 40 }
        gcp   = { gross_monthly = 35, net_monthly = 35 }
        azure = { gross_monthly = 25, net_monthly = 25 }
      }
      alerts = { actual_percent = [25, 50, 80, 100], forecast_percent = [100] }
      credit_treatment = {
        alerting = "gross"
        gross    = { aws_include_credit = false, gcp_credit_types_treatment = "EXCLUDE_ALL_CREDITS", azure = "native" }
        net      = { aws_include_credit = true, gcp_credit_types_treatment = "INCLUDE_ALL_CREDITS", azure = "native" }
      }
      session     = { expiry_margin_hours = 3, expiry_cap_hours = 12 }
      cleanup     = { cadence_minutes = 60, grace_period_hours = 3, max_staleness_hours = 3 }
      idle        = { period_days = 7, warning_hours = 24 }
      cost_report = { after_end_margin_hours = { aws = 2, gcp = 2 } }
      guardrails = {
        aws = [{ budgets = ["gross", "net"] }]
        gcp = [{ budgets = ["gross", "net"] }]
        azure = [
          { budgets = ["gross", "net"] },
          { quota_id = "FreeTrial_2014-09-01", spending_limit = "On" },
        ]
      }
    })
    error_message = "The cost policy must hold every key of plan 3.13 with its value: ${jsonencode(output.cost_policy)}."
  }

  assert {
    condition = (
      alltrue([for cloud, b in output.cost_policy.budgets : b.net_monthly > 0]) &&
      sum([for cloud, b in output.cost_policy.budgets : b.net_monthly]) <= 100
    )
    error_message = "Net budgets must be positive and add up to at most 100: ${jsonencode(output.cost_policy.budgets)}."
  }

  assert {
    condition = output.cost_policy.credit_treatment.alerting == "gross" && jsonencode(output.cost_policy.credit_treatment.gross) == jsonencode({
      aws_include_credit = false, azure = "native", gcp_credit_types_treatment = "EXCLUDE_ALL_CREDITS"
    })
    error_message = "Alerts must be on gross cost: ${jsonencode(output.cost_policy.credit_treatment)}."
  }

  assert {
    condition     = output.cost_policy.idle.period_days == 7
    error_message = "The idle period is 7 days: ${output.cost_policy.idle.period_days}."
  }

  assert {
    condition = alltrue([
      for cloud in ["aws", "gcp"] : jsonencode(output.cost_policy.guardrails[cloud]) == jsonencode([{ budgets = ["gross", "net"] }])
    ])
    error_message = "AWS and Google Cloud are guarded by their budgets: ${jsonencode(output.cost_policy.guardrails)}."
  }

  assert {
    condition = (
      contains([for a in output.cost_policy.guardrails.azure : jsonencode(a)], jsonencode({ budgets = ["gross", "net"] })) &&
      contains(
        [for a in output.cost_policy.guardrails.azure : jsonencode(a)],
        jsonencode({ quota_id = "FreeTrial_2014-09-01", spending_limit = "On" })
      )
    )
    error_message = "Azure is guarded by its budgets or the Free Trial spending limit: ${jsonencode(output.cost_policy.guardrails.azure)}."
  }

  assert {
    condition = (
      output.cost_policy.session.expiry_cap_hours >= output.cost_policy.session.expiry_margin_hours &&
      output.cost_policy.session.expiry_margin_hours > 0
    )
    error_message = "expiry_cap_hours >= expiry_margin_hours > 0: ${jsonencode(output.cost_policy.session)}."
  }

  assert {
    condition     = length(output.cost_policy.alerts.actual_percent) + length(output.cost_policy.alerts.forecast_percent) <= 5
    error_message = "At most five notifications per budget: ${jsonencode(output.cost_policy.alerts)}."
  }

  assert {
    condition     = jsonencode(sort(keys(output.cost_policy.cost_report.after_end_margin_hours))) == jsonencode(["aws", "gcp"])
    error_message = "After-end margins only for aws and gcp: ${jsonencode(output.cost_policy.cost_report)}."
  }

  assert {
    condition     = jsonencode(output.tenants) == jsonencode(["bank", "platform", "shop", "social", "stream"])
    error_message = "The five tenant codes: ${jsonencode(output.tenants)}."
  }

  assert {
    condition     = alltrue([for c in yamldecode(file("${path.module}/rules.yaml")).components : !contains(output.tenants, c)])
    error_message = "No component of rules.yaml may equal a tenant code."
  }
}
