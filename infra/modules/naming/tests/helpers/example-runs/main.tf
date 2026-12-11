# Test helper for tests/examples.tftest.hcl (docs/plans/naming-tags.md 3.16): calls the naming module with the
# example run records, contracts/examples/runs/session.yaml and create.yaml, as a stack would.

locals {
  runs    = "${path.module}/../../../../../../contracts/examples/runs"
  session = yamldecode(file("${local.runs}/session.yaml"))
  create  = yamldecode(file("${local.runs}/create.yaml"))
}

module "session" {
  source = "../../.."

  run_record = local.session
  site       = "aws1"
  stack      = "network"
}

module "account" {
  source = "../../.."

  run_record = local.create
  site       = "aws0"
  stack      = "account"
}

module "bootstrap" {
  source = "../../.."

  run_record = local.create
  site       = "aws0"
  stack      = "bootstrap"
}

output "calls" {
  description = "Per call, the values the tags use."
  value = { for call, m in { session = module.session, account = module.account, bootstrap = module.bootstrap } : call => {
    session    = m.session
    expires    = m.expires
    package    = m.package
    generation = m.generation
  } }
}
