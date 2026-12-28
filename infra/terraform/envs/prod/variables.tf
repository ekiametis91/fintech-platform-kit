variable "project_name" {
  description = "Short project prefix, shared with core-global's project_name."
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
  description = "Subnets to deploy compute and data resources into. Should span at least two AZs for multi_az/replica resources to actually gain anything."
  type        = list(string)
}

variable "kms_key_arn" {
  description = "A customer-managed KMS key for the artifacts bucket. null uses the account's default managed key."
  type        = string
  default     = null
}

variable "instance_type" {
  description = "EC2 instance type for ECS container instances."
  type        = string
  default     = "t3a.medium"
}

variable "min_size" {
  type    = number
  default = 2
}

variable "max_size" {
  type    = number
  default = 6
}

variable "desired_capacity" {
  type    = number
  default = 2
}

variable "enable_fargate" {
  description = "See compute-cluster's own variable of the same name — ADR 0004's documented scale-up path."
  type        = bool
  default     = false
}

variable "db_instance_class" {
  type    = string
  default = "db.t4g.medium"
}

variable "db_allocated_storage" {
  type    = number
  default = 50
}

variable "db_max_allocated_storage" {
  type    = number
  default = 500
}

variable "cache_node_type" {
  type    = string
  default = "cache.t4g.small"
}

variable "tags" {
  description = "Tags applied to every resource in this environment, merged with this environment's own Environment/ManagedBy tags."
  type        = map(string)
  default     = {}
}

variable "enable_search_index" {
  description = "Create the search-index module (OpenSearch) for wallet-ledger's CQRS read side. Off by default — see modules/search-index's own README and ADR 0006."
  type        = bool
  default     = false
}

variable "search_index_instance_type" {
  type    = string
  default = "t3.medium.search"
}

variable "search_index_instance_count" {
  description = "2+ enables zone awareness — see modules/search-index's own main.tf."
  type        = number
  default     = 2
}
