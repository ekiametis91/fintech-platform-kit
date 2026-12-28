// Package kafka is the Kafka reference implementation of
// pkg/events.Publisher and pkg/events.Subscriber — the only place in
// this kit that imports a Kafka client. A service depends on
// events.Publisher/events.Subscriber, never on this package's types,
// in any signature it exposes (see example-orders' and wallet-ledger's
// wiring in cmd/*/main.go for the pattern); that is what lets this
// whole package be deleted — and go.work/the Makefile's MODULES list
// updated to drop it — without touching any other module. See
// "Removing this" below and ADR 0006.
package kafka

import (
	"context"
	"fmt"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/google/uuid"
	kafkago "github.com/segmentio/kafka-go"
)

var (
	_ events.Publisher  = (*Producer)(nil)
	_ events.Subscriber = (*Consumer)(nil)
)

// Producer is an events.Publisher backed by a Kafka writer. Topic
// routing is per-call (events.Publisher.Publish takes a topic), so one
// Producer can publish to as many topics as a service needs; segmentio/
// kafka-go resolves the actual *kafkago.Writer internally per topic.
type Producer struct {
	brokers []string
	writer  *kafkago.Writer
}

// NewProducer dials no broker yet — kafka-go writers connect lazily, on
// the first Publish — so constructing a Producer never blocks or fails
// just because Kafka happens to be down at startup.
func NewProducer(brokers []string) *Producer {
	return &Producer{
		brokers: brokers,
		writer: &kafkago.Writer{
			Addr:                   kafkago.TCP(brokers...),
			Balancer:               &kafkago.LeastBytes{},
			AllowAutoTopicCreation: true,
		},
	}
}

// Publish writes event to topic, keyed by its aggregate ID so every
// event for the same aggregate lands on the same partition and is
// therefore delivered to any one consumer in the order it was
// published — the ordering guarantee a saga or a projector relies on.
func (p *Producer) Publish(ctx context.Context, topic string, event events.Envelope) error {
	msg := kafkago.Message{
		Topic: topic,
		Key:   []byte(event.AggregateID),
		Value: event.Payload,
		Headers: []kafkago.Header{
			{Key: "event-id", Value: []byte(event.ID.String())},
			{Key: "event-type", Value: []byte(event.Type)},
			{Key: "aggregate-type", Value: []byte(event.AggregateType)},
		},
	}
	if err := p.writer.WriteMessages(ctx, msg); err != nil {
		return fmt.Errorf("kafka: publish to %s: %w", topic, err)
	}
	return nil
}

// Close releases the underlying writer's connections. Call it once,
// during shutdown.
func (p *Producer) Close() error {
	return p.writer.Close()
}

// Consumer is an events.Subscriber backed by a Kafka reader group.
// GroupID is required: without consumer-group semantics, every
// instance of a horizontally-scaled service would redeliver every
// message to every instance instead of sharing the partitions.
type Consumer struct {
	brokers []string
	groupID string
}

// NewConsumer builds a Consumer; groupID should be unique per logical
// consumer (e.g. "wallet-ledger-projector"), shared across every
// replica of that same consumer so Kafka divides partitions between
// them instead of handing every replica every message.
func NewConsumer(brokers []string, groupID string) *Consumer {
	return &Consumer{brokers: brokers, groupID: groupID}
}

// Subscribe reads topic until ctx is cancelled, calling handler once
// per message and committing that message's offset only after handler
// returns nil — so a handler error leaves the offset uncommitted and
// the message is redelivered on the next read, exactly the at-least-
// once semantics events.Subscriber documents. Idempotent handling of
// that redelivery is the handler's job, typically via an
// events.InboxStore keyed on event.ID.
func (c *Consumer) Subscribe(ctx context.Context, topic string, handler events.Handler) error {
	reader := kafkago.NewReader(kafkago.ReaderConfig{
		Brokers: c.brokers,
		GroupID: c.groupID,
		Topic:   topic,
		// WatchPartitionChanges matters most the first time a consumer
		// group joins a topic nothing has published to yet (every
		// fresh docker compose up, and any consumer that starts
		// before its producer's first write): without it, kafka-go
		// discovers 0 partitions once, at startup, and never looks
		// again — the group sits assigned to nothing forever, even
		// after the topic is auto-created and gets messages, until the
		// process restarts and rejoins from scratch. Caught by an
		// actual end-to-end Compose run of ADR 0011's choreography,
		// not by a unit test — events.InMemoryBroker has no such
		// failure mode to catch it, so this one is real-infra-only.
		WatchPartitionChanges: true,
	})
	defer reader.Close()

	for {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("kafka: fetch from %s: %w", topic, err)
		}

		event := envelopeFromMessage(msg)
		if err := handler(ctx, event); err != nil {
			return fmt.Errorf("kafka: handler for %s: %w", topic, err)
		}

		if err := reader.CommitMessages(ctx, msg); err != nil {
			return fmt.Errorf("kafka: commit offset on %s: %w", topic, err)
		}
	}
}

func envelopeFromMessage(msg kafkago.Message) events.Envelope {
	event := events.Envelope{
		Payload:    msg.Value,
		OccurredAt: msg.Time,
	}
	for _, h := range msg.Headers {
		switch h.Key {
		case "event-id":
			if id, err := uuid.Parse(string(h.Value)); err == nil {
				event.ID = id
			}
		case "event-type":
			event.Type = string(h.Value)
		case "aggregate-type":
			event.AggregateType = string(h.Value)
		}
	}
	event.AggregateID = string(msg.Key)
	return event
}
