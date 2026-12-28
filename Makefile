MODULES := pkg/money pkg/observability pkg/resilience pkg/concurrency pkg/events pkg/auth pkg/apierrors pkg/broker/kafka pkg/saga services/example-orders services/wallet-ledger

.PHONY: build test vet fmt fmt-check tidy ci tf-fmt-check tf-validate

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

ci: fmt-check vet test build tf-fmt-check tf-validate
