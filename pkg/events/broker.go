package events

import "context"

// Publisher puts an Envelope on a named topic/stream. It is the one
// interface an outbox relay depends on — never a concrete broker
// client. Swapping Kafka for SQS, NATS or nothing at all (LoggingPublisher,
// defined by each service for local dev) means writing a new adapter for
// this interface, never touching a use case or a relay's own code. See
// pkg/broker/kafka for the Kafka reference adapter and ADR 0006 for the
// removability policy this split exists to serve.
type Publisher interface {
	Publish(ctx context.Context, topic string, event Envelope) error
}

// Handler processes one delivered Envelope. It returns an error to signal
// the delivery should be retried/redelivered — a Subscriber implementation
// decides what "retried" means (Kafka: don't commit the offset; in-memory:
// requeue), but an InboxStore (see envelope.go) is what actually makes a
// retried, redelivered message safe to run again.
type Handler func(ctx context.Context, event Envelope) error

// Subscriber consumes a named topic/stream, calling handler once per
// delivered Envelope, until ctx is cancelled. A clean shutdown (ctx
// cancelled) returns nil, not ctx.Err() — "the caller asked us to stop"
// is not a failure a service should log or alert on.
type Subscriber interface {
	Subscribe(ctx context.Context, topic string, handler Handler) error
}
