# Tags and their fallbacks (docs/plans/naming-tags.md 3.11): the seven mandatory pairs on every map, plus Name on
# the entries of aws_ types and scope on google_project entries. One map serves AWS tags, Azure tags and Google
# Cloud labels. Descriptions and metadata carry the same seven pairs for types without tags or labels.

locals {
  base_tags = {
    project = "polycloud"
    session = local.session_tag
    site    = var.site
    package = local.package
    stack   = local.stack_tag
    expires = local.expires_tag
  }

  tags_by_tenant = { for t in local.tenant_codes : t => merge(local.base_tags, { tenant = t }) }

  entry_tags = { for k, n in local.names : k => merge(
    local.base_tags,
    { tenant = local.entries[k].tenant },
    { for key, value in { Name = n } : key => value if local.entries[k].provider == "aws" },
    { for key, value in { scope = local.entries[k].component } : key => value if local.entries[k].type == "google_project" },
  ) }

  # Cluster controllers tag what they create with stack = k8s-<cluster name>, and name it themselves.
  controller_types = ["aws_eks_cluster", "azurerm_kubernetes_cluster", "google_container_cluster"]
  controller_tags = {
    for k, n in local.names : k => merge(local.base_tags, { tenant = local.entries[k].tenant, stack = "k8s-${n}" })
    if contains(local.controller_types, local.entries[k].type)
  }

  description_by_tenant = { for t, m in local.tags_by_tenant : t => try(
    "${local.description_prefix}${join(" ", [for key in local.tag_keys : "${key}=${m[key]}"])}", null
  ) }
  metadata_by_tenant = { for t, m in local.tags_by_tenant : t => jsonencode(m) }
}
