terraform {
  required_version = "1.17.3"
}

module "child" {
  source = "./child"
}
