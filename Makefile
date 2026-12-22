# NetBar monorepo — common tasks.
# Go workspace (go.work) ties all 13 modules together; each module has its own go.mod.

GO ?= go
SERVER_MODULES := 3zy-server/common 3zy-server/portal 3zy-server/billing \
                  3zy-server/shop 3zy-server/clientmgr 3zy-server/game \
                  3zy-server/audit 3zy-server/ops 3zy-server/layer3
CLIENT_MODULES := 3zy-client/guardian 3zy-client/ui 3zy-client/patcher
CASHIER_MODULES := 3zy-cashier
SPIDER_MODULES := tools/idcspider
TOOLS_MODULES := tools/icongen
ALL_MODULES := $(SERVER_MODULES) $(CLIENT_MODULES) $(CASHIER_MODULES) IDC $(SPIDER_MODULES) $(TOOLS_MODULES)

.PHONY: help sync build build-server build-client build-cashier build-idc build-spider test tidy clean icons icons-preview

help:
	@echo "Targets:"
	@echo "  make sync          - sync the Go workspace"
	@echo "  make build         - build every Go module"
	@echo "  make build-server  - build server modules only"
	@echo "  make build-client  - build client modules only"
	@echo "  make build-idc     - build IDC module"
	@echo "  make build-spider  - build idcspider module"
	@echo "  make icons         - regenerate per-app icons (ruby/royal/slate/amber) from tools/icongen"
	@echo "  make icons-preview - render all color-theme previews to docs/icon-themes/"
	@echo "  make test          - run go test across all modules"
	@echo "  make tidy          - go mod tidy in every module"
	@echo "  make clean         - remove local build/data artifacts"

sync:
	$(GO) work sync

icons:
	@echo "==> icons (per-app themes)"; (cd tools/icongen && $(GO) run . -sync-apps)

icons-preview:
	@echo "==> icons-preview"; (cd tools/icongen && $(GO) run . -preview-all -out ../../docs/icon-themes)

build: $(addprefix build-,server client cashier idc spider)

build-server:
	@for m in $(SERVER_MODULES); do echo "==> $$m"; (cd $$m && $(GO) build ./...) || exit 1; done

build-client:
	@for m in $(CLIENT_MODULES); do echo "==> $$m"; (cd $$m && $(GO) build ./...) || exit 1; done

build-cashier:
	@for m in $(CASHIER_MODULES); do echo "==> $$m"; (cd $$m && $(GO) build ./...) || exit 1; done

build-idc:
	@echo "==> IDC"; (cd IDC && $(GO) build ./...)

build-spider:
	@echo "==> idcspider"; (cd tools/idcspider && $(GO) build ./...)

test:
	@for m in $(ALL_MODULES); do echo "==> $$m"; (cd $$m && $(GO) test ./...) || exit 1; done

tidy:
	@for m in $(ALL_MODULES); do echo "==> $$m"; (cd $$m && $(GO) mod tidy) || exit 1; done

clean:
	@find . -type d \( -name bin -o -name cache -o -name dist \) -not -path '*/node_modules/*' -exec rm -rf {} + 2>/dev/null || true
	@echo "cleaned"
