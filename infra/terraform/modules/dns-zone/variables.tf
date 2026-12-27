variable "domain_name" {
  description = "The zone's domain name, e.g. \"example.com\"."
  type        = string
}

variable "create_zone" {
  description = "Create a new hosted zone. false manages records in var.existing_zone_id instead, for a domain whose zone already exists."
  type        = bool
  default     = true
}

variable "existing_zone_id" {
  description = "An existing hosted zone's id, used when var.create_zone is false."
  type        = string
  default     = null
}

variable "comment" {
  description = "A comment on the hosted zone."
  type        = string
  default     = ""
}

variable "records" {
  description = "Records to manage in this zone."
  type = list(object({
    name    = string
    type    = string
    ttl     = number
    records = list(string)
  }))
  default = []
}

variable "tags" {
  description = "Tags applied to the hosted zone."
  type        = map(string)
  default     = {}
}
