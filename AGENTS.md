# Antigravity Studio - 项目指南与开发规则

## 1. 项目定位与事实来源

Antigravity Studio 是一个单进程桌面网关，为 Antigravity IDE、桌面端、CLI 和 VS Code 插件提供多账号调度、BYOK 模型接入、宿主代理接管、会话管理、本地用量统计、加密备份同步及本机 AI 控制面（`studioctl` CLI / stdio MCP）。

- **当前架构为 Go + MyGo + React 19**。禁止引入 Kotlin、Gradle 或 Compose Multiplatform 代码与依赖。读取旧数据和恢复宿主时必须保留已有的格式兼容。
- 项目没有动态插件运行时；协议、调度策略、宿主适配器与同步存储后端通过编译期注册与依赖注入扩展。
- 依赖和工具链以 `go.mod`、根目录及 `frontend/package.json`、两份 `bun.lock` 为准；开发与构建以 `Taskfile.yml`、`mygo.config.ts` 和实际脚本为准。
- 修改子系统前，先按下方目录职责定位负责该行为的包、注册入口与现有测试，再读源码。依赖方向以 [Go 架构门禁](arch_boundary_test.go)和[前端分层与循环依赖门禁](frontend/scripts/check-arch-boundaries.mjs)为准。
- 本文件不维护 RPC / 事件 / 测试文件数量及未经实测的内存、吞吐指标，避免把阶段性统计当成长期约束。

## 2. 当前技术栈

| 层次 | 技术与约定 |
| :--- | :--- |
| 后端 | Go；当前 `go.mod` 声明 `1.27.3` |
| 桌面宿主 | MyGo；当前 Go SDK、CLI 与前端 runtime 均为 `0.7.4`，升级时保持配套；MyGo 0.7 要求 Go ≥ 1.27.3 |
| 前端 | React 19 + TypeScript + Vite 8，使用 Bun 安装依赖与运行脚本 |
| UI | Material Design 3 风格，Tailwind CSS v4、CSS 主题令牌、原生 Web Animations API / SVG 动效 |
| 状态管理 | 按业务领域划分的 Zustand store |
| IPC | MyGo RPC 与事件；`StudioApi` / `StudioEvents` 封装前端访问 |
| 网络 | 标准库 `net/http`，账号专属 HTTP 客户端与连接池，SSE 增量转发及协议转换 |
| 持久化 | 纯 Go `modernc.org/sqlite`；活动日志采用 WAL，配置、账号和额度快照采用 JSON 原子写入 |
| 发布 | 使用锁定的 MyGo 打包；发布入口额外检查安装包、规范公开文件名，清单签名和发布独立执行 |

## 3. 目录与职责

