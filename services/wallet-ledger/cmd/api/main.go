// Command api runs wallet-ledger's HTTP server. With no DATABASE_URL
// set it wires every in-memory adapter, so `go run ./cmd/api` works
// with nothing running at all; with DATABASE_URL set it wires the
// real Postgres adapters, and with ELASTICSEARCH_URL also set it
// wires the real CQRS read side instead of the in-memory one — see
// newDependencies below, the one function that decides.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	connectrpc "connectrpc.com/connect"
	"github.com/ekiametis91/fintech-platform-kit/pkg/auth"
	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/observability"
	"github.com/ekiametis91/fintech-platform-kit/pkg/resilience"
	connectadapter "github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/inbound/connect"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/inbound/connect/gen/wallet/v1/walletv1connect"
	httpadapter "github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/inbound/http"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/elasticsearch"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/postgres"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/usecases"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := observability.NewLogger("wallet-ledger")

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		logger.Error("JWT_SECRET must be set")
		os.Exit(1)
	}
	tokenIssuer, err := auth.NewTokenIssuer([]byte(jwtSecret), "wallet-ledger")
	if err != nil {
		logger.Error("failed to set up token issuer", "error", err)
		os.Exit(1)
	}

	deps, err := newDependencies(context.Background(), logger)
	if err != nil {
		logger.Error("failed to set up storage", "error", err)
		os.Exit(1)
	}

	breaker := resilience.NewBreaker[bool](resilience.BreakerConfig{
		Name:                      "wallet-ledger-fraud-check",
		MaxRequestsHalfOpen:       1,
		OpenTimeout:               30 * time.Second,
		TripOnConsecutiveFailures: 5,
	})

	openWallet := usecases.NewOpenWalletUseCase(deps.wallets, deps.outbox)
	deposit := usecases.NewDepositUseCase(deps.wallets, deps.ledger, deps.outbox, deps.idempotency, logger)
	withdraw := usecases.NewWithdrawUseCase(deps.wallets, deps.ledger, deps.outbox, deps.idempotency, deps.fraudCheck, breaker, resilience.DefaultRetryConfig, logger)
	transfer := usecases.NewTransferUseCase(deps.wallets, deps.ledger, deps.outbox, deps.idempotency, logger)
	getStatement := usecases.NewGetStatementUseCase(deps.ledger)
	searchTransactions := usecases.NewSearchTransactionsUseCase(deps.search)

	handler := httpadapter.NewHandler(openWallet, deposit, withdraw, transfer, getStatement, searchTransactions, logger)

	router := chi.NewRouter()
	handler.Routes(router, auth.Middleware(tokenIssuer))

	// ConnectRPC alongside REST (ADR 0010) — every procedure except
	// OpenWallet requires a token, same split as Routes above.
	connectHandler := connectadapter.NewHandler(openWallet, deposit, withdraw, transfer, getStatement, searchTransactions, logger)
	authInterceptor := connectadapter.AuthInterceptor(tokenIssuer, map[string]bool{
		walletv1connect.WalletServiceDepositProcedure:            true,
		walletv1connect.WalletServiceWithdrawProcedure:           true,
		walletv1connect.WalletServiceTransferProcedure:           true,
		walletv1connect.WalletServiceGetStatementProcedure:       true,
		walletv1connect.WalletServiceSearchTransactionsProcedure: true,
	})
	connectPath, connectHTTPHandler := walletv1connect.NewWalletServiceHandler(connectHandler, connectrpc.WithInterceptors(authInterceptor))
	router.Mount(connectPath, connectHTTPHandler)

	addr := ":8081"
	logger.Info("wallet-ledger listening", "addr", addr)
	if err := http.ListenAndServe(addr, router); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

// dependencies bundles every port this service's use cases need, so
// newDependencies can build them all in one pass and main can wire
// them without a long parameter list.
type dependencies struct {
	wallets     ports.WalletRepository
	ledger      ports.LedgerRepository
	outbox      events.OutboxWriter
	idempotency ports.IdempotencyStore
	search      ports.TransactionSearchRepository
	fraudCheck  ports.FraudCheck
}

// newDependencies is the one place this service decides between its
// in-memory adapters and its real ones — DATABASE_URL gates Postgres
// (wallets, ledger, outbox, idempotency), ELASTICSEARCH_URL
// separately gates the CQRS read side, so a deployment can run
// against real Postgres with the in-memory search fake, or any other
// combination, during a migration.
//
// ports.FraudCheck has no real adapter in this kit at all — it is the
// one port deliberately left as "bring your own", with only the
// in-memory fake wired here, exactly the shape a real integration
// would replace.
func newDependencies(ctx context.Context, logger *slog.Logger) (dependencies, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		logger.Info("DATABASE_URL not set; using in-memory storage")
		return dependencies{
			wallets:     memory.NewWalletRepository(),
			ledger:      memory.NewLedgerRepository(),
			outbox:      events.NewInMemoryOutbox(),
			idempotency: memory.NewIdempotencyStore(),
			search:      newSearchRepository(logger),
			fraudCheck:  memory.NewFraudCheck(0),
		}, nil
	}

	logger.Info("DATABASE_URL set; using Postgres storage")
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return dependencies{}, err
	}
	return dependencies{
		wallets:     postgres.NewWalletRepository(pool),
		ledger:      postgres.NewLedgerRepository(pool),
		outbox:      postgres.NewOutbox(pool),
		idempotency: postgres.NewIdempotencyStore(),
		search:      newSearchRepository(logger),
		fraudCheck:  memory.NewFraudCheck(0),
	}, nil
}

func newSearchRepository(logger *slog.Logger) ports.TransactionSearchRepository {
	esURL := os.Getenv("ELASTICSEARCH_URL")
	if esURL == "" {
		logger.Info("ELASTICSEARCH_URL not set; using in-memory search")
		return memory.NewTransactionSearch()
	}
	logger.Info("ELASTICSEARCH_URL set; using Elasticsearch search", "url", esURL)
	return elasticsearch.NewClient(esURL, "wallet-ledger-transactions")
}
