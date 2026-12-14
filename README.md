# Pavo Server

Pavo 博客的 Go 后端：评论、点赞、站点计数、读者定位、管理员 JSON 接口。数据存 PostgreSQL，表结构由迁移在启动时应用。

## 技术栈基线

- **Go 1.26.1**，`go.mod` 与 `mise.toml` 同版本
- 标准库为主：`net/http`、`log/slog`、`database/sql`、`crypto/rand`
- 唯一第三方依赖 [`jackc/pgx`](https://github.com/jackc/pgx)，经 `database/sql` 使用
- **PostgreSQL 15+**；schema 由 `database/migrations/*.sql` 按编号在启动时应用，不用手工建表
- 工具链走 **mise**（go / air / golangci-lint 版本都钉在 `mise.toml`）
- API 契约：`api/openapi.yaml`（OpenAPI 3.1）
- 结构约定：每个领域模块一个 Go 包；**单文件不超过 1000 行**

## 项目结构

领域模块自包含全部分层，跨模块能力放 `platform`，装配与应用生命周期放 `server`。

```
.
├── database/                   # 库的唯一家
│   ├── migrations/             # 0001…0022，按文件名单调执行
│   ├── pavo.sql                # 迁移应用后的 schema 基线
│   ├── roles.sql               # 最小权限角色脚本
│   └── schema.go               # go:embed + Migrate
├── cmd/server/                 # 唯一入口：起服务，或 `server admin …`
├── internal/
│   ├── comment/                # 评论
│   ├── like/                   # 点赞
│   ├── count/                  # 站点访问量 + 文章阅读量
│   ├── location/               # 读者定位（端口与用例）
│   │   └── amap/               # 高德适配器：客户端 + 映射
│   ├── admin/                  # 管理员：账号、会话、审计查询
│   ├── spam/                   # 反垃圾规则引擎（无网络）
│   ├── server/                 # 装配根 + 跨模块适配器 + 管理命令行
│   └── platform/               # 跨模块底座，不含业务
│       ├── apperr/             # 错误类别与错误码
│       ├── audit/              # 审计日志
│       ├── config/             # 环境变量解析与启动校验
│       ├── cursor/             # 游标分页编解码（全项目共用）
│       ├── httpkit/            # 路由、中间件、JSON、错误映射
│       ├── id/                 # 随机标识符
│       ├── idempotency/        # 幂等键存储
│       ├── mail/               # SMTP 客户端、设置行、异步队列
│       └── postgres/           # 连接池、迁移执行器
├── api/openapi.yaml
├── .env.example                # 全部环境变量与默认值
├── docs/                       # 本机笔记，不进 git
├── mise.toml
└── .golangci.yml
```

模块内统一六件套：`entity.go`（实体与不变量）、`port.go`（依赖的接口）、`service.go`（用例）、`repo_postgres.go`（仓储实现）、`handler_http.go`（路由与 handler）、`payload.go`（请求/响应形状）。

依赖方向单向：`cmd/server` → `internal/server` → 领域模块 → `platform`；模块之间互不引用。

## 启动方式

```bash
# 0. 建库（只需一次；表和索引由服务启动时自动建）
psql -U postgres -c 'CREATE ROLE "Pavo" LOGIN PASSWORD ''<密码>'''
psql -U postgres -c 'CREATE DATABASE pavo OWNER "Pavo"'
#    密码走 pgpass：%APPDATA%\postgresql\pgpass.conf 写 127.0.0.1:5432:*:Pavo:<密码>
#    也可以整串覆盖：DATABASE_URL=postgres://Pavo@127.0.0.1:5432/pavo?sslmode=disable

# 1. 装工具链并启动（默认 :8080；development 不设 DATABASE_URL 就连本机 pavo 库）
mise install
go run ./cmd/server

# 2. 首个管理员（development 会自动建 admin / pavoadmin123，非开发环境需手动创建）
go run ./cmd/server admin create -username owner

# 常用任务
mise run dev     # 热重载（air，盯 .go 与 database/migrations）
mise run build   # 编译到 bin/，注入版本号与 commit
mise run test    # 全部测试
mise run lint    # golangci-lint

# 其他环境必须显式给库地址，否则启动失败
APP_ENV=production DATABASE_URL='postgres://pavo_app:secret@db:5432/pavo?sslmode=disable' go run ./cmd/server
```

健康检查：`GET http://localhost:8080/healthz`。
