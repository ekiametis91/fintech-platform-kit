# Same build-from-repo-root reasoning as services/example-orders/Dockerfile.
#
# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS build
WORKDIR /src

COPY pkg ./pkg
COPY services/wallet-ledger ./services/wallet-ledger
WORKDIR /src/services/wallet-ledger

ENV CGO_ENABLED=0 GOWORK=off
RUN go build -o /out/api ./cmd/api
RUN go build -o /out/relay ./cmd/relay
RUN go build -o /out/projector ./cmd/projector
RUN go build -o /out/reconcile ./cmd/reconcile
RUN go build -o /out/settlement-consumer ./cmd/settlement-consumer

# Five final stages — docker-compose.cqrs.yml's wallet-ledger-api,
# wallet-ledger-relay, wallet-ledger-projector,
# wallet-ledger-reconcile and wallet-ledger-settlement-consumer
# services each pick their own via `target:`, sharing the build stage
# above.
FROM gcr.io/distroless/static-debian12 AS api
COPY --from=build /out/api /api
EXPOSE 8081
ENTRYPOINT ["/api"]

FROM gcr.io/distroless/static-debian12 AS relay
COPY --from=build /out/relay /relay
ENTRYPOINT ["/relay"]

FROM gcr.io/distroless/static-debian12 AS projector
COPY --from=build /out/projector /projector
ENTRYPOINT ["/projector"]

FROM gcr.io/distroless/static-debian12 AS reconcile
COPY --from=build /out/reconcile /reconcile
ENTRYPOINT ["/reconcile"]

FROM gcr.io/distroless/static-debian12 AS settlement-consumer
COPY --from=build /out/settlement-consumer /settlement-consumer
ENTRYPOINT ["/settlement-consumer"]
