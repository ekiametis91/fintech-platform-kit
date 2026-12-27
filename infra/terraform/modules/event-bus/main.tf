terraform {
  required_version = ">= 1.6"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
  }
}

# event-bus: a named event bus that decouples "a service announces
# something happened" from "which consumers care" — publishers (an
# outbox relay) and subscribers (task-queue-backed consumers, wired via
# aws_cloudwatch_event_rule + aws_cloudwatch_event_target, left to the
# environment that actually has consumers to route to) never need to
# know about each other directly.
#
# AWS reference implementation: EventBridge, with a dedicated custom
# bus (never the account's shared default bus, so this kit's events
# never collide with unrelated ones) plus an IAM policy scoped to
# exactly this bus for publishers.
resource "aws_cloudwatch_event_bus" "this" {
  name = var.name
  tags = var.tags
}

data "aws_iam_policy_document" "publish_access" {
  statement {
    sid       = "PutEvents"
    effect    = "Allow"
    actions   = ["events:PutEvents"]
    resources = [aws_cloudwatch_event_bus.this.arn]
  }
}
