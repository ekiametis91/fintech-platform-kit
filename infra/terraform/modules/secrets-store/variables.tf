variable "name" {
  description = "A short prefix for this secret container, e.g. the service name. Secret names are `<name>/<key>` for every entry in var.secrets."
  type        = string
}

variable "secrets" {
  description = "One entry per secret to create a container for. Key is the secret's short name (e.g. \"database-password\"); value.description documents what it holds. Values are never set here."
  type = map(object({
    description = string
  }))
}

variable "kms_deletion_window_days" {
  description = "How long KMS waits before actually deleting this key after a `terraform destroy` schedules it for deletion."
  type        = number
  default     = 7
}

variable "recovery_window_days" {
  description = "How long Secrets Manager waits before actually deleting a secret after a `terraform destroy` schedules it for deletion. 0 deletes immediately — only ever use 0 in an ephemeral sandbox."
  type        = number
  default     = 30
}

variable "tags" {
  description = "Tags applied to the KMS key and every secret."
  type        = map(string)
  default     = {}
}
