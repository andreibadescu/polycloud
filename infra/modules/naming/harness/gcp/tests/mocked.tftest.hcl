# The Google Cloud harness with a mocked provider (docs/plans/naming-tags.md 3.15 and 3.16): labels and project IDs
# from the naming module, a network description that decodes to its tags, and a budget display name that decodes to
# gcp0 and account, all accepted by the pinned provider's validation.

mock_provider "google" {}

run "mocked" {
  command = apply

  assert {
    condition = (
      jsonencode(google_project.persist.labels) == jsonencode(module.bootstrap.tags.persist) &&
      google_project.persist.labels.scope == "persist" &&
      jsonencode(sort(keys(google_project.persist.labels))) == jsonencode(["expires", "package", "project", "scope", "session", "site", "stack", "tenant"])
    )
    error_message = "The project's labels are the module's seven and scope persist: ${jsonencode(google_project.persist.labels)}."
  }

  assert {
    condition     = google_project.persist.project_id == module.bootstrap.names.persist && can(regex("^pc-gcp0-persist-[0-9a-z]{4}$", google_project.persist.project_id))
    error_message = "The project ID is the module's name: ${google_project.persist.project_id}."
  }

  assert {
    condition = (
      jsonencode(google_storage_bucket.logs.labels) == jsonencode(module.storage.tags.logs) &&
      jsonencode(google_bigquery_dataset.billing.labels) == jsonencode(module.account.tags.billing) &&
      jsonencode(sort(keys(google_storage_bucket.logs.labels))) == jsonencode(["expires", "package", "project", "session", "site", "stack", "tenant"]) &&
      jsonencode(sort(keys(google_bigquery_dataset.billing.labels))) == jsonencode(["expires", "package", "project", "session", "site", "stack", "tenant"])
    )
    error_message = "The bucket's and dataset's labels are the module's seven: ${jsonencode(google_storage_bucket.logs.labels)}, ${jsonencode(google_bigquery_dataset.billing.labels)}."
  }

  assert {
    condition = jsonencode({
      for pair in split(" ", trimprefix(google_compute_network.vpc.description, "polycloud: ")) : split("=", pair)[0] => split("=", pair)[1]
    }) == jsonencode(module.network.tags_by_tenant.platform) && google_compute_network.vpc.auto_create_subnetworks == false
    error_message = "The network's description decodes to its tags, with no automatic subnetworks: ${google_compute_network.vpc.description}."
  }

  assert {
    condition     = jsonencode(slice(regex("^pc-([a-z]{2,3}[0-9])-(.+)-([a-z][a-z0-9]{0,9})$", google_billing_budget.net.display_name), 0, 2)) == jsonencode(["gcp0", "account"])
    error_message = "The budget's display name decodes to gcp0 and account: ${google_billing_budget.net.display_name}."
  }
}
