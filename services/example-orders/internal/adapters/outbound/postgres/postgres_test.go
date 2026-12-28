package postgres_test

import (
	"context"
	"os"
	"testing"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/postgres"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// These are real integration tests against a real Postgres — not a
// fake, not a mock. They only run when TEST_DATABASE_URL is set, so
// `go test ./...` stays fast and hermetic by default; wiring a
// throwaway database into CI is a deliberate opt-in, not automatic.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Postgres integration test")
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(context.Background(), `TRUNCATE orders, order_items, outbox_events`); err != nil {
		t.Fatalf("reset tables: %v", err)
	}
	return pool
}

func newTestOrder(t *testing.T) *domain.Order {
	t.Helper()
	price := money.FromCents(1999, "USD")
	order, err := domain.NewOrder("customer-1", "", []domain.LineItem{{SKU: "SKU-1", Quantity: 2, UnitPrice: price}})
	if err != nil {
		t.Fatalf("domain.NewOrder: %v", err)
	}
	return order
}

func TestOrderRepositorySaveAndFindByID(t *testing.T) {
	pool := testPool(t)
	repo := postgres.NewOrderRepository(pool)
	order := newTestOrder(t)

	err := repo.WithTransaction(context.Background(), func(ctx context.Context, tx any) error {
		return repo.Save(ctx, tx, order)
	})
	if err != nil {
		t.Fatalf("Save: %v", err)
	}

	found, err := repo.FindByID(context.Background(), order.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}

	if found.ID != order.ID || found.CustomerID != order.CustomerID || found.Status != order.Status {
		t.Fatalf("round-tripped order mismatch: got %+v, want %+v", found, order)
	}
	if found.Total.Cents() != order.Total.Cents() {
		t.Fatalf("total mismatch: got %d, want %d", found.Total.Cents(), order.Total.Cents())
	}
	if len(found.Items) != 1 || found.Items[0].SKU != "SKU-1" || found.Items[0].Quantity != 2 {
		t.Fatalf("items mismatch: got %+v", found.Items)
	}
}

func TestOrderRepositoryFindByIDNotFound(t *testing.T) {
	pool := testPool(t)
	repo := postgres.NewOrderRepository(pool)

	_, err := repo.FindByID(context.Background(), uuid.New())
	if err != ports.ErrOrderNotFound {
		t.Fatalf("got %v, want ports.ErrOrderNotFound", err)
	}
}

func TestOrderRepositorySaveIsUpsertOnStatus(t *testing.T) {
	pool := testPool(t)
	repo := postgres.NewOrderRepository(pool)
	order := newTestOrder(t)

	err := repo.WithTransaction(context.Background(), func(ctx context.Context, tx any) error {
		return repo.Save(ctx, tx, order)
	})
	if err != nil {
		t.Fatalf("first Save: %v", err)
	}

	if err := order.Confirm(); err != nil {
		t.Fatalf("Confirm: %v", err)
	}

	err = repo.WithTransaction(context.Background(), func(ctx context.Context, tx any) error {
		return repo.Save(ctx, tx, order)
	})
	if err != nil {
		t.Fatalf("second Save: %v", err)
	}

	found, err := repo.FindByID(context.Background(), order.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if found.Status != domain.StatusConfirmed {
		t.Fatalf("status after re-save: got %s, want %s", found.Status, domain.StatusConfirmed)
	}
	if len(found.Items) != 1 {
		t.Fatalf("re-saving must not duplicate items via ON CONFLICT DO NOTHING: got %d items", len(found.Items))
	}
}

func TestOutboxWriteFetchUnpublishedMarkPublished(t *testing.T) {
	pool := testPool(t)
	repo := postgres.NewOrderRepository(pool)
	outbox := postgres.NewOutbox(pool)
	order := newTestOrder(t)

	envelope := events.NewEnvelope("OrderCreated", []byte(`{"order_id":"`+order.ID.String()+`"}`), "Order", order.ID.String())

	err := repo.WithTransaction(context.Background(), func(ctx context.Context, tx any) error {
		if err := repo.Save(ctx, tx, order); err != nil {
			return err
		}
		return outbox.Write(ctx, tx, envelope)
	})
	if err != nil {
		t.Fatalf("WithTransaction: %v", err)
	}

	pending, err := outbox.FetchUnpublished(context.Background(), 0)
	if err != nil {
		t.Fatalf("FetchUnpublished: %v", err)
	}
	if len(pending) != 1 || pending[0].ID != envelope.ID {
		t.Fatalf("got %+v, want exactly the written envelope", pending)
	}
	if pending[0].Type != "OrderCreated" || pending[0].AggregateID != order.ID.String() {
		t.Fatalf("fetched envelope fields mismatch: %+v", pending[0])
	}

	if err := outbox.MarkPublished(context.Background(), []uuid.UUID{envelope.ID}); err != nil {
		t.Fatalf("MarkPublished: %v", err)
	}

	pending, err = outbox.FetchUnpublished(context.Background(), 0)
	if err != nil {
		t.Fatalf("FetchUnpublished after publish: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("got %d still-pending events after MarkPublished, want 0", len(pending))
	}
}

func TestWithTransactionRollsBackOnError(t *testing.T) {
	pool := testPool(t)
	repo := postgres.NewOrderRepository(pool)
	order := newTestOrder(t)

	boom := context.Canceled
	err := repo.WithTransaction(context.Background(), func(ctx context.Context, tx any) error {
		if err := repo.Save(ctx, tx, order); err != nil {
			return err
		}
		return boom
	})
	if err != boom {
		t.Fatalf("got %v, want the sentinel error to propagate", err)
	}

	_, err = repo.FindByID(context.Background(), order.ID)
	if err != ports.ErrOrderNotFound {
		t.Fatalf("a failed WithTransaction must leave no trace: got %v, want ports.ErrOrderNotFound", err)
	}
}
