# 常用命令。目标只有一个：把「跑起来 / 编译 / 测试」各压成一条命令。
#
#   make run     改完代码自动重编译重启（air）；没装 air 就退回 go run
#   make build   编译到 bin/server，注入版本号与 commit
#   make test    跑全部测试（含连开发库的集成用例）
#
# 写法上刻意只用「一条命令 + make 自己的条件判断」，不写 if/then/fi，也不写
# `VAR=x cmd` 这种前缀赋值 —— Windows 上 make 会把 recipe 交给 cmd.exe 执行，
# POSIX 那套语法会直接报「系统找不到指定的路径」。环境变量一律用 export 传。
#
# 变量都能从命令行覆盖：
#   make build VERSION=v1.2.3
#   make test GOFLAGS=-short

GO         ?= go
PKG        ?= ./...
SERVER_PKG := ./cmd/server
BIN_DIR    ?= bin
BINARY     ?= astro-liomix-server
EXE        := $(if $(filter Windows_NT,$(OS)),.exe,)
BIN        := $(BIN_DIR)/$(BINARY)$(EXE)
GOFLAGS    ?=

# 集成用例只在 development 下连开发库（否则静默 skip）。export 让两种 shell
# 都把变量交给子进程，不必在命令前拼前缀。
export APP_ENV ?= development

# make 的 wildcard 只认正斜杠，而 go env 在 Windows 上返回反斜杠
GOPATH_DIR := $(subst \,/,$(shell $(GO) env GOPATH))
AIR_BIN    := $(GOPATH_DIR)/bin/air$(EXE)

# 版本信息：git 取不到就给占位，不让 recipe 因为取不到而失败
VERSION    ?= $(shell git describe --tags --always --dirty)
COMMIT     ?= $(shell git rev-parse --short HEAD)
# 构建时间用最后一次提交时间：cmd 里的 date 是交互式命令，脚本里调它会卡住
BUILD_TIME ?= $(shell git log -1 --format=%cI)
VERSION    := $(if $(VERSION),$(VERSION),dev)
COMMIT     := $(if $(COMMIT),$(COMMIT),none)
BUILD_TIME := $(if $(BUILD_TIME),$(BUILD_TIME),unknown)
LDFLAGS    := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildTime=$(BUILD_TIME)

# 本地开发：development 下 DATABASE_URL 默认指向 localhost 的 Blog 库，
# 密码由 pgpass 提供（%APPDATA%\postgresql\pgpass.conf，与 psql 共用）。
ADMIN_TOKEN ?= dev-admin-token-0123456789

.PHONY: help run dev build test test-race cover vet lint fmt tidy install-tools clean

# 回显一律用英文：Windows 上 make 把 recipe 交给 cmd.exe，而 cmd 按 GBK 解释
# 命令文本 —— 中文 echo 出来就是乱码。注释和文档保持中文不受影响。
help: ## 列出所有命令
	@echo make run            hot reload (air, falls back to go run)
	@echo make build          compile to $(BIN)
	@echo make test           full test suite (APP_ENV=development)
	@echo make dev            hot reload with a dev admin token
	@echo make test-race      race detector (needs cgo on Windows)
	@echo make cover          coverage -> coverage.out / coverage.html
	@echo make vet            go vet
	@echo make lint           golangci-lint
	@echo make fmt            gofmt -w
	@echo make tidy           go mod tidy
	@echo make install-tools  install air
	@echo make clean          remove bin/ tmp/ and coverage files

# 热重载：改任何 .go / 模板 / 迁移都会重编译并重启（配置见 .air.toml）。
# 有没有 air 在解析阶段就判断掉，recipe 里只剩一条命令。
run: ## 热重载运行
ifeq ($(wildcard $(AIR_BIN)),)
	@echo air not found, falling back to "go run" (make install-tools)
	$(GO) run $(SERVER_PKG)
else
	@echo air: rebuilding on save, Ctrl+C to stop
	$(AIR_BIN)
endif

dev: ## 开发模式 + 本地审核口令
ifeq ($(wildcard $(AIR_BIN)),)
	$(GO) run $(SERVER_PKG)
else
	$(AIR_BIN)
endif

build: ## 编译到 bin/
ifeq ($(wildcard $(BIN_DIR)),)
	mkdir $(BIN_DIR)
endif
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) $(SERVER_PKG)
	@echo built $(BIN)

# 集成用例直接用开发库：每个用例在自己的事务里跑、结束时回滚，所以这里没有
# 单独的测试库，也不需要清理脚本。库没起来时这些用例会 skip（不 fail）。
test: ## 跑测试
	$(GO) test $(GOFLAGS) -count=1 $(PKG)

test-race: ## 竞态检测
	$(GO) test -race -count=1 $(PKG)

cover: ## 覆盖率报告
	$(GO) test -count=1 -covermode=atomic -coverprofile=coverage.out $(PKG)
	$(GO) tool cover -func=coverage.out
	$(GO) tool cover -html=coverage.out -o coverage.html

vet: ## go vet
	$(GO) vet $(PKG)

lint: ## golangci-lint
	golangci-lint run

fmt: ## 格式化
	gofmt -l -w .

tidy: ## 整理依赖
	$(GO) mod tidy

install-tools: ## 安装 air
	$(GO) install github.com/air-verse/air@latest
	@echo air installed into $(GOPATH_DIR)/bin - make sure it is on PATH

# 删除用各平台自己的命令；前缀减号让「本来就没有」不算失败
# 同一件事写两遍、各平台失败的那个用减号忽略：cmd 认 rmdir/del，Git Bash 认 rm。
# 判断 $(OS) 不够 —— Git Bash 里 OS 同样是 Windows_NT，但跑的是 POSIX 命令。
clean: ## 清理产物
	-rm -rf $(BIN_DIR) tmp coverage.out coverage.html
	-rmdir /S /Q $(BIN_DIR)
	-rmdir /S /Q tmp
	-del /Q coverage.out coverage.html
