# Outputs (docs/plans/naming-tags.md 3.8). Every value is computed with try(), so a bad input gives only the names
# precondition's error. Terraform evaluates every output in a plan, so that one check fails the plan whatever the
# stack references.

output "names" {
  description = "Each names entry's name, by key."
  value       = try(local.names, {})

  precondition {
    condition     = length(local.errors) == 0
    error_message = "naming: ${length(local.errors)} problems: ${join("; ", local.errors)}"
  }
}

output "tags" {
  description = "Each names entry's tags: the seven, with its tenant, plus Name for an aws_ entry and scope for a google_project entry."
  value       = try(local.entry_tags, {})
}

output "tags_by_tenant" {
  description = "The seven tags per tenant code, for resources without a names entry."
  value       = try(local.tags_by_tenant, {})
}

output "controller_tags" {
  description = "The seven tags with stack = k8s-<name>, for each aws_eks_cluster, azurerm_kubernetes_cluster and google_container_cluster entry."
  value       = try(local.controller_tags, {})
}

output "description_by_tenant" {
  description = "The description encoding per tenant: polycloud: project=<v> session=<v> ... expires=<v>."
  value       = try(local.description_by_tenant, {})
}

output "metadata_by_tenant" {
  description = "The seven pairs per tenant, JSON-encoded, for Azure policy assignment metadata."
  value       = try(local.metadata_by_tenant, {})
}

output "session" {
  description = "The session tag: the session ID, or persistent."
  value       = try(local.session_tag, null)
}

output "expires" {
  description = "The expires tag: utc-YYYYMMDD-hhmm from the run record's expires_at, or idle."
  value       = try(local.expires_tag, null)
}

output "generation" {
  description = "The instance's generation from the run record. Every persistent stack outputs it."
  value       = try(local.generation, null)
}

output "package" {
  description = "The instance's package from the run record."
  value       = try(local.package, null)
}

output "class" {
  description = "The instance's class from the run record."
  value       = try(local.class, null)
}

output "stack_tag" {
  description = "The stack tag, <site>-<stack>."
  value       = try(local.stack_tag, null)
}

output "errors" {
  description = "Every problem found, sorted; empty when the inputs are valid."
  value       = local.errors
}

output "cost_policy" {
  description = "contracts/cost-policy.yaml, decoded."
  value       = try(local.cost_policy, null)
}

output "tenants" {
  description = "The tenant codes of contracts/tenants.yaml."
  value       = try(local.tenant_codes, [])
}

output "probe_results" {
  description = "For each list in var.probes, whether each value is valid, in input order."
  value       = try(local.probe_results, { tags = [], names = [], descriptions = [], metadata = [] })
}
