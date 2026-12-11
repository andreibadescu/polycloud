terraform {
  required_version = "1.17.3"
}

module "b" {
  source = "../loop-b"
}