```text
├── main.go                 # 单实例锁、绑定生成与桌面启动入口
├── desktop_app.go          # 依赖装配、窗口/托盘、本地控制面与退出生命周期
├── mygo.config.ts          # 桌面开发、前端产物、绑定输出与打包配置
├── Taskfile.yml            # 开发、构建、发布和检查入口
├── go.mod / go.sum         # Go 工具链与依赖
├── package.json / bun.lock # 根目录 MyGo CLI 依赖
├── cmd/
│   └── studioctl/          # 本机 CLI 与 stdio MCP 命令行入口
├── internal/
│   ├── control/            # 本机令牌鉴权控制面、CLI 命令与 MCP 工具实现
│   ├── tray/               # 系统托盘与悬浮窗控制
│   └── webview/            # WebView 页面状态恢复
├── pkg/
│   ├── auth/               # OAuth、令牌续签、凭据自愈与账号唤醒/筛查
│   ├── auxiliary/          # 上游辅助推理（会话标题生成与提示词优化）
│   ├── catalog/            # 官方模型目录抓取、缓存、BYOK 注入与地址改写
│   ├── host/               # 宿主探测、代理接管/恢复、账号与会话同步
│   ├── jsonwire/           # 有界输入的 JSON 字段索引与协议类型读取
│   ├── limitio/            # 限长读取，区分超限与底层 I/O 错误
│   ├── model/              # 共享数据结构、配置和策略契约
│   ├── network/            # 账号出站代理、客户端复用、服务商目录与连接探测
│   ├── pool/               # 准入、选号、会话亲和、冷却/断路器与结果反馈
│   ├── privatefs/          # 应用日志与更新临时文件的本机权限
│   ├── proxy/              # HTTP 网关、官方转发、BYOK 协议转换与流式观测
│   ├── quota/              # 额度/权限抓取、刷新去重、提交与自动轮询
│   ├── service/            # StudioService RPC 契约转发、事件与生命周期装配
│   │   └── internal/       # 领域编排，依赖方向由 arch_boundary_test.go 约束
│   │       ├── accountmgr/、quotas/、relay/、syncmgr/          # 账号、配额、调度与备份
│   │       ├── assistance/、catalogmgr/、providers/、nodechecks/、netops/ # 辅助推理、目录、服务商与网络诊断
│   │       ├── hostops/、hostroute/、hud/、desktop/、desktopnotify/         # 宿主控制、路由与桌面交互
│   │       ├── sessions/、sessionstate/、pricebook/、reports/     # 会话、计价与用量
│   │       └── controlplane/、settings/、lifecycle/、sysmetrics/、updatemgr/ # 控制面、设置、生命周期、系统指标与更新
│   ├── session/            # 宿主会话索引与 SQLite/CLI 历史解析
│   ├── sqliteutil/         # SQLite 驱动注册、文件 URI 和连接参数
│   ├── store/              # 路径、JSON 状态、SQLite 日志、用量及计价仓储
│   ├── syncvault/          # 账号池与 BYOK 端到端加密备份、合并与多介质后端（Local / iCloud / WebDAV / S3 / GitHub / Gitee）
│   ├── update/             # 更新检查、下载、签名/摘要验证与安装
│   └── usage/              # 跨端用量聚合、会话读取、对账与查询缓存
├── frontend/
│   ├── src/
│   │   ├── App.tsx         # 页面切换、全局事件与 UI 宿主
│   │   ├── components/     # 按职责分层（ui/、layout/、update/、host/、network/、onboarding/、shared/、activity/、icons/、lib/、motion/）
│   │   ├── domain/         # 纯领域逻辑（activity/、host/、model/、network/、quota/、session/、topology/、update/、usage/）
│   │   ├── screens/        # 8 个业务页面（Overview/Accounts/Models/Sessions/Usage/Activity/Backup/Settings），根层仅保留 *Screen.tsx，内部按 hooks/components/dialogs/lib/ 分层
│   │   ├── stores/         # 领域状态与异步操作
│   │   ├── ipc/            # StudioApi / StudioEvents 适配层
│   │   ├── mygo.ts         # MyGo 自动生成绑定；契约与注释在 Go 侧维护
│   │   ├── types/          # 前端领域类型
│   │   ├── i18n/           # 中英文文案（locales/{zh-CN,en-US}/ 分域词典与 index.ts 聚合）
│   │   └── theme/          # 主题令牌、调色板与应用逻辑
│   ├── scripts/            # 纯逻辑验证、绑定、HUD 拼装与发布资源检查
│   └── package.json        # 前端命令与依赖
├── docs/                   # VitePress 在线使用指南站点（独立 docs/package.json 与 docs/bun.lock）
├── img/                    # README 与使用指南引用的界面演示图片
├── CHANGELOG.md            # 面向用户的公开版本变更日志（发布工作流从此提取 Release Notes）
├── scripts/                # 发布打包、格式/体量门禁、更新清单签名与依赖年龄检查
└── test/                   # 专项验证与端到端辅助程序
```

## 4. 核心链路与模块边界

### 启动与关闭

- `main.go` 创建共享 `AppDataPaths`；`desktop_app.go` 的 `newDesktopApp` 装配仓储、账号池、事件总线、代理与 `StudioService`。代理监听和服务后台任务由 `startBackgroundServices` 启动。
- `StudioService` 构造负责装配，后台任务由 `service.StartStudioService` 显式启动；`EventBus` 只负责通知，不承载调度或持久化业务。
- `desktopApp.Close` 先停止主窗口恢复监视并取消定期内存整理，关闭托盘、在途会话广播器、本地控制面和代理，再注销活动日志监听器，关闭并排空日志补全队列。队列消费者仍要调用 `StudioService`，因此在排空后才关闭服务，最后关闭活动日志仓储。新增后台任务必须接入所属组件的取消与清理流程。
- 关闭主窗口默认隐藏到托盘，不等于退出；保持窗口可见性与后台任务/GC 策略的既有协作，窗口可见时不主动执行全量内存修剪。

