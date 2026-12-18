TOOLS_DIR := ./.tools
STATICCHECK := $(TOOLS_DIR)/staticcheck

.PHONY: tools
tools: $(STATICCHECK)

$(TOOLS_DIR):
	@mkdir -p $(TOOLS_DIR)

$(STATICCHECK): hack/tools.mk | $(TOOLS_DIR)
	GOBIN="$(abspath $(TOOLS_DIR))" go install honnef.co/go/tools/cmd/staticcheck@v0.7.0
