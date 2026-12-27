variable "name" {
  description = "Instance identifier and subnet group name."
  type        = string
}

variable "vpc_id" {
  description = "VPC the database's security group is created in."
  type        = string
}

variable "subnet_ids" {
  description = "Private subnet ids for the DB subnet group — never a public subnet."
  type        = list(string)
}

variable "allowed_security_group_ids" {
  description = "Security groups allowed to reach Postgres on 5432 (typically a compute-cluster module's instance/task security group). Must not be empty in any environment that needs to actually connect."
  type        = list(string)
  default     = []
}

variable "engine_version" {
  description = "Postgres engine version."
  type        = string
  default     = "16.4"
}

variable "instance_class" {
  description = "RDS instance class."
  type        = string
  default     = "db.t4g.micro"
}

variable "allocated_storage" {
  description = "Initial storage, in GiB."
  type        = number
  default     = 20
}

variable "max_allocated_storage" {
  description = "RDS storage autoscaling ceiling, in GiB."
  type        = number
  default     = 100
}

variable "db_name" {
  description = "Default database created inside the instance."
  type        = string
}

variable "master_username" {
  description = "Master username. The password is never set here — see this module's main.tf comment on manage_master_user_password."
  type        = string
  default     = "postgres"
}

variable "multi_az" {
  description = "Run a synchronous standby in a second AZ for automatic failover. An availability decision, not a correctness one."
  type        = bool
  default     = false
}

variable "backup_retention_period" {
  description = "Automated backup retention, in days. 0 disables automated backups — never use 0 outside an ephemeral sandbox."
  type        = number
  default     = 7
}

variable "deletion_protection" {
  description = "Block `terraform destroy` (and the AWS console) from deleting this instance. false only in an ephemeral sandbox."
  type        = bool
  default     = true
}

variable "skip_final_snapshot" {
  description = "Skip taking a final snapshot on deletion. true only in an ephemeral sandbox — anything else should always take a final snapshot."
  type        = bool
  default     = false
}

variable "apply_immediately" {
  description = "Apply modifications immediately instead of in the next maintenance window. true is convenient for a sandbox, risky for prod (can cause an unplanned restart)."
  type        = bool
  default     = false
}

variable "tags" {
  description = "Tags applied to every resource this module creates."
  type        = map(string)
  default     = {}
}
