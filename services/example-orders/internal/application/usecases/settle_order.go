package usecases

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/ports"
	"github.com/google/uuid"
)

// SettleOrderUseCase is the other half of a wallet-paid order's
// lifecycle (ADR 0011): CreateOrderUseCase leaves it Pending when
// walletID is set, and this use case — called only by
// internal/settlement's Kafka consumer, never by an HTTP handler —
// confirms or fails it once wallet-ledger's settlement consumer has
// reported whether the debit succeeded. It reuses persistOrder, the
// same save-and-outbox-write sequence CreateOrderUseCase itself uses,
// since confirming/failing an order records a domain event
// (OrderConfirmed/OrderFailed) exactly the same way either caller
// triggers it.
type SettleOrderUseCase struct {
	repo   ports.OrderRepository
	outbox events.OutboxWriter
	logger *slog.Logger
}

// NewSettleOrderUseCase builds a SettleOrderUseCase.
func NewSettleOrderUseCase(repo ports.OrderRepository, outbox events.OutboxWriter, logger *slog.Logger) *SettleOrderUseCase {
	return &SettleOrderUseCase{repo: repo, outbox: outbox, logger: logger}
}

// Execute loads orderID and confirms it if paid is true, fails it
// otherwise. Calling this on an order that is not Pending (a
// redelivered settlement event, this consumer's own crash-and-retry)
// returns *domain.InvalidTransitionError — the caller (internal/settlement)
// treats that as "already settled, nothing to do," not a failure.
func (uc *SettleOrderUseCase) Execute(ctx context.Context, orderID uuid.UUID, paid bool) error {
	order, err := uc.repo.FindByID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("usecases: settle order: find: %w", err)
	}

	if paid {
		if err := order.Confirm(); err != nil {
			return err
		}
	} else {
		if err := order.Fail(); err != nil {
			return err
		}
	}

	if err := persistOrder(ctx, uc.repo, uc.outbox, order); err != nil {
		return fmt.Errorf("usecases: settle order: persist: %w", err)
	}
	uc.logger.InfoContext(ctx, "order settled", "order_id", orderID, "paid", paid)
	return nil
}
