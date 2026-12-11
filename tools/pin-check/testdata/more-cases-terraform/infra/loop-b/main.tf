terraform {
  required_version = "1.17.3"
}

module "a" {
  source = "../loop-a"
}
