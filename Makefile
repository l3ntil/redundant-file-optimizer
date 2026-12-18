.DEFAULT_GOAL := build-dev

include hack/tools.mk

BIN_DIR := ./bin

.PHONY: clean
clean:
	@rm -rf $(TOOLS_DIR)
	@rm -rf $(BIN_DIR)

.PHONY: build-dev
build-dev:
	@go build -o $(BIN_DIR)/redundant-file-optimizer

.PHONY: format
format:
	@go fmt ./...

.PHONY: test
test:
	@go test ./...

.PHONY: tidy
tidy:
	@go mod tidy

.PHONY: lint
lint: $(STATICCHECK)
	go vet ./...
	$(STATICCHECK) ./...
	@test -z "$$(gofmt -l main.go smoke_test.go pkg version)"

.PHONY: bench
bench:
	@go test -run='^$$' -bench=. -benchmem ./pkg/optimizer
