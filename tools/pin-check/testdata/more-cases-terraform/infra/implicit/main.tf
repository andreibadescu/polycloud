terraform {
  required_version = "1.17.3"
}

provider "google" {}

resource "random_id" "x" {}

resource "terraform_data" "west" {
  provider = aws.west
}

resource "terraform_data" "x" {}
