# The example run records under contracts/examples/runs (docs/plans/naming-tags.md 3.6 and 3.16), passed to the
# module as stacks would, through tests/helpers/example-runs.

run "examples" {
  command = plan

  module {
    source = "./tests/helpers/example-runs"
  }

  assert {
    condition     = output.calls.session.expires == "utc-20261216-0200"
    error_message = "The session's expires is its expires_at formatted: ${output.calls.session.expires}."
  }

  assert {
    condition     = output.calls.session.session == "s-20261215-01" && output.calls.session.package == "aws-network"
    error_message = "Session tags: ${jsonencode(output.calls.session)}."
  }

  assert {
    condition = (
      output.calls.account.session == "persistent" && output.calls.account.expires == "idle" &&
      output.calls.account.generation == "r-20261212-01"
    )
    error_message = "aws0-account: ${jsonencode(output.calls.account)}."
  }

  assert {
    condition     = output.calls.bootstrap.generation == "r-20261210-01"
    error_message = "aws0-bootstrap: ${jsonencode(output.calls.bootstrap)}."
  }
}