### 代理、协议与账号调度

- 官方生成请求由 `proxy` 识别模型和会话，经 `pool` 准入、策略选号，再通过账号客户端访问上游；响应更新在途状态、活动日志及调度反馈。控制面请求有独立处理，不直接套用生成请求的全部行为。
- 现有策略包括故障转移、重置优先、粘性会话与平滑加权轮询。策略通过 `pool.AccountSelector` 注册，按需实现小能力；父子会话解析通过依赖注入提供，`pool` 不直接读取宿主文件。
- **统一双额度池模型**：官方配额统一按 `gemini` 与 `claude` 两个模型族/额度池调度（不再区分独立 Argon 桶或独立调度组）；具体模型权限仍由账号额度快照中的精确模型列表与跨套餐同义模型规则决定，不按名称或套餐猜测权限。
- **开启调度时**，准入、重试和反馈必须保留模型权限、额度作用域、快照版本及半开探针约束；单账号和重试路径也必须检查。**关闭调度是退出账号池管理**：仅使用请求宿主的身份直通，不跨账号接力，不执行池准入、策略、探针租约或池反馈，由上游鉴权及校验额度；网关安全边界不变。区分额度耗尽、暂时限流、模型拒绝和账号不可用，反馈不得误伤无关模型组或重复结算。
- **额度紧迫分、效用排序与实际选号不是同一概念**：周分 = 真实剩余比例 × 100 × 86400 / 距重置秒数，5h 分基准为 3600 秒，分母最小 60 秒；综合分 = 5h 分 + 周分 × 1.5。重置优先不直接使用综合分；效用排序的非濒死层统一先比有效周重置时间（缺失/过期置后），再比综合分，不能按比较双方是否缺窗口切换首要排序键。卡片与评分共用真实窗口和最低余量代表桶，不能复制 5h 补造周窗口；前端显示顺序不是实际选号队列。
- 严格准入与健康池的 **5h 与周额度候选门槛**统一使用真实 `RemainingFraction`，严格大于配置阈值，不能用整数展示值替代；1%、2% 是有效配置，仅小于 1 才回退默认 5%。统一准入要求存在至少一个有效配额窗口（周桶与 5h 桶只要存在，均须未禁用、未耗尽且真实余量严格高于阈值），不因上游对满额未消费桶省略 `resetTime` 或重置时刻刚过期而拒之门外。
- BYOK 复用 `NeutralRequest` / `NeutralChunk`、`protocolAdapters` 与下游编码器。兼容既有协议的服务商优先增加预设，不在 handler 堆叠服务商专属分支。
- 官方流式转发与 BYOK 协议转换不是同一语义：前者增量转发并观测，后者可能解码再编码，不称为“全链路零拷贝”。

### 额度、宿主与会话

