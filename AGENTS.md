# Antigravity Studio Core - 项目指南与开发规则

## 1. 项目定位与事实来源

Antigravity Studio Core 是一个单进程桌面网关，为 Antigravity IDE、桌面端、CLI 和 VS Code 插件提供多账号调度、BYOK 模型接入、宿主代理接管、会话管理及本地用量统计。

- **当前架构为 Go + MyGo + React 19**。Kotlin / Compose Multiplatform 已归档，禁止引入 Kotlin、Gradle 或 CMP 代码与依赖。源码中的 CMP 对齐注释仅说明历史兼容关系。
- 项目没有动态插件运行时；协议、调度策略和宿主适配器通过编译期注册与依赖注入扩展。
- 依赖和工具链以 `go.mod`、根目录及 `frontend/package.json`、两份 `bun.lock` 为准；开发与构建以 `Taskfile.yml`、`mygo.config.ts` 和实际脚本为准。
- 修改子系统前先读相关源码；架构边界参考 `docs/架构与扩展.md`，全景背景参考 `docs/architecture_overview.md`（`docs/` 仅本地维护、不入库，远端克隆不存在）。文档中的版本、数量、参数和性能描述可能滞后，冲突时核对当前实现，不照抄历史结论。
- 本文件不维护 RPC / 事件 / 测试文件数量及未经实测的内存、吞吐指标，避免把阶段性统计当成长期约束。

## 2. 当前技术栈

| 层次 | 技术与约定 |
| :--- | :--- |
| 后端 | Go；当前 `go.mod` 声明 `1.27.3` |
| 桌面宿主 | MyGo；当前 Go SDK、CLI 与前端 runtime 均为 `0.7.4`，升级时保持配套；MyGo 0.7 要求 Go ≥ 1.27.3 |
| 前端 | React 19 + TypeScript + Vite 8，使用 Bun 安装依赖与运行脚本 |
| UI | Material Design 3 风格，Tailwind CSS v4、CSS 主题令牌、GSAP / SVG 动效 |
| 状态管理 | 按业务领域划分的 Zustand store |
| IPC | MyGo RPC 与事件；`StudioApi` / `StudioEvents` 封装前端访问 |
| 网络 | 标准库 `net/http`，账号专属 HTTP 客户端与连接池，SSE 增量转发及协议转换 |
| 持久化 | 纯 Go `modernc.org/sqlite`；活动日志采用 WAL，配置、账号和额度快照采用 JSON 原子写入 |
| 发布 | MyGo 打包；专用 release 流程增加前端混淆、Go garble 混淆及产物检查 |

## 3. 目录与职责

```text
├── main.go                 # 组合根、单实例锁、窗口/托盘与退出生命周期
├── mygo.config.ts          # 桌面开发、前端产物、绑定输出与打包配置
├── Taskfile.yml            # 开发、构建、发布和检查入口
├── go.mod / go.sum         # Go 工具链与依赖
├── package.json / bun.lock # 根目录 MyGo CLI 依赖
├── pkg/
│   ├── auth/               # OAuth、令牌续签、凭据自愈与账号唤醒/筛查
│   ├── catalog/            # 官方模型目录抓取、缓存、BYOK 注入与地址改写
│   ├── host/               # 宿主探测、代理接管/恢复、账号与会话同步
│   ├── model/              # 共享数据结构、配置和策略契约
│   ├── network/            # 账号出站代理、客户端复用、服务商目录与连接探测
│   ├── pool/               # 准入、选号、会话亲和、冷却/断路器与结果反馈
│   ├── proxy/              # HTTP 网关、官方转发、BYOK 协议转换与流式观测
│   ├── quota/              # 额度/权限抓取、刷新去重、提交与自动轮询
│   ├── service/            # StudioService RPC 门面、业务编排与事件广播
│   ├── session/            # 宿主会话索引、SQLite/CLI 历史解析与 AI 标题生成
│   ├── store/              # 路径、JSON 状态、SQLite 日志、用量及计价仓储
│   └── update/             # 更新检查、下载、签名/摘要验证与安装
├── frontend/
│   ├── src/
│   │   ├── App.tsx         # 页面切换、全局事件与 UI 宿主
│   │   ├── components/     # 共用组件、弹窗与通知
│   │   ├── screens/        # 总览、账号、模型、会话、用量、日志与设置
│   │   ├── stores/         # 领域状态与异步操作
│   │   ├── ipc/            # StudioApi / StudioEvents 适配层
│   │   ├── mygo.ts         # MyGo 自动生成绑定；契约与注释在 Go 侧维护
│   │   ├── types/          # 前端领域类型
│   │   ├── i18n/           # 中英文文案
│   │   └── theme/          # 主题令牌、调色板与应用逻辑
│   ├── scripts/            # 纯逻辑验证、绑定与发布资源检查
│   └── package.json        # 前端命令与依赖
├── scripts/                # 混淆发布、二进制与依赖年龄检查
├── test/                   # 专项验证与端到端辅助程序
└── docs/                   # 架构与扩展说明（仅本地，不入库）
```

## 4. 核心链路与模块边界

### 启动与关闭

- `main.go` 创建共享 `AppDataPaths`、仓储、账号池、事件总线、代理与 `StudioService`，完成依赖装配后再启动监听和后台任务。
- `StudioService` 构造负责装配，后台任务由 `service.StartStudioService` 显式启动；`EventBus` 只负责通知，不承载调度或持久化业务。
- 关闭顺序为在途会话广播器 → `StudioService` → 代理 → 活动日志仓储。新增 goroutine、ticker、事件监听或网络任务必须接入所属组件的取消与清理流程。
- 关闭主窗口默认隐藏到托盘，不等于退出；保持窗口可见性与后台任务/GC 策略的既有协作，窗口可见时不主动执行全量内存修剪。

