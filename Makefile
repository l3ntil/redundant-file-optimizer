include hack/tools.mk

BIN_DIR := ./bin

.PHONY: clean
clean:
	@rm -rf $(TOOLS_DIR)
	@rm -rf $(BIN_DIR)

.PHONY: build-dev
build-dev:
	@go build -o $(BIN_DIR)/redunant-file-optimizer

.PHONY: format
format: $(GOLINES) $(GOFUMPT)
	@$(GOLINES) -l -w . && $(GOFUMPT) -l -w .

.PHONY: test
test:
	@go test -v ./...

.PHONY: tidy
tidy:
	@go mod tidy

.PHONY: lint
lint: $(GOLANGCI_LINT)
	$(GOLANGCI_LINT) run \
		--disable gosimple \
		--disable staticcheck \
		--timeout 15m0s
