# The infra image's Terraform sample: make terraform-test runs it with a mocked provider, no credentials and no
# state (dev-images plan 3.8).

provider "aws" {
  region = "us-east-1"
}

variable "name" {
  description = "The bucket name: lowercase letters, digits and hyphens, 3 to 63 characters."
  type        = string

  validation {
    condition     = can(regex("^[a-z0-9-]{3,63}$", var.name))
    error_message = "The name must be 3 to 63 lowercase letters, digits or hyphens."
  }
}

resource "aws_s3_bucket" "sample" {
  bucket = var.name

  tags = {
    stack = "sample"
  }
}

output "bucket_id" {
  value = aws_s3_bucket.sample.id
}
