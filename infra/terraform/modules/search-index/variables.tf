variable "name" {
  description = "Domain name (becomes part of the cluster's endpoint)."
  type        = string
}

variable "vpc_id" {
  description = "VPC the cluster's security group is created in."
  type        = string
}

variable "subnet_ids" {
  description = "Private subnet ids the cluster may place nodes in — one per AZ needed; see main.tf's vpc_options comment for exactly how many are used."
  type        = list(string)
}

variable "allowed_security_group_ids" {
  description = "Security groups allowed to reach the cluster on 443 (typically a compute-cluster module's instance/task security group, since the projector and any API that queries the read model both need access)."
  type        = list(string)
  default     = []
}

variable "engine_version" {
  description = "OpenSearch engine version."
  type        = string
  default     = "OpenSearch_2.15"
}

variable "instance_type" {
  description = "OpenSearch instance type."
  type        = string
  default     = "t3.small.search"
}

variable "instance_count" {
  description = "Data node count. 1 disables zone awareness (fine for a sandbox); 2+ spreads nodes across that many AZs."
  type        = number
  default     = 1
}

variable "volume_size_gb" {
  description = "EBS volume size per node, in GiB."
  type        = number
  default     = 20
}

variable "enable_fine_grained_access_control" {
  description = "Require a master username/password for every request, on top of network-level isolation (the security group). See main.tf's comment on why this defaults to false."
  type        = bool
  default     = false
}

variable "master_username" {
  description = "Master username, used only when var.enable_fine_grained_access_control is true."
  type        = string
  default     = "admin"
}

variable "master_user_password" {
  description = "Master password, used only when var.enable_fine_grained_access_control is true. Source this from this kit's secrets-store module — never a literal string in a .tfvars file."
  type        = string
  default     = null
  sensitive   = true
}

variable "tags" {
  description = "Tags applied to every resource this module creates."
  type        = map(string)
  default     = {}
}
