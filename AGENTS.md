# Antigravity Studio - 开发规则与约束

Antigravity Studio 是单进程桌面网关（Go + MyGo Native UI），为 Antigravity App / IDE / CLI 和 VS Code 插件提供多账号调度、BYOK 接入、宿主代理接管、会话与用量管理、加密备份同步、外观主题/Composer HUD 扩展及本机 AI 控制面（`studioctl` CLI / stdio MCP）。

- **事实来源**：依赖与版本以 `go.mod`、`package.json`、`docs/package.json` 为准；常用命令看 [Taskfile.yml](Taskfile.yml)，验证矩阵与贡献流程看 [CONTRIBUTING.md](CONTRIBUTING.md)；包依赖以 [arch_boundary_test.go](arch_boundary_test.go) 为准。
- **扩展与兼容**：无动态插件运行时，协议、调度策略、宿主适配器与同步后端通过编译期注册和依赖注入扩展；读取旧数据与恢复宿主须保留已有格式兼容。

## 1. 核心链路与领域不变量

### 生命周期与内存
- `StudioService` 构造只负责装配，后台任务由 `service.StartStudioService` 显式启动；`EventBus` 只发通知，不承载调度或持久化逻辑。
- `desktopApp.Close` 须先停止内存整理、托盘、在途会话广播器、本地控制面与代理，注销活动日志监听并排空日志补全队列，之后再关闭 `StudioService` 和活动日志库；新增后台任务必须接入所属组件的取消与清理流程。
- 托盘创建成功后，普通模式关窗时隐藏主窗口，轻量模式销毁主窗口并保留后台服务。托盘创建失败时，关闭主窗口会退出应用，避免留下无法恢复的后台进程。
- 主窗口或任一托盘浮窗可见时，跳过主动全量内存修剪。常规与轻量模式的 Go 内存软上限由 [gc_profile.go](pkg/service/internal/sysmetrics/gc_profile.go) 管理。评估进程内存时单独记录系统测量值。

### 代理、协议与账号调度
- **统一双额度池**：官方配额统一按 `gemini` 与 `claude` 两个模型族/额度池调度；具体模型权限以额度快照的精确模型列表与跨套餐同义模型规则为准，不按名称或套餐猜测。
- **开启调度 vs 关闭调度**：开启调度时，准入、重试与反馈（含单账号与重试路径）必须保留模型权限、额度作用域、快照版本与半开探针约束，区分额度耗尽、暂时限流、模型拒绝与账号不可用，不得误伤无关模型组或重复结算；父子会话解析通过依赖注入提供，`pool` 不直读宿主文件。关闭调度即退出账号池管理，仅以宿主身份直通，不跨号接力，不执行池准入、策略、探针租约或池反馈（网关安全边界不变）。
- **配额准入与评分口径**：5h 与周额度候选门槛统一使用真实 `RemainingFraction` 严格大于配置阈值（不得用整数展示值替代；1%、2% 有效，仅 `< 1` 回退默认 5%）；准入要求至少存在一个有效窗口，且已存在的周桶与 5h 桶均未禁用、未耗尽并严格高于阈值，不因满额省略 `resetTime` 或重置时刻刚过期而拒入。
- **紧迫分与排序分离**：周分 = 剩余比例 × 100 × 86400 / max(距重置秒数, 60)，5h 分基准 3600 秒，综合分 = 5h 分 + 周分 × 1.5。重置优先不直接使用综合分；效用排序非濒死层统一先比有效周重置时间（缺失/过期置后）再比综合分，不按双方是否缺窗口切换首要键；卡片与评分共用真实窗口和最低余量代表桶，不复制 5h 补造周窗口；原生界面的展示顺序不决定调度顺序。
- **BYOK 与流式**：BYOK 复用 `NeutralRequest` / `NeutralChunk`、`protocolAdapters` 与下游编码器，兼容既有协议优先加预设而非在 handler 堆专属分支。生成流不得无界缓存，保持增量写出/flush、解析上限、取消与错误传播，异常 EOF 不伪装为正常完成（官方流式增量转发观测，BYOK 按需解码再编码）。

### 额度、宿主、会话与统计
- 手动刷新与 `QuotaPoller` 共用 `quota.Refresher`（同号去重、持久化与通知），原生界面不另建上游自动轮询。自动刷新中的活跃账号仅以网关真实在途会话为依据，不把主号、置顶、宿主登录或历史粘性绑定当活跃证据；切页、保存配置或应用快照不得重置刷新时钟或触发额外刷新。
- 仅适配 **Antigravity App、Antigravity CLI、Antigravity IDE、VS Code** 四宿主（`extension` / `vscode` 为同一宿主别名），未经明确需求不扩展其他编辑器。宿主能力注册在 `pkg/host/host_registry.go`，复用锁、备份与 ownership 收据，未知宿主或不支持操作返回明确错误；进程归属只认精确可执行文件名与明确安装路径结构，严禁名称子串、工作区参数或 `pgrep -f` 模糊匹配，证据不足或冲突时不匹配。
- 会话从各宿主物理目录、索引和数据库聚合（`service` 编排、`session` 解析，读写共用规则）。
- **套餐额度折算**：按模型池和套餐档位汇总同一时段的有效扣减，用 5 小时额度扣减比例之和除以周额度扣减比例之和。缺少匹配样本时不展示倍数。折算结果仅供统计，选号仍用真实余量。
- **平均耗时统计口径**：Overview 与 Activity 等处的平均/会话耗时统一只统计成功有效会话（`status_code >= 200 AND status_code < 400 AND duration_ms > 0`），失败记录计入总数与异常数但不拉低均值；秒级耗时统一保留 2 位小数（`%.2f s` / `.toFixed(2)`）。

