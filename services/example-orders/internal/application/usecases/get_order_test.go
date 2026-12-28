package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/domain"
	"github.com/google/uuid"
)

func TestGetOrderReturnsSavedOrder(t *testing.T) {
	repo := memory.NewOrderRepository()
	order, err := domain.NewOrder("customer-1", "", sampleItems())
	if err != nil {
		t.Fatalf("NewOrder() error = %v", err)
	}
	if err := repo.Save(context.Background(), nil, order); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	uc := NewGetOrderUseCase(repo)
	got, err := uc.Execute(context.Background(), order.ID)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.ID != order.ID {
		t.Fatalf("Execute() ID = %v, want %v", got.ID, order.ID)
	}
}

func TestGetOrderReturnsNotFound(t *testing.T) {
	repo := memory.NewOrderRepository()
	uc := NewGetOrderUseCase(repo)

	_, err := uc.Execute(context.Background(), uuid.New())
	if !errors.Is(err, ports.ErrOrderNotFound) {
		t.Fatalf("Execute() error = %v, want ErrOrderNotFound", err)
	}
}
