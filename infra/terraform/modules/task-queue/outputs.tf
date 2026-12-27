output "queue_url" {
  description = "The main queue's URL, for a consumer's ReceiveMessage calls."
  value       = aws_sqs_queue.this.url
}

output "queue_arn" {
  description = "The main queue's ARN, for an IAM policy or an event source mapping."
  value       = aws_sqs_queue.this.arn
}

output "dlq_url" {
  description = "The dead-letter queue's URL — for an alarm that pages someone when it's non-empty, not for routine consumption."
  value       = aws_sqs_queue.dlq.url
}

output "dlq_arn" {
  description = "The dead-letter queue's ARN."
  value       = aws_sqs_queue.dlq.arn
}
