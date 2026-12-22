# NetBar monorepo — common tasks.
# Go workspace (go.work) ties all 13 modules together; each module has its own go.mod.

GO ?= go
IDC_MODULES := 3zy-IDC
SERVER_MODULES := 3zy-server/common 3zy-server/portal 3zy-server/billing 3zy-server/clientmgr
CLIENT_MODULES := 3zy-client/guardian 3zy-client/patcher
CASHIER_MODULES := 3zy-cashier
LAYER_MODULES := 3zy-layer3 3zy-diskless
TOOLS_MODULES := tools/idcspider tools/icongen tools/winres
ALL_MODULES := $(IDC_MODULES) $(SERVER_MODULES) $(CLIENT_MODULES) $(CASHIER_MODULES) $(LAYER_MODULES) $(TOOLS_MODULES)

.PHONY: help sync build build-idc build-server build-client build-cashier build-layer build-tools test package e2e tidy clean icons icons-preview

help:
	@echo "Targets:"
	@echo "  make sync          - sync the Go workspace"
	@echo "  make build         - build every Go module (host OS/ARCH)"
	@echo "  make build-idc     - build the IDC module (3zy-IDC)"
	@echo "  make build-server  - build server modules only"
	@echo "  make build-client  - build client modules only (guardian, patcher)"
	@echo "  make build-cashier - build the cashier module"
	@echo "  make build-layer   - build layer3 + diskless"
	@echo "  make build-tools   - build idcspider, icongen, winres"
	@echo "  make test          - run go test across all modules"
	@echo "  make package       - package every tier into dist/ (scripts/package.sh; TARGET_OS/GOARCH selectable)"
	@echo "  make e2e           - run the end-to-end suite (scripts/e2e.sh)"
	@echo "  make tidy          - go mod tidy in every module"
	@echo "  make icons         - regenerate per-app icons (ruby/royal/slate/amber) from tools/icongen"
	@echo "  make icons-preview - render all color-theme previews to docs/icon-themes/"
	@echo "  make clean         - remove local build/data artifacts"

sync:
	$(GO) work sync

icons:
	@echo "==> icons (per-app themes)"; (cd tools/icongen && $(GO) run . -sync-apps)

icons-preview:
	@echo "==> icons-preview"; (cd tools/icongen && $(GO) run . -preview-all -out ../../docs/icon-themes)

build: build-idc build-server build-client build-cashier build-layer build-tools

build-idc:
	@for m in $(IDC_MODULES); do echo "==> $$m"; (cd $$m && $(GO) build ./...) || exit 1; done

build-server:
	@for m in $(SERVER_MODULES); do echo "==> $$m"; (cd $$m && $(GO) build ./...) || exit 1; done

build-client:
	@for m in $(CLIENT_MODULES); do echo "==> $$m"; (cd $$m && $(GO) build ./...) || exit 1; done

build-cashier:
	@for m in $(CASHIER_MODULES); do echo "==> $$m"; (cd $$m && $(GO) build ./...) || exit 1; done

build-layer:
	@for m in $(LAYER_MODULES); do echo "==> $$m"; (cd $$m && $(GO) build ./...) || exit 1; done

build-tools:
	@for m in $(TOOLS_MODULES); do echo "==> $$m"; (cd $$m && $(GO) build ./...) || exit 1; done

test:
	@for m in $(ALL_MODULES); do echo "==> $$m"; (cd $$m && $(GO) test ./...) || exit 1; done

package:
	bash scripts/package.sh

e2e:
	bash scripts/e2e.sh

tidy:
	@for m in $(ALL_MODULES); do echo "==> $$m"; (cd $$m && $(GO) mod tidy) || exit 1; done

clean:
	@find . -type d \( -name bin -o -name cache -o -name dist \) -not -path '*/node_modules/*' -not -path './3zy-IDC/web/dist*' -exec rm -rf {} + 2>/dev/null || true
	@echo "cleaned"
