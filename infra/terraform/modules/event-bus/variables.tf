variable "name" {
  description = "The custom event bus's name."
  type        = string
}

variable "tags" {
  description = "Tags applied to the event bus."
  type        = map(string)
  default     = {}
}
