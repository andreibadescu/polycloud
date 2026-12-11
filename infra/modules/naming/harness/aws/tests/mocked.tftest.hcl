# The AWS harness with a mocked provider (docs/plans/naming-tags.md 3.15 and 3.16): every resource takes its name and
# its tags, the seven and Name, from the naming module, and the pinned provider's validation accepts them.

mock_provider "aws" {}

run "mocked" {
  command = apply

  assert {
    condition = alltrue([
      for k, tags in {
        logs    = aws_s3_bucket.logs.tags
        deploy  = aws_iam_role.deploy.tags
        ingress = aws_lb.ingress.tags
        vpc     = aws_vpc.vpc.tags
      } : jsonencode(tags) == jsonencode(module.naming.tags[k]) && length(tags) == 8 && tags.Name == module.naming.names[k]
    ])
    error_message = "Each resource's tags are the module's for its entry, the seven and Name: ${jsonencode(module.naming.tags)}."
  }

  assert {
    condition = alltrue([
      for k in ["logs", "deploy", "ingress", "vpc"] :
      jsonencode(sort(keys(module.naming.tags[k]))) == jsonencode(["Name", "expires", "package", "project", "session", "site", "stack", "tenant"])
    ])
    error_message = "The module's tags for each entry are the seven keys and Name: ${jsonencode(module.naming.tags)}."
  }

  assert {
    condition = (
      aws_s3_bucket.logs.bucket == module.naming.names.logs && aws_iam_role.deploy.name == module.naming.names.deploy &&
      aws_lb.ingress.name == module.naming.names.ingress
    )
    error_message = "Each resource's name is the module's: ${jsonencode(module.naming.names)}."
  }

  assert {
    condition     = aws_vpc.vpc.tags.Name == "pc-aws1-vpc"
    error_message = "The VPC's Name tag: ${jsonencode(aws_vpc.vpc.tags)}."
  }

  assert {
    condition     = aws_s3_bucket.logs.bucket_namespace == "account-regional"
    error_message = "The bucket is in the account regional namespace: ${aws_s3_bucket.logs.bucket_namespace}."
  }

  assert {
    condition     = can(regex("^pc-aws1-shop-logs-[0-9a-z]{4}-123456789012-us-east-1-an$", aws_s3_bucket.logs.bucket))
    error_message = "The bucket's name: ${aws_s3_bucket.logs.bucket}."
  }
}
