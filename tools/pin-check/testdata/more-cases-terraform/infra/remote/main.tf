terraform {
  required_version = "1.17.3"
}

module "vpc" {
  source  = "terraform-aws-modules/vpc/aws"
  version = "6.5.0"
}

module "fixture" {
  source = "./testdata/m"
}
