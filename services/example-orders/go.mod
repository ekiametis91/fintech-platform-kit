module github.com/ekiametis91/fintech-platform-kit/services/example-orders

go 1.26.0

require (
	connectrpc.com/connect v1.21.1
	github.com/alicebob/miniredis/v2 v2.33.0
	github.com/ekiametis91/fintech-platform-kit/pkg/apierrors v0.0.0-00010101000000-000000000000
	github.com/ekiametis91/fintech-platform-kit/pkg/auth v0.0.0
	github.com/ekiametis91/fintech-platform-kit/pkg/concurrency v0.0.0
	github.com/ekiametis91/fintech-platform-kit/pkg/events v0.0.0
	github.com/ekiametis91/fintech-platform-kit/pkg/money v0.0.0
	github.com/ekiametis91/fintech-platform-kit/pkg/observability v0.0.0
	github.com/ekiametis91/fintech-platform-kit/pkg/resilience v0.0.0
	github.com/go-chi/chi/v5 v5.1.0
	github.com/google/uuid v1.6.0
	github.com/redis/go-redis/v9 v9.7.0
	github.com/shopspring/decimal v1.4.0
	go.opentelemetry.io/otel v1.48.0
)

require (
	github.com/klauspost/compress v1.15.9 // indirect
	github.com/pierrec/lz4/v4 v4.1.15 // indirect
	github.com/segmentio/kafka-go v0.4.51 // indirect
)

require (
	github.com/alicebob/gopher-json v0.0.0-20200520072559-a9ecdc9d1d3a // indirect
	github.com/cenkalti/backoff/v4 v4.3.0 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/dgryski/go-rendezvous v0.0.0-20200823014737-9f7001d12a5f // indirect
	github.com/ekiametis91/fintech-platform-kit/pkg/broker/kafka v0.0.0
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/golang-jwt/jwt/v5 v5.2.1 // indirect
	github.com/grpc-ecosystem/grpc-gateway/v2 v2.23.0 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/pgx/v5 v5.14.1
	github.com/jackc/puddle/v2 v2.2.4 // indirect
	github.com/sony/gobreaker/v2 v2.0.0 // indirect
	github.com/yuin/gopher-lua v1.1.1 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace v1.32.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp v1.32.0 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric v1.48.0 // indirect
	go.opentelemetry.io/otel/sdk v1.48.0 // indirect
	go.opentelemetry.io/otel/trace v1.48.0 // indirect
	go.opentelemetry.io/proto/otlp v1.3.1 // indirect
	golang.org/x/net v0.38.0 // indirect
	golang.org/x/sync v0.22.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.41.0 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20241104194629-dd2ea8efbc28 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20241104194629-dd2ea8efbc28 // indirect
	google.golang.org/grpc v1.67.1 // indirect
	google.golang.org/protobuf v1.36.11
)

// These replace directives point each sibling pkg/* module at its local
// directory. go.work already does this for local, multi-module
// development, but this service's go.mod carries its own replace lines
// too, so `go build`/`go test` here are reproducible with GOWORK=off —
// exactly how CI builds a single module, and exactly what a fork of this
// kit's go.work has not yet caught up with still needs.
replace (
	github.com/ekiametis91/fintech-platform-kit/pkg/apierrors => ../../pkg/apierrors
	github.com/ekiametis91/fintech-platform-kit/pkg/auth => ../../pkg/auth
	github.com/ekiametis91/fintech-platform-kit/pkg/concurrency => ../../pkg/concurrency
	github.com/ekiametis91/fintech-platform-kit/pkg/events => ../../pkg/events
	github.com/ekiametis91/fintech-platform-kit/pkg/money => ../../pkg/money
	github.com/ekiametis91/fintech-platform-kit/pkg/observability => ../../pkg/observability
	github.com/ekiametis91/fintech-platform-kit/pkg/resilience => ../../pkg/resilience
)

replace github.com/ekiametis91/fintech-platform-kit/pkg/broker/kafka => ../../pkg/broker/kafka