### 安全、控制面、同步与主题
- **网关与更新**：网关是本地模型端点（默认 `8321`）而非通用 HTTP 代理，保留环回监听、Host / Origin 校验与防自环；更新下载与安装保留签名和摘要校验，网络失败不得降级跳过验签。
- **本机控制面**（`internal/control` + `cmd/studioctl`）：仅经 `StudioService`、`pkg/model`、`pkg/store` 暴露能力，环回监听、拒绝浏览器 `Origin`、校验 `0600` 令牌，严禁在响应、CLI 输出或 MCP 返回体中暴露 Access/Refresh Token 或 BYOK API Key。
- **加密同步与主题包**：`pkg/syncvault` 独立负责端到端加密同步与多存储后端读写，不反向依赖其他业务包；`pkg/themes` 负责纯声明式主题/精灵包解析、安全校验与 `.agtheme` 打包（禁止脚本、外链等不安全载荷）；本地状态读写与回滚由 `pkg/service` 编排。

## 2. 开发约束与自动化门禁

1. **硬门禁预警**（改动前即遵守，避免返工）：
   - Go 生产与测试代码禁止 `any` 和空接口 `interface{}`（[arch_boundary_test.go](arch_boundary_test.go)）。
   - 生产源码物理行数上限：单文件 ≤ 540 行、单函数含闭包 ≤ 100 行（`task check:lines`）。
   - Go 包依赖方向、`StudioService` 纯转发门面及循环依赖门禁均锁死为 0 违规。
2. **持久化与网络**：SQLite 仅用纯 Go `modernc.org/sqlite`（禁 CGO）。JSON 状态复用 `WriteFileAtomically`；配置经 `ConfigStore.Update` 修改草稿（回调中不做网络请求或广播），先落盘成功再更新内存与发事件。认证、额度与代理外部请求复用 `network.Registry` 账号客户端策略与连接池，并传递 `context.Context`。
3. **原生事件与 HUD 拼装**：
   - 修改服务接口、事件或 JSON 契约须核对 `pkg/service`、原生界面、托盘与控制面调用方。使用 `go run ./test/e2e/rpcprobe` 校验接口。生成模式必须在单实例锁、存储与后台任务之前退出。
   - Composer HUD 源码位于 `pkg/host/hud/*`，修改后运行 `bun run build:hud` 拼装 `pkg/host/composer_hud.js` 并以 `bun run check:hud` 和 `bun run test:hud` 校验。
4. **原生 UI**：主窗口、托盘与菜单仅使用 MyGo Native UI。默认入口和 `mygo_nowebview` 构建均须可用。服务调用经 `StudioService`，视图通过 `EventBus` 订阅通知。页面隐藏时暂停仅供该页面使用的轮询和扫描，卸载时清理订阅、定时器和动效。十语文案在 `internal/nativeui/locale/messages` 维护，用 `bun run check:i18n` 校验。页面不重复派生调度和额度规则。
5. **路径隔离与工作树保护**：路径统一经 `AppDataPaths` 解析，不硬编码本机路径；配置与账号默认在系统应用数据目录，活动日志库默认在共享 `~/.gemini/antigravity`（不要假设全在 `RootDir`）。调试与验证使用隔离目录，不改写真实账号/宿主配置或泄露凭据；保留当前工作树未提交改动，不批量覆盖生成文件、不擅自提交或触发发布工作流。

## 3. 测试与验证原则

- **按需测试**：不把新增测试作为每次改动的默认动作，不为凑覆盖率或形式完整补测，不建“一实现一测试”机械对应。优先复用和运行现有测试，仅在存在明确回归风险、关键业务约束或复杂边界且现有验证不足时，新增最少高价值用例。
- **低风险匹配与隔离**：文案、样式、配置、文档等改动跑对应的构建、格式或静态检查即可，不机械补测，也不擅自删除已有测试。测试使用 `t.TempDir`、`httptest` 或 fake transport 隔离，不触碰真实账号、外部服务或本机宿主配置。
- **按范围验证**：从受影响包或脚本起步（完整命令见 [Taskfile.yml](Taskfile.yml) 与 [CONTRIBUTING.md](CONTRIBUTING.md)），不默认每次全量测试、race、发布构建全跑；交付时如实说明实跑命令与结果。
- **原生性能回归**：涉及刷新、缓存或回收策略时，按[贡献指南](CONTRIBUTING.md#原生性能验证)区分启动、可见空闲和托盘驻留，核对交互、动效及后台服务。
