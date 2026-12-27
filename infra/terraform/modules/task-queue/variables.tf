variable "name" {
  description = "Queue name (without the .fifo suffix, which this module adds itself when var.fifo is true)."
  type        = string
}

variable "fifo" {
  description = "Use a FIFO queue (strict ordering + content-based dedup) instead of standard (higher throughput, best-effort ordering, no built-in dedup — rely on pkg/events' InboxStore for that instead)."
  type        = bool
  default     = false
}

variable "visibility_timeout_seconds" {
  description = "How long a received message is hidden from other consumers while being processed. Should exceed the consumer's worst-case processing time, or the same message gets redelivered mid-processing."
  type        = number
  default     = 60
}

variable "message_retention_seconds" {
  description = "How long an unconsumed message survives in the main queue."
  type        = number
  default     = 345600 # 4 days
}

variable "dlq_message_retention_seconds" {
  description = "How long a message survives in the dead-letter queue — usually longer than the main queue, since a DLQ message is there precisely because something needs investigating."
  type        = number
  default     = 1209600 # 14 days, SQS's maximum
}

variable "max_receive_count" {
  description = "How many times a message can be received before it's moved to the DLQ instead of redelivered again."
  type        = number
  default     = 5
}

variable "kms_key_arn" {
  description = "A customer-managed KMS key to encrypt messages with. null uses the account's default aws/sqs managed key."
  type        = string
  default     = null
}

variable "tags" {
  description = "Tags applied to both queues."
  type        = map(string)
  default     = {}
}
