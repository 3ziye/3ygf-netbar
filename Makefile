# 三叶芽单仓库 — 通用构建任务
# Go workspace（go.work）统一管理全部 Go 模块；每个模块独立维护 go.mod。

GO ?= go
IDC_MODULES := y-IDC
COMMON_MODULES := common/go
SERVER_MODULES := y-server/portal-ui y-server/cashierd y-server/clientmgrd y-server/plugind
LAYER_MODULES := y-server/resource-layer3d y-server/disklessd
CLIENT_MODULES := y-client/nbclient/c-guardian y-client/nbclient/c-patcher y-client/nbclient/c-diskless y-client/nbclient/c-ui
CASHIER_MODULES := y-client/cashier y-client/cashier/ui
TOOLS_MODULES := tools/idcspider tools/icongen tools/winres
AUX_MODULES := tools/testdata tools/uisnap
ALL_MODULES := $(IDC_MODULES) $(COMMON_MODULES) $(SERVER_MODULES) $(LAYER_MODULES) \
               $(CLIENT_MODULES) $(CASHIER_MODULES) $(TOOLS_MODULES) $(AUX_MODULES)

.PHONY: help sync build build-idc build-server build-client build-cashier build-layer build-tools test check-config check-version package e2e tidy clean icons icons-preview icons-banner readme-images

help:
	@echo "可用任务："
	@echo "  make sync          - 同步 Go workspace"
	@echo "  make build         - 编译全部 Go 模块（当前系统/架构）"
	@echo "  make build-idc     - 编译 IDC 模块（y-IDC）"
	@echo "  make build-server  - 仅编译服务端模块"
	@echo "  make build-client  - 仅编译顾客客户端模块（守护程序、补丁通道、无盘代理、界面）"
	@echo "  make build-cashier - 编译收银端模块"
	@echo "  make build-layer   - 编译游戏更新与无盘模块"
	@echo "  make build-tools   - 编译 idcspider、icongen、winres"
	@echo "  make test          - 对全部模块执行 go test"
	@echo "  make check-config  - 校验配置单一事实源（spec、各端 JSON/Go 默认值、docs/PORTS.md 与示例端口）"
	@echo "  make check-version - 校验各工程 VERSION 与 rc/info.json、wails.yaml、package.json、mobile src/config.ts 一致"
	@echo "  make package       - 打包全部分发层到 dist/（scripts/package.sh，可选 TARGET_OS/GOARCH）"
	@echo "  make e2e           - 执行端到端测试（scripts/e2e.sh）"
	@echo "  make tidy          - 对全部模块执行 go mod tidy"
	@echo "  make icons         - 从 tools/icongen 重新生成各应用图标"
	@echo "  make icons-preview - 生成全部配色预览到 tools/icongen/icon-themes/"
	@echo "  make icons-banner  - 生成三叶芽 README 横幅到 docs/images/banner.png"
	@echo "  make readme-images - 生成 README 界面截图与连接拓扑 GIF 到 docs/images/"
	@echo "  make clean         - 清理本地构建与数据产物"

sync:
	$(GO) work sync

icons:
	@echo "==> icons (per-app themes)"; (cd tools/icongen && $(GO) run . -sync-apps)

icons-preview:
	@echo "==> icons-preview"; (cd tools/icongen && $(GO) run . -preview-all)

icons-banner:
	@echo "==> icons-banner"; (cd tools/icongen && $(GO) run . -banner)

readme-images:
	bash scripts/readme-images.sh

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

check-config:
	$(GO) run ./common/go/cmd/configcheck

check-version:
	bash scripts/check-versions.sh

package:
	bash scripts/package.sh

e2e:
	bash scripts/e2e.sh

tidy:
	@for m in $(ALL_MODULES); do echo "==> $$m"; (cd $$m && $(GO) mod tidy) || exit 1; done

clean:
	@find . -type d \( -name bin -o -name cache -o -name dist \) -not -path '*/node_modules/*' -not -path './y-IDC/web/dist*' -exec rm -rf {} + 2>/dev/null || true
	@echo "cleaned"
