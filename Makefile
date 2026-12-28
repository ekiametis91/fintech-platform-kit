MODULES := pkg/money pkg/observability pkg/resilience pkg/concurrency pkg/events pkg/auth pkg/apierrors pkg/broker/kafka pkg/saga services/example-orders services/wallet-ledger

.PHONY: build test vet fmt fmt-check tidy ci tf-fmt-check tf-validate proto-lint proto-breaking proto-go proto-ts

# Every target loops over each module with GOWORK=off: the one way this
# kit is known to build correctly on every Go toolchain (see README,
# "Developing across every module at once"), and exactly how CI runs it.

build:
	@for m in $(MODULES); do \
		echo "==> build $$m"; \
		(cd $$m && GOWORK=off go build ./...) || exit 1; \
	done

test:
	@for m in $(MODULES); do \
		echo "==> test $$m"; \
		(cd $$m && GOWORK=off go test ./...) || exit 1; \
	done

vet:
	@for m in $(MODULES); do \
		echo "==> vet $$m"; \
		(cd $$m && GOWORK=off go vet ./...) || exit 1; \
	done

fmt:
	gofmt -w pkg/ services/

fmt-check:
	@unformatted="$$(gofmt -l pkg/ services/)"; \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt needed on:"; echo "$$unformatted"; exit 1; \
	fi

tidy:
	@for m in $(MODULES); do \
		echo "==> tidy $$m"; \
		(cd $$m && GOWORK=off go mod tidy) || exit 1; \
	done

tf-fmt-check:
	terraform fmt -check -recursive infra/terraform

tf-validate:
	@for dir in $$(find infra/terraform -mindepth 1 -maxdepth 3 -type d -exec test -e '{}/main.tf' \; -print); do \
		echo "==> validate $$dir"; \
		(cd "$$dir" && terraform init -backend=false -input=false >/dev/null && terraform validate) || exit 1; \
	done

ci: fmt-check vet test build tf-fmt-check tf-validate proto-lint proto-breaking

# proto/ holds the ConnectRPC contract source (ADR 0010): one schema,
# generated Go code straight into each service's own module (no shared
# Go module for generated code — see proto/buf.gen.*-go.yaml's own
# comments), and later, a TypeScript client generated the same way for
# the BFF.
proto-lint:
	cd proto && buf lint

proto-breaking:
	cd proto && buf breaking --against '.git#branch=main,subdir=proto'

proto-go:
	cd proto && buf generate --template buf.gen.orders-go.yaml --path orders/v1 --path common/v1
	cd proto && buf generate --template buf.gen.wallet-go.yaml --path wallet/v1 --path common/v1
	cd proto && buf generate --template buf.gen.orders-wallet-client-go.yaml --path wallet/v1 --path common/v1

# TypeScript client for the BFF (ADR 0012). Run `pnpm install` in
# web/ at least once first, so protoc-gen-es is on PATH via
# web/apps/bff/node_modules/.bin (pnpm keeps a devDependency's bin
# symlink in the package that declared it, not hoisted to the
# workspace root).
proto-ts:
	PATH="$$PATH:$(CURDIR)/web/apps/bff/node_modules/.bin" sh -c 'cd proto && buf generate --template buf.gen.ts.yaml --path orders/v1 --path wallet/v1 --path common/v1'
