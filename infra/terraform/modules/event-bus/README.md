# event-bus

A dedicated, named event bus — the fan-out point between a publisher
(an outbox relay) and however many consumers end up caring about an
event type, without either side knowing about the other.

**AWS reference implementation:** EventBridge, with a custom bus
(never the account's shared default bus). This module intentionally
stops at the bus itself: routing rules
(`aws_cloudwatch_event_rule`/`aws_cloudwatch_event_target`, typically
targeting a `task-queue` module's SQS queue per consumer) belong in the
environment that has real consumers to route to, not in a generic
module that doesn't know what they are yet.

**Alternative implementation:** Google Cloud Pub/Sub or Azure Event
Grid, behind the same `name` in / `bus_name`, `bus_arn`,
`publish_access_policy_json` out contract.
