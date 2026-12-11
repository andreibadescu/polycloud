# The AWS harness (docs/plans/naming-tags.md 3.15): resources that take the naming module's names and tags, run only
# by tests/mocked.tftest.hcl with a mocked provider, so the pinned provider's own validation checks them. The
# provider pins the documentation account, so a real plan refuses to run.

provider "aws" {
  region              = "us-east-1"
  allowed_account_ids = ["123456789012"]
}

locals {
  # A session record in the form of contracts/examples/runs/session.yaml.
  session_record = {
    version     = 1
    id          = "s-20261215-01"
    kind        = "session"
    started_at  = "2026-12-15T18:00:00Z"
    planned_end = "2026-12-15T23:00:00Z"
    expires_at  = "2026-12-16T02:00:00Z"
    clouds      = ["aws"]
    sites       = ["aws1"]
    instances = {
      "aws1-network" = { class = "session", package = "naming-tags", generation = "s-20261215-01" }
    }
  }
}

module "naming" {
  source = "../.."

  run_record    = local.session_record
  site          = "aws1"
  stack         = "network"
  account_scope = "123456789012"
  names = {
    logs    = { type = "aws_s3_bucket", component = "logs", tenant = "shop" }
    deploy  = { type = "aws_iam_role", component = "deploy" }
    ingress = { type = "aws_lb", component = "ingress", qualifier = "z1" }
    vpc     = { type = "aws_vpc", component = "vpc" }
  }
}

resource "aws_s3_bucket" "logs" {
  bucket           = module.naming.names.logs
  bucket_namespace = "account-regional"
  tags             = module.naming.tags.logs
}

resource "aws_iam_role" "deploy" {
  name = module.naming.names.deploy
  assume_role_policy = jsonencode({
    Version   = "2012-10-17"
    Statement = [{ Effect = "Allow", Action = "sts:AssumeRole", Principal = { Service = "ec2.amazonaws.com" } }]
  })
  tags = module.naming.tags.deploy
}

# hashicorp/aws 6.74.0 validates subnets or subnet_mapping even under mock_provider; these subnet IDs are placeholders.
resource "aws_lb" "ingress" {
  name               = module.naming.names.ingress
  internal           = true
  load_balancer_type = "application"
  subnets            = ["subnet-11111111111111111", "subnet-22222222222222222"]
  tags               = module.naming.tags.ingress
}

# aws1's node range in contracts/sites.yaml. A VPC has no name argument: its Name tag names it.
resource "aws_vpc" "vpc" {
  cidr_block = "10.32.0.0/16"
  tags       = module.naming.tags.vpc
}
