variable "name" {
  description = "Globally-unique bucket name."
  type        = string
}

variable "versioning_enabled" {
  description = "Keep every past version of every object. Turn off only for a bucket that holds nothing worth recovering (build caches, scratch space)."
  type        = bool
  default     = true
}

variable "force_destroy" {
  description = "Allow `terraform destroy` to delete the bucket even if it still has objects in it. true for an ephemeral sandbox environment, false for anything that holds real data."
  type        = bool
  default     = false
}

variable "kms_key_arn" {
  description = "A customer-managed KMS key to encrypt this bucket's objects with. null uses the account's default aws/s3 managed key."
  type        = string
  default     = null
}

variable "lifecycle_expiration_days" {
  description = "Expire (and permanently delete past versions of) objects after this many days. null disables expiration entirely."
  type        = number
  default     = null
}

variable "tags" {
  description = "Tags applied to the bucket."
  type        = map(string)
  default     = {}
}
