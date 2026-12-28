package relay

import (
	"context"
	"log/slog"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
)

var _ events.Publisher = (*LoggingPublisher)(nil)

// LoggingPublisher is the events.Publisher this service's cmd/relay
// falls back to when no real broker is configured (no KAFKA_BROKERS):
// it "publishes" by logging the envelope and returning nil, so local
// dev and this repo's CI never need a running broker. It is explicitly
// not meant for any environment where a message needs to actually
// leave the process — swap it for pkg/broker/kafka.NewProducer (or any
// other events.Publisher) in cmd/relay/main.go, the one place a
// publisher is chosen.
type LoggingPublisher struct {
	logger *slog.Logger
}

// NewLoggingPublisher wraps logger.
func NewLoggingPublisher(logger *slog.Logger) *LoggingPublisher {
	return &LoggingPublisher{logger: logger}
}

// Publish logs event's identifying fields and always returns nil.
func (p *LoggingPublisher) Publish(ctx context.Context, topic string, event events.Envelope) error {
	p.logger.InfoContext(ctx, "publishing event (no broker configured; logging only)",
		"topic", topic,
		"event_id", event.ID,
		"event_type", event.Type,
		"aggregate_type", event.AggregateType,
		"aggregate_id", event.AggregateID,
	)
	return nil
}