### 代理、协议与账号调度

- 官方生成请求由 `proxy` 识别模型和会话，经 `pool` 准入、策略选号，再通过账号客户端访问上游；响应更新在途状态、活动日志及调度反馈。控制面请求有独立处理，不直接套用生成请求的全部行为。
- 现有策略包括故障转移、重置优先、粘性会话与平滑加权轮询。策略通过 `pool.AccountSelector` 注册，按需实现小能力；父子会话解析通过依赖注入提供，`pool` 不直接读取宿主文件。
- **模型族、调度分组和实际额度池是不同维度**。Argon 属于 Gemini 模型族，但独立调度；实际使用独立池还是共享 Gemini 池由账号额度快照决定，不按名称或套餐猜测权限。
- 准入、重试和反馈必须保留模型权限、额度作用域、快照版本及半开探针约束；不能通过单账号、关闭 relay 或重试路径绕过检查。区分额度耗尽、暂时限流、模型拒绝和账号不可用，反馈不得误伤无关模型组或重复结算。
- BYOK 复用 `NeutralRequest` / `NeutralChunk`、`protocolAdapters` 与下游编码器。兼容既有协议的服务商优先增加预设，不在 handler 堆叠服务商专属分支。
- 官方流式转发与 BYOK 协议转换不是同一语义：前者增量转发并观测，后者可能解码再编码，不称为“全链路零拷贝”。

### 额度、宿主与会话

- 手动刷新与后台 `QuotaPoller` 共用 `quota.Refresher`，统一同号在途去重、持久化和成功通知；不要在前端另建自动抓取上游的轮询体系。
- 自动刷新中的活跃账号以网关真实在途会话为依据，不把主号、置顶、宿主登录或历史粘性绑定当成活跃证据。切页、保存配置和应用快照不应重置刷新时钟或触发额外上游刷新。
- 当前仅适配 **Antigravity App、Antigravity CLI、Antigravity IDE、VS Code** 四个宿主；`extension` / `vscode` 是同一宿主的内部别名。未经明确需求不增加其他编辑器或衍生产品适配。进程归属使用精确的可执行文件名与明确的安装路径结构，不以名称子串、工作区参数或 `pgrep -f` 模糊匹配认定宿主；证据不足或冲突时不匹配。
- 宿主能力集中在 `pkg/host/host_registry.go` 注册；接管、恢复与切号复用现有锁、备份及 ownership 收据机制。未知宿主或不支持的操作返回明确错误，不静默成功。
- 会话从各宿主物理目录、索引和数据库聚合，`service` 负责编排，`session` 负责格式解析；读取与回写共用解析规则，不假定全部会话由应用维护的一张主表管理。
- **会话耗时与统计指标口径统一**：中枢（Overview）与活动日志（Activity）等各处的“平均耗时 / 会话耗时”统一以**成功完成的有效会话（`status_code >= 200 AND status_code < 400 AND duration_ms > 0`）**为统计基准。网络中断、限流（429）或报错退出的失败记录计入总请求数与异常数，但不得计入平均会话耗时，防止极短的失败时延拉低真实会话完成时长；秒级耗时指标统一保留 2 位小数展示（`%.2f s` / `.toFixed(2)`），确保多会话累计下的均值波动能够及时、敏锐、精准地呈现。

## 5. 开发约束

1. **极简实干（YAGNI）**：优先复用标准库、现有依赖和注册机制；最小修改解决根因，不为单次需求增加框架、泛化层或顺手重构。
2. **纯 Go 持久化**：SQLite 使用 `modernc.org/sqlite`，不得引入需要 CGO 的持久化依赖。
3. **有界流式处理**：生成流不得整流无界缓存。保持增量写出、必要的 flush、解析缓冲上限、取消与错误传播；异常 EOF 不伪装成正常完成。
4. **原子状态提交**：JSON 状态复用 `WriteFileAtomically`；配置通过 `ConfigStore.Update` 修改草稿，回调中不做网络请求或广播。先持久化成功，再发布内存状态和事件，不让落盘失败表现为更新成功。
5. **复用账号网络策略**：认证、额度与代理请求复用 `network.Registry` 的账号客户端策略和连接池，不另建绕过账号出站配置的客户端；外部请求传递 `context.Context`。
6. **保留安全边界**：网关是本地模型端点而非通用系统 HTTP 代理，默认端口为 `8321`；保留环回监听、Host / Origin 校验与防自环机制。更新下载与安装保留签名和摘要验证，网络失败不得自动降级为不验签。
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
| 生成并检查绑定（先确认工作树差异，无需退出应用） | `task bindings` |
| 针对性后端验证（例：调度包） | `go test ./pkg/pool -count=1 -timeout=180s` |
| 全量 Go 测试 | `task test` |
| 并发核心包 race 检查 | `task test:race` |
| MyGo 与 Go 静态检查 | `task vet` |
| 普通生产安装包 | `task build`（`task package` 为别名；可传 `PLATFORM=darwin/arm64` 等目标） |
| 混淆发布安装包 | `task release PLATFORM=darwin/arm64` |
| 检查新增依赖发布年龄 | `task deps:check-age`（默认 7 天） |

- 前端开发地址由 `mygo.config.ts` 和 `frontend/vite.config.ts` 配合配置，默认为 `127.0.0.1:9245`；不要与模型网关端口混淆。
- 普通 `task build` 不等于混淆发布；`task release` 使用固定版本 garble，要求符合 `go.mod` 的 Go SDK 位于 `GOMODCACHE` 之外，入口为 `scripts/release-build.sh`。仅在明确需要发布产物时执行。
