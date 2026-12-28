package memory

import (
	"context"
	"errors"
	"testing"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/domain"
	"github.com/google/uuid"
)

func TestSaveThenFindByID(t *testing.T) {
	repo := NewOrderRepository()
	order, err := domain.NewOrder("customer-1", "", []domain.LineItem{
		{SKU: "sku-1", Quantity: 1, UnitPrice: money.FromCents(100, "BRL")},
	})
	if err != nil {
		t.Fatalf("NewOrder() error = %v", err)
	}

	if err := repo.Save(context.Background(), nil, order); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	got, err := repo.FindByID(context.Background(), order.ID)
	if err != nil {
		t.Fatalf("FindByID() error = %v", err)
	}
	if got.ID != order.ID {
		t.Fatalf("FindByID() ID = %v, want %v", got.ID, order.ID)
	}
}

func TestFindByIDReturnsNotFound(t *testing.T) {
	repo := NewOrderRepository()
	_, err := repo.FindByID(context.Background(), uuid.New())
	if !errors.Is(err, ports.ErrOrderNotFound) {
		t.Fatalf("FindByID() error = %v, want ErrOrderNotFound", err)
	}
}

func TestWithTransactionRunsFn(t *testing.T) {
	repo := NewOrderRepository()
	ran := false

	err := repo.WithTransaction(context.Background(), func(ctx context.Context, tx any) error {
		ran = true
		return nil
	})
	if err != nil {
		t.Fatalf("WithTransaction() error = %v", err)
	}
	if !ran {
		t.Fatal("WithTransaction() did not run fn")
	}
}

func TestWithTransactionPropagatesError(t *testing.T) {
	repo := NewOrderRepository()
	sentinel := errors.New("boom")

	err := repo.WithTransaction(context.Background(), func(ctx context.Context, tx any) error {
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("WithTransaction() error = %v, want sentinel", err)
	}
}
