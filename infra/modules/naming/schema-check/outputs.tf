output "errors" {
  description = "Every problem found, as the strings of docs/plans/naming-tags.md 3.4, de-duplicated, in byte order."
  value       = local.errors
}

output "valid" {
  description = "True when the schema is inside the profile and the document matches it."
  value       = length(local.errors) == 0
}
