# The schemas, their examples and the invalid fixtures (docs/plans/naming-tags.md 3.6 and 3.16), checked by
# tests/helpers/schemas with schema-check. Each fixture's errors are exactly those of the plan's table.

run "schemas" {
  command = plan

  module {
    source = "./tests/helpers/schemas"
  }

  assert {
    condition = jsonencode(output.schema_drafts) == jsonencode({
      accounts = "https://json-schema.org/draft/2020-12/schema"
      runs     = "https://json-schema.org/draft/2020-12/schema"
      stacks   = "https://json-schema.org/draft/2020-12/schema"
    })
    error_message = "Every schema must declare draft 2020-12: ${jsonencode(output.schema_drafts)}."
  }

  assert {
    condition     = jsonencode(output.schema_errors) == jsonencode({ accounts = [], runs = [], stacks = [] })
    error_message = "Every schema must be inside the profile: ${jsonencode(output.schema_errors)}."
  }
}

run "examples" {
  command = plan

  module {
    source = "./tests/helpers/schemas"
  }

  assert {
    condition = jsonencode(sort(keys(output.examples))) == jsonencode(sort([
      "accounts/aws", "accounts/aws-filled", "accounts/azure", "accounts/azure-filled", "accounts/gcp",
      "accounts/gcp-filled", "runs/close", "runs/create", "runs/destroy", "runs/session", "stacks/aws-network",
      "stacks/aws0-account", "stacks/gcp0-account",
    ]))
    error_message = "There must be 4 run, 6 accounts and 3 stack examples: ${jsonencode(keys(output.examples))}."
  }

  assert {
    condition     = alltrue([for key, errors in output.examples : length(errors) == 0])
    error_message = "Every example must be valid: ${jsonencode(output.examples)}."
  }
}

