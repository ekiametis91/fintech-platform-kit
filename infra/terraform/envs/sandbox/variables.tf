variable "project_name" {
  description = "Short project prefix, shared with core-global's project_name."
  type        = string
}

variable "instance_name" {
  description = "Distinguishes one ephemeral sandbox instance from another (e.g. a branch name or PR number) — see backend.hcl.example's comment on why this also needs its own state key."
  type        = string
}

variable "region" {
  description = "AWS region."
  type        = string
  default     = "us-east-1"
}

variable "vpc_id" {
  description = "VPC to deploy into. This kit does not include a network module — bring your own VPC (see root README)."
  type        = string
}

variable "subnet_ids" {
  description = "Subnets to deploy compute and data resources into."
  type        = list(string)
}

variable "tags" {
  description = "Tags applied to every resource in this environment, merged with this environment's own Environment/Instance/ManagedBy tags."
  type        = map(string)
  default     = {}
}

variable "enable_search_index" {
  description = "Create the search-index module (OpenSearch) for wallet-ledger's CQRS read side. Off by default — see modules/search-index's own README and ADR 0006."
  type        = bool
  default     = false
}
