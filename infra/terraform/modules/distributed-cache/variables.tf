variable "name" {
  description = "Replication group id and subnet group name."
  type        = string
}

variable "vpc_id" {
  description = "VPC the cache's security group is created in."
  type        = string
}

variable "subnet_ids" {
  description = "Private subnet ids for the cache subnet group."
  type        = list(string)
}

variable "allowed_security_group_ids" {
  description = "Security groups allowed to reach Redis on 6379 (typically a compute-cluster module's instance/task security group)."
  type        = list(string)
  default     = []
}

variable "engine_version" {
  description = "Valkey engine version."
  type        = string
  default     = "7.2"
}

variable "node_type" {
  description = "ElastiCache node type."
  type        = string
  default     = "cache.t4g.micro"
}

variable "replica_count" {
  description = "Read replicas beyond the primary. 0 means a single node with no automatic failover — fine for a lock backend in a sandbox, not for prod."
  type        = number
  default     = 0
}

variable "auth_token" {
  description = "Redis AUTH token. null relies on network-level isolation (the security group) plus TLS alone — a defensible choice for a cache reachable only from inside the VPC, but pass a token sourced from this kit's secrets-store module for defense in depth. Never a literal string in a .tfvars file."
  type        = string
  default     = null
  sensitive   = true
}

variable "apply_immediately" {
  description = "Apply modifications immediately instead of in the next maintenance window."
  type        = bool
  default     = false
}

variable "tags" {
  description = "Tags applied to every resource this module creates."
  type        = map(string)
  default     = {}
}
