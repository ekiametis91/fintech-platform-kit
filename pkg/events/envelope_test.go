package events

import "testing"

func TestNewEnvelopeSetsIDAndTimestamp(t *testing.T) {
	e := NewEnvelope("OrderCreated", []byte(`{}`), "Order", "order-1")

	if e.ID.String() == "" {
		t.Fatal("NewEnvelope() left ID zero-valued")
	}
	if e.OccurredAt.IsZero() {
		t.Fatal("NewEnvelope() left OccurredAt zero-valued")
	}
	if e.Type != "OrderCreated" {
		t.Fatalf("Type = %q, want OrderCreated", e.Type)
	}
	if e.AggregateType != "Order" || e.AggregateID != "order-1" {
		t.Fatalf("AggregateType/ID = %q/%q, want Order/order-1", e.AggregateType, e.AggregateID)
	}
}

func TestNewEnvelopeGivesUniqueIDs(t *testing.T) {
	e1 := NewEnvelope("OrderCreated", nil, "Order", "1")
	e2 := NewEnvelope("OrderCreated", nil, "Order", "1")

	if e1.ID == e2.ID {
		t.Fatal("two calls to NewEnvelope() produced the same ID")
	}
}
