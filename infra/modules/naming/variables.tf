# Inputs (docs/plans/naming-tags.md 3.8). A null run_record, site or stack is an entry in errors, so a test can show
# that it fails; a stack always sets all three.

variable "run_record" {
  description = "The decoded run record (contracts/run.schema.json): yamldecode(file(var.run_record_path))."
  type        = any
  default     = null
}

variable "site" {
  description = "The instance's site code, a key of contracts/sites.yaml."
  type        = string
  default     = null
}

variable "stack" {
  description = "The stack's name (its directory). The instance is <site>-<stack>."
  type        = string
  default     = null
}

# For aws_s3_bucket, account_scope must be the 12-digit AWS account ID, which the name then contains (plan 3.10).
variable "account_scope" {
  description = "The site provider's pinned account ID (contracts/accounts/<provider>.yaml), for globally unique names."
  type        = string
  default     = ""
  nullable    = false
}

variable "names" {
  description = "The names the stack needs, keyed by a local key matching ^[a-z][a-z0-9_]*$."
  type = map(object({
    type      = string
    component = optional(string)
    tenant    = optional(string)
    qualifier = optional(string)
  }))
  default  = {}
  nullable = false
}

variable "probes" {
  description = "Values to check without failing, for the contract tests: tags, names, descriptions and metadata."
  type = object({
    tags         = optional(list(object({ key = string, value = string })), [])
    names        = optional(list(object({ type = string, name = string })), [])
    descriptions = optional(list(string), [])
    metadata     = optional(list(string), [])
  })
  default  = {}
  nullable = false
}
