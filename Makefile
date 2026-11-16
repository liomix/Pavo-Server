BINARY     := astro-liomix-server
BUILD_DIR  := bin
PKG        := ./...
GO         ?= go
EXE        := $(if $(filter Windows_NT,$(OS)),.exe,)
VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILD_TIME ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS    := -s -w \
	-X main.version=$(VERSION) \
	-X main.commit=$(COMMIT) \
	-X main.buildTime=$(BUILD_TIME)

.PHONY: help run dev build test test-race cover vet lint fmt tidy install-tools clean

help: ## Show the available targets
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

# 本地开发：development 下 DATABASE_URL 默认指向 localhost 的 Blog 库，
# 密码由 pgpass 提供（%APPDATA%\postgresql\pgpass.conf，与 psql 共用）。
# 这里只额外补一个审核口令，方便把刚发的评论审过。
ADMIN_TOKEN ?= dev-admin-token-0123456789

# 集成用例只在 development 下连开发库；不给这个变量，make test 会静默 skip 掉它们
APP_ENV ?= development

# 热重载：改任何 .go / 模板 / 迁移都会重编译并重启（配置见 .air.toml）。
# 没装 air 就退回 go run —— 命令照样能用，只是要自己重启。
run: ## Run with hot reload (air, falls back to go run)
	@if command -v air >/dev/null 2>&1; then \
		echo "→ air：改代码自动重启，Ctrl+C 退出"; \
		APP_ENV=$(APP_ENV) air; \
	else \
		echo "→ air 未安装，回退 go run（make install-tools 安装）"; \
		APP_ENV=$(APP_ENV) $(GO) run ./cmd/server; \
	fi

install-tools: ## Install dev tools (air hot reload)
	$(GO) install github.com/air-verse/air@latest
	@echo "→ air 已装到 GOPATH/bin，确认它在 PATH 里"

dev: ## Run with a local admin token (development only)
	ADMIN_TOKEN=$(ADMIN_TOKEN) \
	$(GO) run ./cmd/server

build: ## Compile the server into bin/
	@mkdir -p $(BUILD_DIR)
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY)$(EXE) ./cmd/server

# 集成用例直接用开发库：每个用例在自己的事务里跑、结束时回滚，所以这里没有
# 单独的测试库，也不需要清理脚本。库没起来或 APP_ENV 不是 development 时这些
# 用例会 skip，剩下的单元测试照常跑。
test: ## Run the test suite (integration cases need APP_ENV=development)
	APP_ENV=$(APP_ENV) $(GO) test -count=1 $(PKG)

test-race: ## Run the test suite under the race detector (needs cgo on Windows)
	$(GO) test -race -count=1 $(PKG)

cover: ## Write coverage.out and coverage.html
	$(GO) test -count=1 -covermode=atomic -coverprofile=coverage.out $(PKG)
	$(GO) tool cover -func=coverage.out | tail -1
	$(GO) tool cover -html=coverage.out -o coverage.html

vet: ## Run go vet
	$(GO) vet $(PKG)

lint: ## Run golangci-lint
	golangci-lint run

fmt: ## Format the tree
	gofmt -l -w .

tidy: ## Sync go.mod and go.sum
	$(GO) mod tidy

clean: ## Remove build and coverage artefacts
	rm -rf $(BUILD_DIR) tmp coverage.out coverage.html