- 手动刷新与后台 `QuotaPoller` 共用 `quota.Refresher`，统一同号在途去重、持久化和成功通知；不要在前端另建自动抓取上游的轮询体系。
- 自动刷新中的活跃账号以网关真实在途会话为依据，不把主号、置顶、宿主登录或历史粘性绑定当成活跃证据。切页、保存配置和应用快照不应重置刷新时钟或触发额外上游刷新。
- 当前仅适配 **Antigravity App、Antigravity CLI、Antigravity IDE、VS Code** 四个宿主；`extension` / `vscode` 是同一宿主的内部别名。未经明确需求不增加其他编辑器或衍生产品适配。进程归属使用精确的可执行文件名与明确的安装路径结构，不以名称子串、工作区参数或 `pgrep -f` 模糊匹配认定宿主；证据不足或冲突时不匹配。
- 宿主能力集中在 `pkg/host/host_registry.go` 注册；接管、恢复与切号复用现有锁、备份及 ownership 收据机制。未知宿主或不支持的操作返回明确错误，不静默成功。
- 会话从各宿主物理目录、索引和数据库聚合，`service` 负责编排，`session` 负责格式解析；读取与回写共用解析规则，不假定全部会话由应用维护的一张主表管理。
- **会话耗时与统计指标口径统一**：中枢（Overview）与活动日志（Activity）等各处的“平均耗时 / 会话耗时”统一以**成功完成的有效会话（`status_code >= 200 AND status_code < 400 AND duration_ms > 0`）**为统计基准。网络中断、限流（429）或报错退出的失败记录计入总请求数与异常数，但不得计入平均会话耗时，防止极短的失败时延拉低真实会话完成时长；秒级耗时指标统一保留 2 位小数展示（`%.2f s` / `.toFixed(2)`），确保多会话累计下的均值波动能够及时、敏锐、精准地呈现。

### 本地控制面与加密同步

- **本机 AI 控制面（`internal/control` + `cmd/studioctl`）**：仅通过 `StudioService`、`pkg/model` 与 `pkg/store` 提供能力，不得越层导入内部业务子包。控制面仅监听环回地址，拒绝浏览器 `Origin`，要求持有本机 `0600` 令牌文件访问，且严禁在任何响应、CLI 输出或 MCP 返回体中暴露账号 Access/Refresh Token 或 BYOK API Key。
- **备份与加密同步（`pkg/syncvault`）**：独立负责同步载荷、三方合并、端到端加解密与多存储后端读写，不反向依赖其他业务包；由 `pkg/service` 编排本地状态读写、冲突合并与写前备份回滚。

## 5. 开发约束

1. **极简实干（YAGNI）**：优先复用标准库、现有依赖和注册机制；最小修改解决根因，不为单次需求增加框架、泛化层或顺手重构。
2. **纯 Go 持久化**：SQLite 使用 `modernc.org/sqlite`，不得引入需要 CGO 的持久化依赖。
3. **有界流式处理**：生成流不得整流无界缓存。保持增量写出、必要的 flush、解析缓冲上限、取消与错误传播；异常 EOF 不伪装成正常完成。
4. **原子状态提交**：JSON 状态复用 `WriteFileAtomically`；配置通过 `ConfigStore.Update` 修改草稿，回调中不做网络请求或广播。先持久化成功，再发布内存状态和事件，不让落盘失败表现为更新成功。
5. **复用账号网络策略**：认证、额度与代理请求复用 `network.Registry` 的账号客户端策略和连接池，不另建绕过账号出站配置的客户端；外部请求传递 `context.Context`。
6. **保留安全边界**：网关是本地模型端点而非通用系统 HTTP 代理，默认端口为 `8321`；保留环回监听、Host / Origin 校验与防自环机制。本机控制面同样保留环回监听、拒绝跨域 Origin、0600 令牌校验与凭据脱敏边界。更新下载与安装保留签名和摘要验证，网络失败不得自动降级为不验签。
7. **IPC 同步维护**：修改 RPC / JSON 契约时同步检查 `pkg/service`、`frontend/src/mygo.ts`、`frontend/src/ipc` 和相关类型/调用方。`mygo.ts` 是生成文件，方法、类型和注释在 Go 侧维护，前端适配放在 `ipc`，不要手工补生成文件。`main.go` 的 `MYGO_GENERATE` 分支仅注册服务与事件，必须早于单实例锁、用户存储和后台任务初始化，因此生成无需退出运行中的应用。执行 `task bindings` 前检查已有改动，执行后审查差异；`check:bindings` 不能替代字段和类型核对。
8. **前端沿用现有模式**：页面通过 `StudioApi` / `StudioEvents` 与后端通信，领域状态放入现有 store，优先细粒度 selector。订阅、定时器与动效必须清理；复用主题令牌、共用控件及中英文文案体系，避免在页面重复派生调度和额度规则。
9. **路径与用户数据隔离**：路径统一由 `AppDataPaths` 解析，不硬编码开发机目录。应用配置与账号默认位于系统应用数据目录，活动日志库默认位于共享 `~/.gemini/antigravity`，不能假设所有数据都在 `RootDir`。调试与验证使用隔离目录，不改写真实账号、宿主配置或泄露 Token / API Key。
10. **保护现有工作**：以当前工作树为准，保留用户未提交改动；只修改任务相关文件，不批量覆盖绑定、不顺手清理生成物，不擅自提交或发布。

