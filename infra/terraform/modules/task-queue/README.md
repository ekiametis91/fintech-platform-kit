# task-queue

A queue and its dead-letter queue, wired together by a redrive policy.

**AWS reference implementation:** SQS, standard or FIFO. This is the
natural target for an outbox relay (`pkg/events.OutboxRelay`) to
publish into, and the natural source for a consumer to read from before
checking `pkg/events.InboxStore` for a redelivery — SQS's own
at-least-once delivery is exactly the case that port exists to handle.

**Alternative implementation:** Google Cloud Tasks / Pub/Sub or Azure
Service Bus queues, behind the same contract. A FIFO-queue consumer
relying on strict ordering should double check the alternative's
ordering guarantees match — they are not identical across these three.
