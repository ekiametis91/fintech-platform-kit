package kafka

import (
	"testing"
	"time"

	"github.com/google/uuid"
	kafkago "github.com/segmentio/kafka-go"
)

func TestEnvelopeFromMessage(t *testing.T) {
	id := uuid.New()
	occurredAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	cases := []struct {
		name string
		msg  kafkago.Message
		want struct {
			eventID       uuid.UUID
			eventType     string
			aggregateType string
			aggregateID   string
			payload       string
		}
	}{
		{
			name: "all headers present",
			msg: kafkago.Message{
				Key:   []byte("order-123"),
				Value: []byte(`{"total":1999}`),
				Time:  occurredAt,
				Headers: []kafkago.Header{
					{Key: "event-id", Value: []byte(id.String())},
					{Key: "event-type", Value: []byte("OrderCreated")},
					{Key: "aggregate-type", Value: []byte("Order")},
				},
			},
		},
		{
			name: "malformed event-id header is dropped, not fatal",
			msg: kafkago.Message{
				Key:   []byte("order-456"),
				Value: []byte(`{}`),
				Headers: []kafkago.Header{
					{Key: "event-id", Value: []byte("not-a-uuid")},
					{Key: "event-type", Value: []byte("OrderFailed")},
				},
			},
		},
		{
			name: "no headers at all",
			msg: kafkago.Message{
				Key:   []byte("order-789"),
				Value: []byte(`{}`),
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := envelopeFromMessage(tc.msg)

			if got.AggregateID != string(tc.msg.Key) {
				t.Errorf("AggregateID = %q, want %q", got.AggregateID, tc.msg.Key)
			}
			if string(got.Payload) != string(tc.msg.Value) {
				t.Errorf("Payload = %q, want %q", got.Payload, tc.msg.Value)
			}

			var wantType, wantAggType string
			var wantID uuid.UUID
			for _, h := range tc.msg.Headers {
				switch h.Key {
				case "event-id":
					if parsed, err := uuid.Parse(string(h.Value)); err == nil {
						wantID = parsed
					}
				case "event-type":
					wantType = string(h.Value)
				case "aggregate-type":
					wantAggType = string(h.Value)
				}
			}

			if got.ID != wantID {
				t.Errorf("ID = %v, want %v", got.ID, wantID)
			}
			if got.Type != wantType {
				t.Errorf("Type = %q, want %q", got.Type, wantType)
			}
			if got.AggregateType != wantAggType {
				t.Errorf("AggregateType = %q, want %q", got.AggregateType, wantAggType)
			}
		})
	}
}
