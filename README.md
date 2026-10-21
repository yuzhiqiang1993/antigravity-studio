# Antigravity Studio（Go 版）

Antigravity Studio 的 Go + Wails v3 重写版：多账号调度、本地模型反代网关与桌面控制台。

原版为 Kotlin / Compose Desktop（`../antigravity-studio-core`）。本项目目标是同功能、同存储、同视觉，同时把常驻内存与安装包体积降一个量级。

## 技术栈

| 层 | 选型 |
|---|---|
| 桌面壳 | Wails v3（`egoist/mygo` 封装），原生 WebView + 系统托盘 |
| 后端 | Go 1.27，单二进制，无 CGO |
| 反代 | `net/http` + `httputil`，SSE 流式直通 |
| 持久化 | `modernc.org/sqlite`（纯 Go）+ JSON 原子写 |
| 前端 | React 19 + Vite 8 + Tailwind 4 + Zustand 5 + GSAP |

## 目录

```
main.go              应用装配：Store → 账号池 → 代理 → RPC 服务 → 窗口/托盘
pkg/model            实体与契约（账号、配置、日志、路由变体、拓扑相位）
pkg/store            JSON 存储、activity_logs.db、计价目录、用量仓储
pkg/pool             调度策略、熔断、遥测、候选过滤
pkg/proxy            本地反代：路由解析、BYOK 转发、官方透传、SSE 观测
pkg/host             宿主探测/注入收据/切号编排/进程控制/ConnectRPC
pkg/quota            配额抓取 + 后台轮询
pkg/auth             Google OAuth、Claude 筛查、账号唤醒、Token 续期
pkg/session          会话索引、标题提炼与宿主同步
pkg/network          账号级 HTTP 客户端、连接与出站代理测试
pkg/catalog          官方模型目录注入与改写
pkg/service          StudioService（RPC 门面）+ EventBus
frontend/src         7 个主屏、Zustand stores、i18n（中/英）
test/e2e             分层端到端测试（219 用例）
```

## 运行

```bash
# 依赖
go mod download
pnpm --dir frontend install

# 开发（前后端热重载）
wails3 dev

# 仅后端
go build ./...
go test ./pkg/... ./test/...

# 仅前端
pnpm --dir frontend build
pnpm --dir frontend verify     # 纯逻辑回归断言

# 打包
PATH="$HOME/go/bin:$PATH" wails3 package
open bin/antigravity-studio.app
```

## 数据目录（与老版本共享，零迁移）

| 内容 | 路径 |
|---|---|
| 配置 / 账号 / 配额 / 窗口状态 | `~/Library/Application Support/Antigravity Studio/` |
| 宿主接管收据 | `~/Library/Application Support/Antigravity Studio/`（`*-ownership.json`，与 CMP 版共用同一路径） |
| 活动日志 | `~/.gemini/antigravity/activity_logs.db` |
| 会话摘要 | `~/.gemini/antigravity/conversation_summaries.db` |
| 会话产物 | `~/.gemini/antigravity/brain/<sessionId>/` |

Windows 对应 `%APPDATA%\Antigravity Studio\`；可用 `ANTIGRAVITY_STUDIO_CONFIG_PATH` / `ANTIGRAVITY_STUDIO_HOME` 覆盖。

## 默认端口

| 版本 | 默认端口 | 配置字段 |
|---|---|---|
| Go 版（本项目） | `127.0.0.1:8345` | `go_proxy_port` |
| CMP 版（Kotlin，参考实现） | `127.0.0.1:8323` | `proxy_port` |

两版共享同一数据目录但使用**不同端口与不同实例锁**（`app.lock` / `app-go.lock`），
且 Bundle ID 不同（`...studio` / `...studio.go`），因此可以同时运行。
端口被占用时各自向后顺延（最多 20 个）。健康检查：`GET /health`。

> ⚠️ 宿主接管（向 IDE / CLI 写入代理配置）与系统凭据注入是**全局副作用**，
> 建议只让一个版本执行，否则两版会互相覆盖。

## 文档

架构设计、模块规格、迁移计划与交接文档保留在本地，不随仓库分发；使用与构建说明以本 README 为准。

## 开发约定

- 用户可见数据必须来自真实链路：上游响应或本地数据库字段。禁止硬编码兜底值。
- 新增 RPC 后重新生成前端绑定（`frontend/src/mygo.ts` 为生成文件，勿手改）。
- 测试使用沙箱路径：`store.NewAppDataPaths(t.TempDir())`。
- 涉及并发的改动需通过 `go test -race`。
