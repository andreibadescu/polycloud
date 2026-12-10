mock_provider "aws" {}

variables {
  name = "polycloud-sample"
}

run "creates_tagged_bucket" {
  command = apply

  assert {
    condition     = aws_s3_bucket.sample.tags["stack"] == "sample"
    error_message = "The bucket must carry the stack tag."
  }

  assert {
    condition     = output.bucket_id != null && output.bucket_id != ""
    error_message = "The bucket_id output must be set."
  }
}

run "rejects_a_bad_name" {
  command = plan

  variables {
    name = "Bad_Name"
  }

  expect_failures = [var.name]
}
