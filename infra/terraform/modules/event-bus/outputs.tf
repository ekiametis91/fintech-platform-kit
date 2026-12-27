output "bus_name" {
  description = "The custom event bus's name."
  value       = aws_cloudwatch_event_bus.this.name
}

output "bus_arn" {
  description = "The custom event bus's ARN."
  value       = aws_cloudwatch_event_bus.this.arn
}

output "publish_access_policy_json" {
  description = "An IAM policy document (JSON) granting events:PutEvents on exactly this bus — attach it to a publisher's (an outbox relay's) compute role."
  value       = data.aws_iam_policy_document.publish_access.json
}