## 6. 测试按需，避免冗余

- **不把新增测试作为每次改动的默认动作**，不为凑覆盖率或形式完整而写测试。
- 优先复用、运行现有测试，必要时扩展已有用例；只有存在明确回归风险、关键业务约束或复杂边界，且现有验证不足时，才新增最少量的高价值测试。
- 避免重复覆盖、机械复述实现、验证显然的赋值或转发逻辑，以及为简单改动搭建大量 mock 或测试框架；不建立“一实现一测试文件”的机械对应结构。
- 文案、样式、配置、文档等低风险改动，采用与风险匹配的构建、静态检查或人工验证即可，不机械补测；也不以此为由擅自删除已有测试。
- 测试和验证使用 `t.TempDir`、`httptest` 或 fake transport 等隔离方式，不访问真实账号、外部服务和用户宿主配置。
- 验证从受影响包或具体脚本开始，再按风险扩大范围；不默认每次全量测试、race、发布构建全部执行。交付时说明实际运行的命令及结果，未运行或受阻要如实说明。

## 7. 常用命令

以下命令均在仓库根目录运行，按任务选择，不是每次修改的必跑清单。

| 用途 | 命令 |
| :--- | :--- |
| 安装根目录与前端依赖 | `task setup` |
| 依赖升级后彻底重装（清理残留 node_modules） | `task setup:clean` |
| 桌面开发 | `task dev`（`task run` 为别名） |
| 仅前端开发 | `bun run --cwd frontend dev`（无桌面 IPC 的浏览器环境不能替代桌面验证） |
| 前端类型检查、构建与发布资源检查 | `task frontend:build` |
| 前端现有逻辑验证与绑定检查 | `task frontend:verify` |
| 仅检查 RPC 方法绑定一致性 | `bun run --cwd frontend check:bindings` |
| 拼装或校验 Composer HUD | `bun run --cwd frontend build:hud` / `bun run --cwd frontend check:hud` |
| 生成并检查绑定（先确认工作树差异，无需退出应用） | `task bindings` |
| 检查改动文件的 Go 格式与前端空白 | `node scripts/check-format.mjs` |
| 针对性后端验证（例：调度包） | `go test ./pkg/pool -count=1 -timeout=180s` |
| 生产源码体量（文件最多 540 行、函数含闭包最多 100 行；按物理行计） | `task check:lines`，无需 Task 时运行 `go test ./scripts -run '^TestProductionSourceLines$' -count=1 -v` |
| 全量 Go 测试（含体量门禁，需先安装前端依赖） | `task test` |
| 并发核心包 race 检查 | `task test:race` |
| MyGo 与 Go 静态检查 | `task vet` |
| 普通生产安装包 | `task build`（`task package` 为别名；可传 `PLATFORM=darwin/arm64` 等目标） |
| 校验并命名发布安装包（不签更新清单、不上传） | `task release PLATFORM=darwin/arm64` |
| 检查新增依赖发布年龄 | `task deps:check-age`（默认 7 天） |

- 前端开发地址由 `mygo.config.ts` 和 `frontend/vite.config.ts` 配合配置，默认为 `127.0.0.1:9245`；不要与模型网关端口混淆。
- `task build` 与 `task release` 均使用根锁文件里的 MyGo CLI 和同一个前端生产构建。后者从 `scripts/release-build.sh` 进入，在 macOS/Linux 上检查 HUD、版本、RPC/JSON、安装包与可执行文件，然后规范公开资产名称。安装依赖使用 Bun 1.3.14 和两份冻结锁文件；本地构建不需要更新私钥。
- 打包成功不等于可发布更新。保持 `.github/workflows/release.yml` 的公开资产白名单、清单签名、摘要和回下载校验。不要为验证构建触发该工作流或上传产物。