run "fixtures" {
  command = plan

  module {
    source = "./tests/helpers/schemas"
  }

  assert {
    condition = jsonencode(sort(keys(output.fixtures))) == jsonencode(sort([
      "runs/close-without-closes",
      "runs/session-without-expiry",
      "runs/create-with-planned-end",
      "runs/session-with-run-id",
      "runs/bad-timestamp",
      "runs/unknown-key",
      "runs/bad-class",
      "runs/destroy-with-instances",
      "runs/string-version",
      "runs/session-with-baseline-instance",
      "runs/create-with-session-instance",
      "runs/unknown-check-status",
      "accounts/azure-without-owner",
      "accounts/azure-without-tenant",
      "accounts/azure-without-subscription",
      "accounts/aws-unquoted-id",
      "accounts/aws-with-tenant",
      "accounts/gcp-bad-billing",
      "accounts/unknown-provider",
      "stacks/step-without-check",
      "stacks/adopt-bad-variable",
      "stacks/wrong-sign-in",
      "stacks/baseline-on-region-site",
      "stacks/bad-cli",
      "stacks/bad-position",
      "stacks/unknown-key",
      "stacks/session-with-root",
      "stacks/baseline-with-root",
      "stacks/gcp-session-as-owner",
      "stacks/cli-not-of-provider",
      "stacks/unknown-placeholder",
      "stacks/macbook-with-lookup",
    ]))
    error_message = "There must be exactly the 32 fixtures of the plan: ${jsonencode(keys(output.fixtures))}."
  }

  assert {
    condition     = jsonencode(output.fixtures["runs/close-without-closes"]) == jsonencode(["(root) required closes"])
    error_message = "runs/close-without-closes gave ${jsonencode(output.fixtures["runs/close-without-closes"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["runs/session-without-expiry"]) == jsonencode(["(root) required expires_at"])
    error_message = "runs/session-without-expiry gave ${jsonencode(output.fixtures["runs/session-without-expiry"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["runs/create-with-planned-end"]) == jsonencode(["(root) not planned_end"])
    error_message = "runs/create-with-planned-end gave ${jsonencode(output.fixtures["runs/create-with-planned-end"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["runs/session-with-run-id"]) == jsonencode(["/id pattern"])
    error_message = "runs/session-with-run-id gave ${jsonencode(output.fixtures["runs/session-with-run-id"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["runs/bad-timestamp"]) == jsonencode(["/started_at pattern"])
    error_message = "runs/bad-timestamp gave ${jsonencode(output.fixtures["runs/bad-timestamp"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["runs/unknown-key"]) == jsonencode(["/owner additionalProperties"])
    error_message = "runs/unknown-key gave ${jsonencode(output.fixtures["runs/unknown-key"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["runs/bad-class"]) == jsonencode(["/instances/aws1-network/class const", "/instances/aws1-network/class enum"])
    error_message = "runs/bad-class gave ${jsonencode(output.fixtures["runs/bad-class"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["runs/destroy-with-instances"]) == jsonencode(["(root) not instances"])
    error_message = "runs/destroy-with-instances gave ${jsonencode(output.fixtures["runs/destroy-with-instances"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["runs/string-version"]) == jsonencode(["/version type"])
    error_message = "runs/string-version gave ${jsonencode(output.fixtures["runs/string-version"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["runs/session-with-baseline-instance"]) == jsonencode(["/instances/aws1-network/class const"])
    error_message = "runs/session-with-baseline-instance gave ${jsonencode(output.fixtures["runs/session-with-baseline-instance"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["runs/create-with-session-instance"]) == jsonencode(["/instances/aws0-account/class enum"])
    error_message = "runs/create-with-session-instance gave ${jsonencode(output.fixtures["runs/create-with-session-instance"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["runs/unknown-check-status"]) == jsonencode(["/checks/export-check enum"])
    error_message = "runs/unknown-check-status gave ${jsonencode(output.fixtures["runs/unknown-check-status"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["accounts/azure-without-owner"]) == jsonencode(["(root) required owner_object_id"])
    error_message = "accounts/azure-without-owner gave ${jsonencode(output.fixtures["accounts/azure-without-owner"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["accounts/azure-without-tenant"]) == jsonencode(["(root) required tenant_id"])
    error_message = "accounts/azure-without-tenant gave ${jsonencode(output.fixtures["accounts/azure-without-tenant"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["accounts/azure-without-subscription"]) == jsonencode(["(root) required subscription_id"])
    error_message = "accounts/azure-without-subscription gave ${jsonencode(output.fixtures["accounts/azure-without-subscription"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["accounts/aws-unquoted-id"]) == jsonencode(["/account_id type"])
    error_message = "accounts/aws-unquoted-id gave ${jsonencode(output.fixtures["accounts/aws-unquoted-id"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["accounts/aws-with-tenant"]) == jsonencode(["(root) not tenant_id"])
    error_message = "accounts/aws-with-tenant gave ${jsonencode(output.fixtures["accounts/aws-with-tenant"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["accounts/gcp-bad-billing"]) == jsonencode(["/billing_account_id pattern"])
    error_message = "accounts/gcp-bad-billing gave ${jsonencode(output.fixtures["accounts/gcp-bad-billing"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["accounts/unknown-provider"]) == jsonencode(["/provider enum"])
    error_message = "accounts/unknown-provider gave ${jsonencode(output.fixtures["accounts/unknown-provider"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["stacks/step-without-check"]) == jsonencode(["/no_api_steps/0 required args", "/no_api_steps/0 required cli"])
    error_message = "stacks/step-without-check gave ${jsonencode(output.fixtures["stacks/step-without-check"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["stacks/adopt-bad-variable"]) == jsonencode(["/adopt_lookups/0/variable pattern"])
    error_message = "stacks/adopt-bad-variable gave ${jsonencode(output.fixtures["stacks/adopt-bad-variable"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["stacks/wrong-sign-in"]) == jsonencode(["/sign_in const"])
    error_message = "stacks/wrong-sign-in gave ${jsonencode(output.fixtures["stacks/wrong-sign-in"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["stacks/baseline-on-region-site"]) == jsonencode(["/sites/0 pattern"])
    error_message = "stacks/baseline-on-region-site gave ${jsonencode(output.fixtures["stacks/baseline-on-region-site"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["stacks/bad-cli"]) == jsonencode(["/no_api_steps/0/cli enum"])
    error_message = "stacks/bad-cli gave ${jsonencode(output.fixtures["stacks/bad-cli"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["stacks/bad-position"]) == jsonencode(["/no_api_steps/0/position enum"])
    error_message = "stacks/bad-position gave ${jsonencode(output.fixtures["stacks/bad-position"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["stacks/unknown-key"]) == jsonencode(["/region additionalProperties"])
    error_message = "stacks/unknown-key gave ${jsonencode(output.fixtures["stacks/unknown-key"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["stacks/session-with-root"]) == jsonencode(["/sign_in const"])
    error_message = "stacks/session-with-root gave ${jsonencode(output.fixtures["stacks/session-with-root"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["stacks/baseline-with-root"]) == jsonencode(["/sign_in const"])
    error_message = "stacks/baseline-with-root gave ${jsonencode(output.fixtures["stacks/baseline-with-root"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["stacks/gcp-session-as-owner"]) == jsonencode(["/sign_in const"])
    error_message = "stacks/gcp-session-as-owner gave ${jsonencode(output.fixtures["stacks/gcp-session-as-owner"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["stacks/cli-not-of-provider"]) == jsonencode(["/no_api_steps/0/cli enum"])
    error_message = "stacks/cli-not-of-provider gave ${jsonencode(output.fixtures["stacks/cli-not-of-provider"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["stacks/unknown-placeholder"]) == jsonencode(["/no_api_steps/0/args/1 pattern"])
    error_message = "stacks/unknown-placeholder gave ${jsonencode(output.fixtures["stacks/unknown-placeholder"])}."
  }

  assert {
    condition     = jsonencode(output.fixtures["stacks/macbook-with-lookup"]) == jsonencode(["(root) not adopt_lookups"])
    error_message = "stacks/macbook-with-lookup gave ${jsonencode(output.fixtures["stacks/macbook-with-lookup"])}."
  }
}
