variable "name" {
  description = "The Web ACL's name."
  type        = string
}

variable "scope" {
  description = "REGIONAL (an ALB, an API Gateway stage) or CLOUDFRONT. A CLOUDFRONT-scoped Web ACL must be created in us-east-1 regardless of where the distribution itself lives — pass an aliased provider to this module's call site when using CLOUDFRONT."
  type        = string
  default     = "REGIONAL"

  validation {
    condition     = contains(["REGIONAL", "CLOUDFRONT"], var.scope)
    error_message = "scope must be REGIONAL or CLOUDFRONT."
  }
}

variable "managed_rule_groups" {
  description = "AWS managed rule group names to apply, in priority order (lower index = higher priority, evaluated first)."
  type        = list(string)
  default     = ["AWSManagedRulesCommonRuleSet", "AWSManagedRulesKnownBadInputsRuleSet"]
}

variable "rate_limit_requests_per_5min" {
  description = "Block a single IP once it exceeds this many requests in a trailing 5-minute window."
  type        = number
  default     = 2000
}

variable "associated_resource_arn" {
  description = "A REGIONAL resource (an ALB or API Gateway stage ARN) to associate this Web ACL with. null creates the Web ACL without associating it yet — needed for CLOUDFRONT scope, where the association happens on the distribution resource itself, not here."
  type        = string
  default     = null
}

variable "tags" {
  description = "Tags applied to the Web ACL."
  type        = map(string)
  default     = {}
}
