CURRENT_ARCH := $(shell ./hack/get-go-arch.sh)
CURRENT_OS := $(shell ./hack/get-go-os.sh)

TOOLS_DIR := ./.tools

GOFUMPT := $(TOOLS_DIR)/gofumpt
TOOLS_GOFUMPT_VERSION := 0.7.0
TOOLS_GOFUMPT_URL = https://github.com/mvdan/gofumpt/releases/download/v$(TOOLS_GOFUMPT_VERSION)/gofumpt_v$(TOOLS_GOFUMPT_VERSION)_$(CURRENT_OS)_$(CURRENT_ARCH)

GOLINES := $(TOOLS_DIR)/golines
TOOLS_GOLINES_VERSION := 0.12.2
TOOLS_GOLINES_URL = https://github.com/segmentio/golines/releases/download/v$(TOOLS_GOLINES_VERSION)/golines_$(TOOLS_GOLINES_VERSION)_$(CURRENT_OS)_$(CURRENT_ARCH).tar.gz

GOLANGCI_LINT := $(TOOLS_DIR)/golangci-lint
TOOLS_GOLANGCI_LINT_VERSION := 1.60.3
TOOLS_GOLANGCI_LINT_URL = https://github.com/golangci/golangci-lint/releases/download/v$(TOOLS_GOLANGCI_LINT_VERSION)/golangci-lint-$(TOOLS_GOLANGCI_LINT_VERSION)-$(CURRENT_OS)-$(CURRENT_ARCH).tar.gz

.PHONY: tools
tools: $(GOFUMPT) $(GOLINES) $(GOLANGCI_LINT)

$(TOOLS_DIR):
	@mkdir -p $(TOOLS_DIR)

$(GOFUMPT): $(TOOLS_DIR)
	curl -Ls "$(TOOLS_GOFUMPT_URL)" > "$(GOFUMPT)" && \
		chmod +x "$(GOFUMPT)"

$(GOLINES): $(TOOLS_DIR)
	curl -Ls "$(TOOLS_GOLINES_URL)" | \
		tar -Oxzf - golines_$(TOOLS_GOLINES_VERSION)_$(CURRENT_OS)_$(CURRENT_ARCH)/golines > "$(GOLINES)" && \
		chmod +x "$(GOLINES)"

$(GOLANGCI_LINT): $(TOOLS_DIR)
	curl -Ls "$(TOOLS_GOLANGCI_LINT_URL)" | \
		tar -Oxzf - golangci-lint-$(TOOLS_GOLANGCI_LINT_VERSION)-$(CURRENT_OS)-$(CURRENT_ARCH)/golangci-lint > "$(GOLANGCI_LINT)" && \
		chmod +x "$(GOLANGCI_LINT)"
