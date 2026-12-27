variable "project_name" {
  description = "Prefix for the state bucket and lock table names. Must be globally unique (S3 bucket names are global)."
  type        = string
}

variable "region" {
  description = "AWS region the state bucket and lock table live in."
  type        = string
  default     = "us-east-1"
}

variable "tags" {
  description = "Tags applied to the state bucket and lock table."
  type        = map(string)
  default     = {}
}
