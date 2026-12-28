package usecases

import (
	"context"

	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/domain"
	"github.com/google/uuid"
)

// GetOrderUseCase is deliberately this thin — a straight repository
// lookup has no business rule to isolate, so it gets no retry, no lock,
// and no metrics. Not every use case needs every pkg/* primitive.
type GetOrderUseCase struct {
	repo ports.OrderRepository
}

// NewGetOrderUseCase wires the use case's one dependency.
func NewGetOrderUseCase(repo ports.OrderRepository) *GetOrderUseCase {
	return &GetOrderUseCase{repo: repo}
}

// Execute looks up the order by id.
func (uc *GetOrderUseCase) Execute(ctx context.Context, id uuid.UUID) (*domain.Order, error) {
	return uc.repo.FindByID(ctx, id)
}
