# Build with this repo's root as context (docker-compose.yml does this
# for every service) — go.mod's replace directives point at sibling
# pkg/* modules by relative path, so the build needs them in the same
# tree, not just this service's own directory.
#
# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS build
WORKDIR /src

COPY pkg ./pkg
COPY services/example-orders ./services/example-orders
WORKDIR /src/services/example-orders

ENV CGO_ENABLED=0 GOWORK=off
RUN go build -o /out/api ./cmd/api
RUN go build -o /out/relay ./cmd/relay
RUN go build -o /out/settlement-consumer ./cmd/settlement-consumer
RUN go build -o /out/reconcile ./cmd/reconcile

# Four final stages — docker-compose.yml's example-orders-api and
# example-orders-relay, and docker-compose.cqrs.yml's
# example-orders-settlement-consumer and example-orders-reconcile,
# each pick their own via `target:`, sharing the build stage above.
FROM gcr.io/distroless/static-debian12 AS api
COPY --from=build /out/api /api
EXPOSE 8080
ENTRYPOINT ["/api"]

FROM gcr.io/distroless/static-debian12 AS relay
COPY --from=build /out/relay /relay
ENTRYPOINT ["/relay"]

FROM gcr.io/distroless/static-debian12 AS settlement-consumer
COPY --from=build /out/settlement-consumer /settlement-consumer
ENTRYPOINT ["/settlement-consumer"]

FROM gcr.io/distroless/static-debian12 AS reconcile
COPY --from=build /out/reconcile /reconcile
ENTRYPOINT ["/reconcile"]
