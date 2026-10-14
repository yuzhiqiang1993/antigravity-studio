# 更新日志 (CHANGELOG)

本项目遵循 [Semantic Versioning 2.0.0](https://semver.org/lang/zh-CN/) 语义化版本规范。

## [1.11.0] - 2026-10-14

### 🇨🇳 中文

- **模型分类大盘**：支持按 Gemini / Claude 等模型族切换大盘与列表视图，聚焦查看各模型的可用账号与独立额度。
- **活动日志支持子代理检索**：调用日志中为子代理任务添加专属标识，并支持直接搜索“子代理”快速筛选调用记录。
- **展示上游实际响应模型**：日志中常驻展示服务商实际响应的具体模型名称，便于核对真实调度结果。
- **网关运行状态指示**：中枢网关新增运行状态指示灯与提示，实时反映当前调度与执行状态。
- **待机资源占用降低**：降低空闲时的 CPU 与内存开销，窗口最小化时自动休眠，减少设备发热与耗电。
- **账号卡片排版优化**：规整卡片间距与行高，放大核心额度展示，操作按钮点击更轻松。
- **调度栏折叠状态记忆**：记住调度信息栏的折叠状态，在页面间切换时不再自动弹开。
- **修复正式版启动闪退**：解决 Windows 正式版本在部分系统环境下启动闪退的问题。
- **修复用量页面加载卡死**：修复用量统计页面一直卡在骨架屏、无法加载历史数据的问题。
- **修复休眠唤醒后界面卡住**：修复电脑休眠唤醒或窗口切换后，界面动效与计时秒表偶尔停止刷新的问题。
- **修复耗时统计弹窗闪退**：修复查看模型耗时统计弹窗时偶发的界面崩溃问题。

---

### 🌐 English

- **Model Family Views**: Group and filter dashboard and accounts by model family (Gemini, Claude) with dedicated quota tracking.
- **Subagent Activity Log Badges & Search**: Explicit badges for subagent requests in activity logs, with instant keyword filtering via "subagent".
- **Transparent Upstream Models**: Displays actual upstream model names side-by-side with incoming requests in activity logs.
- **Gateway Status Beacon**: Real-time status beacon and indicator tips integrated into the central gateway hub.
- **Lower Standby Resource Usage**: Significantly reduced idle CPU and memory consumption; automatically enters sleep mode when minimized to save battery.
- **Refined Account Cards**: Cleaner card layout with standardized spacing, enlarged quota displays, and persistent toolbar folding across view switches.
- **Fixed Release Startup Crashes**: Resolved Windows release startup crashes caused by bytecode optimization in production builds.
- **Fixed Usage Screen Loading Hang**: Fixed release bytecode issues in the usage aggregator to eliminate infinite skeleton screens on Windows.
- **Fixed Wake-from-Sleep Freeze**: Fixed topology particles, tickers, and elapsed-time counters occasionally freezing after computer sleep or switching windows.
- **Fixed Latency Dialog Crash**: Fixed an occasional UI crash when opening the model latency breakdown dialog.

---

## [1.10.0] - 2026-10-12

### 🇨🇳 中文

- **子代理独立模型配置**：设置中支持为子代理单独指定模型，概览大盘同步新增专属标识，方便区分主会话与后台子任务。
- **调度信息与实时模型更直观**：调度栏不再显示内部代号，直接展示当前调用的真实服务商与模型名称；流式请求处理中即时透出上游实际响应模型，发生故障转移时明确提示切换账号。
- **拓扑信息栏支持折叠**：调度信息栏支持随手折叠并收进贴边手柄，给概览大盘留出更多视野；拓扑快报采用平滑排队轮播，动态更清晰连贯。
- **AI 会话起名**：修改会话标题时，可以直接让 AI 根据聊天内容推荐新名字。
- **会话状态及时恢复**：修复了任务手动停止或网络中断后，会话一直卡在“请求中/执行中”的问题。
- **全局快捷键与凭据安全**：支持全局快捷键，敏感凭据在界面上自动打码脱敏。
- **新增 Magpie 预设**：服务商列表新增 Magpie 本地网关支持，保存配置失败时会明确提示具体出错原因。
- **单实例与退出保护**：强化多实例启动冲突检测与退出清理机制，避免残留后台服务与端口占用。
- **界面降噪与流畅度优化**：清理了大盘中不常用的重复开关与弹窗；统一设置项胶囊单选排版，大幅减少了长时间高频请求下的界面卡顿。

---

### 🌐 English

- **Subagent Customization**: Dedicated model selection for subagents in Settings, complete with badges in the overview dashboard to distinguish sub-tasks from the main conversation.
- **Clearer Routing & Real-Time Models**: The scheduler bar now shows human-readable provider and model names instead of internal identifiers, instantly reveals active upstream models during streaming, and clearly indicates accounts during failovers.
- **Collapsible Topology Panel**: Added a sleek edge handle to collapse the routing bar for more canvas space; topology feeds now transition with smooth FIFO queuing.
- **AI-Suggested Session Titles**: Instantly generate title suggestions based on conversation context when renaming sessions.
- **Reliable Session States**: Fixed an issue where cancelled or interrupted sessions would remain permanently stuck in "in progress".
- **Global Shortcuts & Token Masking**: Added global shortcuts and automatic on-screen token masking for privacy.
- **Magpie Gateway Preset**: Added built-in preset support for Magpie local gateways, with clearer inline error guidance when saving configurations.
- **Single-Instance & Exit Safeguards**: Enhanced multi-instance launch conflict detection and graceful teardown to prevent port contention.
- **UI Polish & Better Fluidity**: Unified settings layout, removed clutter from dashboard controls, and eliminated micro-stutters during heavy streaming.

---

## [1.9.0] - 2026-10-05

### 🇨🇳 中文

- **概览页面顶部改版**：新增路由可视化模块。
- **解除 32MB 请求限制**：大上下文请求不再溢出报错。
- **优化执行状态显示**：细分模型等待与本地工具运行，长任务状态更准确。
- **完善指标统计**：新增单次费用估算，优化首字延迟（TTFT）统计。
- **界面与交互微调**：放大侧边栏字体，统一字阶，弹窗支持 Esc / Enter 等常用快捷键。
- **稳定性修复**：解决正式包偶发启动卡死，修复代理密码更新未同步等问题。

---

### 🌐 English

- **Overview Top Redesign**: Added a live routing visualization module.
- **Removed 32MB Request Limit**: Large-context prompts no longer trigger overflow errors.
- **Improved Status Tracking**: Separated model waiting from local tool runs for clearer progress.
- **Enhanced Metrics**: Added per-request cost estimates and refined TTFT calculations.
- **UI & Shortcut Polish**: Enlarged sidebar font, unified typography, and added dialog keyboard shortcuts.
- **Stability Fixes**: Fixed startup freezes in release builds and resolved proxy credential sync issues.

---

## [1.8.0] - 2026-10-01

### 🇨🇳 中文

- **账号专属出网代理**：支持为指定账号配置独立专属的 SOCKS5 / HTTP 代理通道，流量出口物理隔离，有效规避多账号关联风控；弹窗全面接入新一代界面规范与连通性测试。
- **调度算法与选号顺位升级**：引入双窗口平滑综合打分与对数归一化，自适应优化选号策略；排序菜单直接对齐当前选号顺位，高配额与临期账号调度更均匀合理。
- **配额刷新自适应与长周期配置**：配额自动刷新支持独立自适应唤醒，彻底杜绝多账号并发轮询偶联；新增“不刷新”选项，自定义刷新周期上限拓展至 24 小时。
- **全链路响应性能大幅提升**：全面实施流式内存池化、日志与图表离屏渲染缓存；彻底消除账号呼吸动效对列表的重组穿透，低配设备与大量账号下的操作跟手度显著提升。
- **智能体 Working 活跃度联动**：接入会话转录日志尾部毫秒级状态感知，在智能体调用工具、运行命令与截屏期间持续保持账号跑马灯点亮，并在任务完成时精准平滑淡出。
- **会话与代理稳定性加固**：重构会话清理与批量管理交互；优化长报文与 SSE 旁路解析，完善 429 退避切换逻辑；修复 Windows 环境下特定的用量数据刷新与文件锁问题。
- **macOS 双架构分发恢复**：安装包正式恢复对 macOS Intel (x64) 架构的原生分发支持，全平台覆盖 Apple Silicon 与 Intel 芯片。

---

### 🌐 English

- **Dedicated Account Proxy**: Configure dedicated SOCKS5/HTTP proxies per account for physical IP isolation and anti-association safety, complete with inline connectivity testing.
- **Enhanced Dispatch Scoring & Priority**: Introduces dual-window smooth scoring with logarithmic normalization; sort menus now directly reflect engine selection priority for smoother quota consumption.
- **Adaptive Quota Refresh Intervals**: Decoupled active and background polling intervals to eliminate lock contention; added "Never" option and extended maximum custom interval to 24 hours.
- **Comprehensive Performance Overhaul**: Deployed streaming buffer pooling and off-screen chart rendering; eliminated frame redraw penetrations for fluid desktop interactions under heavy account loads.
- **Agent Working State Synchronizer**: Linked live transcript tail sensing to keep active servicing borders illuminated during local tool/command executions, gracefully fading out on turn completion.
- **Session & Gateway Stability**: Overhauled session cleanup workflow; optimized SSE chunk sniffing with robust 429 backoff switching; fixed Windows-specific usage refresh file locks.
- **Restored macOS Intel (x64) Builds**: Official release matrix now once again provides native DMG installers for both Apple Silicon and Intel Macs.

---

## [1.7.0] - 2026-09-27

### 🇨🇳 中文

- **智能选号与临期冲刺**：升级选号调度策略，引入“临期冲刺”排序，优先消耗即将重置的账号额度；严格隔离不同模型族配额，避免跨模型挤占。
- **账号异常状态清晰透出**：受限或异常账号卡片增加红色边框高亮，支持悬浮查看原始报错与指引弹窗；受限账号自动置后，卡片标签细分额度不足与限流状态。
- **智能接力与切号容灾更平滑**：遭遇 429 限流时支持原地退避重试与冷却自愈；优化 403 异常冷却隔离与切号静默容灾，大幅降低调用中断几率。
- **AI 会话标题与长文本解析**：升级会话标题提炼引擎，生成更自然、精准的会话命名；修复长文本请求下模型误识别上下文的问题。
- **桌面端交互与系统适配**：macOS 菜单栏托盘图标自适应深浅色模式；稳定卡片展示顺序消除切页抖动；优化 Windows 系统交互与宿主启动兼容性。

---

### 🌐 English

- **Smart Scheduling & Sprint Priority**: Overhauled account selection with sprint priority for expiring quotas; partitioned quota usage across model families to prevent cross-model contention.
- **Restricted Account Visual Guidance**: Highlighted restricted and errored accounts with red borders, error hover tooltips, and action guides; automatically deprioritized restricted accounts.
- **Resilient Smart Relay & Failover**: Added in-place backoff retry and self-healing for 429 rate limits; refined 403 cooldown isolation and silent failover for smooth switching.
- **Enhanced AI Session Titles**: Upgraded session title summarization for more natural, concise naming; fixed prompt payload confusion in long-context requests.
- **UI Polish & System Adaptations**: Adaptive monochrome macOS tray icon supporting dark/light mode; stabilized card order to eliminate repositioning jitter; improved Windows host lifecycle compatibility.

---

## [1.6.0] - 2026-09-24

### 🇨🇳 中文

- **支持 VS Code 插件接入**：支持托管 VS Code 扩展的代理转发，切换账号时联动重启。
- **子代理账号继承**：子任务/子代理自动继承主会话账号，不再额外占用账号池配额。
- **Claude 可用性指示**：检测各账号对 Claude 模型的支持情况，用红绿状态灯直观展示并优先调度。
- **调度体验与卡片优化**：正在调用的账号置顶并展示顺时针流光动效，解决会话结束后卡片位置跳变问题。
- **会话与标题体验**：会话列表细化区分编辑器来源，优化 AI 提炼标题的响应速度与准确度。
- **安全与稳定性加固**：严格校验本地 Origin 防网页跨域探测，修复偶发的并发竞争与 429 误报。

---

### 🌐 English

- **VS Code Extension Support**: Added proxy routing and automatic restart synchronization for VS Code extensions.
- **Subagent Account Inheritance**: Subagents now inherit the parent session's account instead of contending for pool capacity.
- **Claude Availability Checks**: Detects Claude model support per account with visual health indicators and priority routing.
- **Queue & Card Improvements**: Actively servicing accounts are pinned with neon borders; fixed unexpected card jumping after sessions finish.
- **Session & Title Enhancements**: Categorizes sessions by editor source and improves AI title generation accuracy.
- **Security & Stability Fixes**: Strict local Origin checks to block untrusted browser probes; resolved concurrency race conditions and spurious 429 errors.

---

## [1.5.0] - 2026-09-19

### 🇨🇳 中文

#### ✨ 核心功能与体验升级
- **宽屏自适应双栏常驻详情**：宽屏视口下调用日志详情面板支持右侧常驻并排展示，无需弹窗遮挡即可快速连贯比对多条请求报文、耗时与指标流。
- **端到端吞吐 (E2E TPS) 与耗时深度拆解**：引入单调时钟 E2E TPS 吞吐度量标准，全面细化排队、首字延迟（TTFT）与 TPOT 生成耗时分布，并提供指标悬停计算口径说明与突发流速过滤。
- **Agent 工具调用与后台辅助任务全感知**：精准识别上下文压缩、终端检测、标题生成、BYOK 流式工具调用等多种 Agent 任务类型，分配专属图文徽章并自动补齐思考 Token 统计。
- **宿主更新横条独立重构与 CLI 候选路径探测**：更新提示重构为立体高光红点轻量横条，解决卡片头部拥挤问题并支持官网直达；CLI 版本探测优先遍历候选绝对路径，解决桌面打包环境下缺失 shell PATH 导致无法采集 CLI 版本的问题。
- **一键强杀宿主进程与状态快照即时感知**：宿主卡片支持一键强杀运行中实例及整棵子进程树；优化进程快照缓存即时失效机制，优先利用 JVM 原生方式高效销毁进程，避免外部 kill 进程频繁 fork 开销。
- **按模型族分池接力与真实 JWT 凭据解析**：账号接力映射支持按模型族独立分组隔离，杜绝跨模型挤占配额；凭据导入支持从真实有效 JWT 提取用户身份并清理遗留假邮箱；大幅优化 Windows 平台切号耗时与命令行参数传递。

#### 🚀 极速性能与内存深度治理
- **JVM 堆与元空间上限压制**：精准约束 MaxMetaspaceSize（128M）与 ReservedCodeCacheSize（64M），压制 macOS 常驻内存占用，开启空闲内存主动归还系统机制。
- **分词器 (Tokenizer) 软引用弹性回收**：词表与分词缓存改用软引用按需复用与弹性回收，防止多模型分词器长时间常驻引发堆积。
- **连接池与后台扫描频率收敛**：OkHttp 连接池配置收敛，内存日志上限收拢至 200 条；降低后台会话与用量扫描频率，对指标流增加防抖，杜绝无意义的 UI 重组。
- **子进程监控统一与防泄漏**：封装 `ProcessCommand` 统一子进程生命周期回收，彻底根除跨平台系统监控下的 Reaper 线程泄漏隐患。
- **代理底层零拷贝秒级透传与堆震荡抑制**：官方请求原生字节头尾嗅探与零拷贝秒级透传，请求体单次连续分配内存避免堆震荡；跨模型切换自动清理不兼容参数，针对 GPT 对齐 `summary_text` 规范并修复思考链多轮截断问题。

---

### 🌐 English

#### ✨ Features & Improvements
- **Dual-Pane Persistent Details on Widescreen**: Activity log details can now be pinned as a persistent right sidebar on widescreen displays, enabling seamless side-by-side inspection and rapid comparison of payloads, timings, and metrics streams without modal obstruction.
- **End-to-End Throughput (E2E TPS) & Latency Breakdown**: Introduced monotonic clock E2E TPS metrics with detailed breakdowns of queuing, Time to First Token (TTFT), and Time Per Output Token (TPOT), complete with hovering calculation tooltips and burst smoothing.
- **Agent Tool Calling & Background Task Awareness**: Accurately detects context compression, terminal checks, title generation, and BYOK streaming tool invocations, annotating them with dedicated badges and backfilling reasoning token counters.
- **Dedicated Host Update Banner & CLI Candidate Probing**: Decoupled version update alerts into an independent slim banner with stereoscopic highlights and official website links; `CliHostManager` iterates candidate absolute paths to reliably detect CLI versions in GUI environments lacking shell `PATH`.
- **One-Click Host Process Termination & Real-Time Snapshot Invalidation**: Added one-click forced process tree termination for running hosts; optimized snapshot cache invalidation and leveraged JVM native process destruction to eliminate external `kill` fork overhead.
- **Model Family Isolated Relay & Real JWT Parsing**: Supported independent relay mappings partitioned by model family to prevent cross-model quota contention; credentials import now parses authentic JWT tokens and purges placeholder emails; significantly improved Windows account switching latency.

#### 🚀 Performance & Deep Memory Governance
- **JVM Heap & Metaspace Footprint Suppression**: Constrained `MaxMetaspaceSize` (128M) and `ReservedCodeCacheSize` (64M) to reduce macOS resident memory footprint, enabling proactive memory release back to the OS.
- **Soft-Referenced Tokenizer Memory Management**: Transitioned tokenizer vocabularies and caches to soft references for elastic garbage collection, preventing heap accumulation from multi-model tokenizers.
- **Connection Pool & Background Scan Throttling**: Tightened OkHttp connection pools, capped in-memory logs to 200 entries, reduced background scan frequencies for sessions and quotas, and debounced metric flows to prevent unnecessary UI recompositions.
- **Unified Child Process Reclamation**: Encapsulated process executions within `ProcessCommand` to guarantee lifecycle cleanup, eliminating Reaper thread leaks across platforms.
- **Zero-Copy Byte-Level Proxying & Heap Shock Prevention**: Streamlined official request forwarding via native byte sniffing and single contiguous buffer allocation; automatically strips incompatible context parameters when switching models, conforms to GPT `summary_text` specifications, and resolves multi-turn reasoning chain truncation.

---

## [1.4.4] - 2026-09-12

### 🇨🇳 中文

#### ✨ 核心功能与体验升级
- **单账号独立出网代理**：支持为不同账号配置独立的 SOCKS5 / HTTP 代理节点；在 Token 刷新、配额轮询与请求转发链路中按账号派发独立连接池，完美支持多网络环境与地区隔离。
- **模型上下文与最大输出必填校验**：服务商管理中引入模型物理上下文与最大输出必填校验，并提供待完善过滤筛选与批量设值工具，杜绝运行时超出窗口报错。
- **上下文窗口容量交互重构**：界面概念统一为「上下文窗口容量」，预设首项归一为「默认」；卡片支持数值与百分比自由输入，精简多余数学公式并移除干扰性推荐徽章。
- **官方原生压缩与自定义策略派生**：支持官方模型原生压缩策略解析（`CASCADE_USE_EXPERIMENT_CHECKPOINTER`）；自定义模型自动按 50% 物理容量与 54% 压缩预备线智能派生策略，保存时自动补齐。
- **架构治理与 Kotlin/JVM 迁移**：共享模块归并迁移为标准 Kotlin/JVM 桌面架构，彻底消除多平台样板代码；统一通过 Koin 注入，提取 `AppLifecycle` 统一管理应用生命周期与资源安全退出。

#### 🛡️ 代理安全与协议稳定性
- **DeepSeek 思维链无损兼容**：完美解析 DeepSeek Responses 的 `reasoning_text` 流式增量与非流式思维链结构，解决 IDE 中思考过程静默丢失的问题。
- **跨协议工具调用 ID 配对与孤立降级**：统一跨协议 Tool Call ID 配对；在出站编码前增加门禁检查，将未匹配到前置调用的孤立结果转为普通文本输入，防止上游返回 400 校验错误。
- **本地代理安全防护升级**：收敛代理端口 CORS 策略，阻断公网网页发起的跨域预检与数据请求；严格校验 Host 请求头，消除 DNS Rebinding 潜在安全隐患。
- **双宿主接力隔离与并发加固**：按宿主账号独立隔离 IDE 与 App 的挂起状态，避免相互误判；放宽并发信号量并增加 120s 超时保护；解绑 8317 端口以支持远程及容器化 CPA。

#### 🚀 性能度量与体验打磨
- **端到端吞吐 (TPS) 单调时钟度量**：引入 RequestTiming 单调时钟，统一基于请求总耗时计算实际输出速率 (TPS)，消除尾包断连推算出的虚假速率；首字节观测合并至首字耗时（TTFT）。
- **日志持久化与队列刷盘一致性**：历史日志切页与清空操作前执行强制 flush 刷盘，消除异步写入队列与数据库分页的时序断层；Room 数据库安全升级至 v3。
- **用量统计与细节修复**：修复占位模型分组和多来源用量重复统计并自动迁移缓存；修复 Token 格式化时整千数误匹配二进制单位（如 640K 误除以 1024 变为 625K）的显示缺陷；优化弹窗加载态按钮对比度。

---

### 🌐 English

#### ✨ Features & Improvements
- **Per-Account Outbound Proxy**: Support configuring dedicated SOCKS5/HTTP proxies per account; isolates connection pools across token renewal, quota polling, and request dispatching.
- **Mandatory Context & Max Output Validation**: Introduced required validation for model physical context and max output limits in provider settings, with filter tools and batch setup.
- **Context Window Capacity UI Overhaul**: Standardized terms to "Context Window Capacity" with "Default" preset; supports flexible token values and percentages, eliminating redundant formulas and recommendation badges.
- **Native Compression & Smart Policy Derivation**: Parses native compression strategies for official models (`CASCADE_USE_EXPERIMENT_CHECKPOINTER`); auto-derives default 50% capacity / 54% reserve threshold policies for custom models.
- **Architecture Migration to Kotlin/JVM**: Consolidated shared module into standard Kotlin/JVM desktop architecture; decoupled lifecycle management with `AppLifecycle` and Koin dependency injection.

#### 🛡️ Proxy Security & Protocol Stability
- **DeepSeek Reasoning Chain Compatibility**: Full support for DeepSeek Responses `reasoning_text` stream deltas and non-streaming thought structures in IDEs.
- **Cross-Protocol Tool Call ID Pairing**: Harmonized tool call ID pairing across protocols with fallback text demotion for orphaned outputs, preventing upstream 400 validation rejections.
- **Hardened Local Proxy Security**: Tightened CORS origin filtering to block untrusted web requests; enforces Host header validation to prevent DNS Rebinding attacks.
- **Dual-Host Relay Isolation**: Separated suspended state tracking between IDE and App hosts; expanded concurrency semaphore with 120s timeout guard; decoupled port 8317 for remote CPA support.

#### 🚀 Performance & Polish
- **Monotonic Request Timing & TPS Metrics**: Integrated RequestTiming monotonic clock to calculate true end-to-end throughput (TPS), eliminating heuristic spikes; unified TTFT metrics.
- **Log Persistence & Flush Guarantees**: Enforces queue flush before pagination and log purges to eliminate database race conditions; bumped Room database to version 3.
- **Usage & Formatting Fixes**: Fixed usage deduplication and placeholder grouping with cache migration; fixed token decimal formatting (e.g. 640K misdivided by 1024 to 625K); improved loading button contrast.

---

## [1.4.3] - 2026-09-11

### 🇨🇳 中文

#### ✨ 核心功能与体验升级
- **Activity 日志 Room KMP 本地持久化**：全面接入 AndroidX Room KMP 与 Bundled SQLite 本地引擎，采用主从表结构分离元数据与请求大报文；依托异步 Channel 与批量事务落盘，确保网络代理转发零阻塞。
- **冷热数据分层与桌面端分页控制**：支持日志冷热分页加载，首屏实时监听活跃流量，历史数据按需查库；新增轻量通透的桌面端翻页交互控制器与加载预热，彻底消除长列表滑动卡顿。
- **调用日志指标补全与 cURL 调试**：调用详情支持一键复制格式化带转义的终端 cURL 命令；补齐 reasoningTokens、首字延迟（firstByteMs）、流式卡顿度量及多账号路由标识；设置页支持 1~30 天自定义保留周期与数据库清理。
- **账号接力控制条 2.0 与跑道居中**：接力策略全面重构并解耦 429 概念，转为纯实时额度与候选号最低阈值驱动；控制条中间跑道全局居中并精简为展示下一顺位待命账号与悬浮提示；规则设置独立为极简配置弹窗。
- **卡片挂起标签拆分与托盘状态联动**：将账号卡片上的宿主身份标签与“挂起”状态彻底拆分为独立标签，分配专属琥珀色徽章；跨平台系统托盘悬停提示（Tooltip）支持动态展示当前接力状态与代跑账号邮箱。

#### 🚀 性能优化与底层加固
- **日志过滤短路算法与零分配扫描**：客户端分类匹配由正则拆分优化为零分配扫描，增加前置短路判断，大幅降低 CPU 占用。
- **大报文异步格式化**：时间格式化复用单例解析器，大体积 JSON 美化排版移至后台调度协程，避免高频请求阻塞 Compose UI 主渲染线程。
- **级联删除与外键安全约束**：数据库外键支持级联删除，新增孤儿报文兜底清理机制与安全流管道重构，消除未初始化状态异常。

---

### 🌐 English

#### ✨ Features & Improvements
- **Activity Log Room KMP Persistence**: Integrated AndroidX Room KMP with Bundled SQLite engine for local logging; uses parent-child relational tables to isolate metadata from payload bodies, leveraging asynchronous channel flushing to ensure zero proxy latency.
- **Hot/Cold Tiered Pagination**: Introduced hot/cold log pagination—page 1 streams live traffic while historical pages query on demand; added a streamlined desktop pagination controller and startup warm-up to eliminate list scrolling lag.
- **Attribution Metrics & cURL Copy**: Added one-click copy for escaped terminal cURL commands; populated reasoningTokens, firstByteMs, streaming latency metrics, and routed account tags; added 1–30 day retention policy settings and database purge tools.
- **Centered Relay Control Bar 2.0**: Overhauled account relay strategy to be strictly quota-driven with candidate minimum balance validation; redesigned centered runway bar showing next-in-line standby account with hover tooltips; separated rules into a focused configuration dialog.
- **Independent Standby Badges & Dynamic Tray Tooltip**: Decoupled host badges from suspended states with a dedicated amber tag; enabled dynamic system tray tooltips reflecting live relay status and active proxy accounts.

#### 🚀 Performance & Infrastructure
- **Zero-Allocation Log Filtering**: Replaced regex client parsing with zero-allocation scanning and short-circuit evaluation, significantly reducing CPU overhead.
- **Asynchronous Payload Formatting**: Reused singleton date-time formatters and moved heavy JSON prettification to background coroutines, preventing UI thread frame drops.
- **Cascade Deletion & Safe Streaming**: Implemented foreign key cascade deletion with orphan payload cleanup and fortified reactive streaming against uninitialized state errors.

---

## [1.4.2] - 2026-09-08

### 🇨🇳 中文

#### ✨ 核心功能与体验升级
- **模型管理独立滚动**：固定模型管理页面顶栏与服务商选择器，模型卡片列表区域独立滚动，避免操作与筛选被遮挡
- **次级文本对比度与侧边栏增强**：调优全套主题次级文本颜色（浅色 Slate-700 / 深色 Slate-300），消除发虚发灰问题；导航栏字重加粗并加深未选中条目，视觉辨识度更佳
- **账号接力状态卡片化**：移除占用顶部空间的独立大看板，将接力运行态微卡片与待命顺位角标直接下沉整合至账号卡片，界面更紧凑清爽
- **用量大盘与图表气泡重构**：独立提取用量走势图悬浮数据气泡（FloatingTrendTooltip），重构用量 KPI 网格与模型排行卡片，排版更具呼吸感

#### 🚀 性能优化与底层加固
- **极速 SSE 单行流解析通道**：构建快速流式解析通道，降低大吞吐量高频流式通信下的对象开销与内存分配
- **价格决议复合多级缓存**：计费决议接入多级缓存，避免高频请求重复计算
- **会话长列表渲染优化**：恢复长列表重组跳过，消除会话扫盘递归与大文本全量分割，列表滑动极致流畅
- **流式工具调用即刻推流**：工具调用（Tool Calls）输出完成后立即向下游透传，不再冗余等待上游流结束
- **并发竞态消除与 Windows 脚本修复**：修复多协程状态流并发更新竞态并将主线程文件 IO 下沉至调度协程；修复 Windows 启动脚本 CRLF 规范换行符

---

### 🌐 English

#### ✨ Features & Improvements
- **Independent Models Scrolling**: Fixed the header and provider tabs on the models screen, allowing the model cards list to scroll independently.
- **Theme Text Contrast & Bold Sidebar**: Enhanced secondary text colors across all themes to eliminate washed-out text; boosted sidebar typography and icon contrast.
- **Embedded Account Relay**: Replaced top banner with embedded relay micro-cards and priority badges directly on account cards for a streamlined layout.
- **Usage Grid & Trend Tooltips**: Decoupled trend chart floating tooltips and refined the KPI overview grid and top models breakdown.

#### 🚀 Performance & Infrastructure
- **Fast SSE Line Streamer**: Streamlined SSE line parsing pipeline to minimize object allocations during heavy streaming.
- **Pricing Multi-Tier Cache**: Introduced compound caching for token pricing resolution to eliminate redundant calculations.
- **Virtualized Session List**: Restored lazy list recomposition skips, eliminating recursive disk scanning and large string splitting.
- **Instant Tool Call Relaying**: Relays tool call outputs immediately without waiting for upstream stream termination.
- **Concurrency & Windows Launcher Fix**: Resolved state flow race conditions, moved main-thread file I/O to background dispatchers, and fixed CRLF line endings in Windows batch launcher.

---

## [1.4.1] - 2026-09-07

### 🇨🇳 中文

#### ✨ 核心功能与体验优化
- **代理层 429 自动换号**：遇到 429 限流时，本地代理自动切换至健康备用账号并原地重试，无需重启客户端；支持按请求来源（IDE / App）独立切换，互不干扰。默认关闭，保持原有使用习惯
- **额度告警前提前换号**：支持设置剩余额度阈值（如 ≤5%），额度耗尽前提前切到备用账号，避免报错中断；支持多个备用号级联接力
- **账号列表排序与实时刷新**：优先置顶当前正在登录的账号，其次展示正在服务与待命的备用号，其他账号正常展示；备用号配额刷新频率与主号保持一致
- **卡片选中边框与徽章优化**：当前登录账号与备用号卡片增加彩色高光选中边框；备用徽章移除表情图标，提升明暗主题下的文字对比度
- **补齐多语言翻译**：修复换号状态栏、待命标签、操作按钮及换号设置弹窗在英文环境下的硬编码中文，支持完整中英文双语
- **调用日志记录出口账号**：日志中新增显示实际响应请求的账号与会话 ID；账号显示遵循全局隐私脱敏设置
- **会话管理秒级响应**：会话重命名与移动工作区支持乐观更新，操作即时生效；卡片增加一键复制会话 ID 与路径功能
- **弹窗与界面细节优化**：换号设置弹窗按宽屏比例重构，避免内容截断；新增轻量级微型开关组件；完善 CI/CD 打包流水线

---

### 🌐 English

#### ✨ Features & Improvements
- **Automatic 429 Failover**: Local proxy automatically switches to a healthy backup account and retries on 429 errors without restarting; separates relay state by client source (IDE vs App). Disabled by default.
- **Preemptive Handover**: Switch to backup accounts before quota runs out (e.g. ≤5%) to prevent rate-limit interruptions; supports multi-account cascade.
- **Account Priority & Sync Refresh**: Prioritizes actively logged-in accounts, followed by serving and standby backup accounts; backup account quotas now refresh at the same active interval as the host.
- **Selection Borders & Clean Badges**: Adds status-colored 1.5dp selection borders to active and backup accounts; polished badge contrast and removed emojis.
- **Complete Localization**: Fixed hardcoded Chinese strings in status banners, standby badges, and configuration dialogs for full English support.
- **Activity Log Attribution**: Displays the routed account and session ID for each request; honors global privacy masking.
- **Optimistic Session Updates**: Instant UI response for session renaming and folder moves; added one-click actions to copy session IDs and paths.
- **UI & Pipeline Polish**: Redesigned relay configuration dialog for widescreen layouts; added lightweight switch component; improved multiplatform release workflow.

---

## [1.4.0] - 2026-09-06

### 🇨🇳 中文

#### ✨ 核心功能与体验升级
- **新增会话管理双栏工作台**：把各个项目的本地会话集中在一处管理，左侧快速切会话，右侧直接看完整的执行轨迹时间线和调用上下文
- **会话标题智能生成与模型自选**：会话标题会自动跟着你的系统语言生成，也可以直接在页面里切换用 Gemini 官方模型来提炼；未登录账号时会贴心提示登录
- **工作区批量迁移与快速定位**：项目换了目录不用慌，现在支持一键批量迁移会话的工作区路径，也补齐了快速在访达/资源管理器中打开对应项目文件夹的操作
- **记住窗口状态与桌面原生通知**：关掉软件能记住窗口的尺寸和上次摆放位置，下次启动自动还原；接入了系统原生桌面通知，耗时任务完成时即时提醒；双击顶部标题栏也能顺畅缩放了
- **界面细节与长列表性能打磨**：全面理顺深浅色模式的配色细节，修掉了几处刺眼的色块；账号管理等长列表加上视口虚拟化，会话和账号再多滑起来也不卡了；顺带调大了用量大盘的核心数字

#### 🐛 稳定性与底层优化
- **超长会话加载与并发写入加固**：长会话改为首尾双向探测，避免内容被截断；写入元数据时加了互斥锁，多进程并发操作时不再互相踩踏
- **跨宿主孤立会话清理**：支持彻底清除掉残留的脏会话，同时修复了批量删除任务时偶尔吞掉取消信号的问题
- **工程瘦身与冷启动重构**：梳理了冷启动流水线并在退出时释放后台资源，统一底层网络连接池；新增 checkUnused 静态检测，顺手拔掉了多余的图片资源和死代码

---

### 🌐 English

#### ✨ Features & Improvements
- **New Session Management Workspace**: Browse and manage local sessions across projects in a clean dual-pane view; inspect full execution trajectories and context timelines with ease.
- **Smart Session Titles & Model Picker**: Session summaries now match your system language automatically; select official Gemini models directly from the session page to generate titles, with clear sign-in prompts.
- **Batch Workspace Migration**: Move sessions between directories in bulk with automatic path cleanup, plus one-click access to project folders in Finder or Explorer.
- **Window Memory & Native Notifications**: Remembers your window size and position on exit and restores it seamlessly on next launch; added native desktop notifications and title bar double-click zoom.
- **Smoother UI & Virtualized Lists**: Cleaned up light and dark theme colors, smoothed out dialogs and scrollbars, added virtualization to account lists for lag-free scrolling, and bumped up key usage metric font sizes.

#### 🐛 Stability & Infrastructure
- **Long Session Loading & Concurrency Locks**: Dual-ended probing prevents long conversation truncation, while write locks prevent race conditions under heavy concurrent sessions.
- **Orphan Session Cleanup**: Added tools to purge lingering cross-host sessions and fixed a bug where cancellation signals could get swallowed during batch deletion.
- **Leaner Build & Structured Lifecycle**: Extracted `AppBootstrapper` for clean startup/shutdown lifecycle, pooled shared HTTP connections, and integrated `checkUnused` to purge orphaned code and unused assets.

---

## [1.3.3] - 2026-09-05

### 🇨🇳 中文

#### ✨ 核心功能与架构升级
- **App 与 CLI 独立代理控制**：彻底解耦 IDE 宿主与命令行工具的代理接入状态，支持分别独立开启或停用；新增专用 CLI 启动脚本 `agy-studio`，实现任意原生子命令与参数的无损透传
- **macOS 零侵入纯环境变量启动**：重构 macOS 下 Antigravity App 的代理注入方案，采用纯环境变量包装模式，无需改动宿主包体与系统文件，安全纯净
- **更新体系与本地安装包复用**：版本更新弹窗支持本地已下载安装包的快速校验与一键复用，支持多语言日志实时切换，优化层级红点消解逻辑

#### 🎨 体验与交互优化
- **统一跨平台系统托盘行为**：优化 macOS 托盘交互，左键单击直接拉起并聚焦应用主窗口，消除菜单拦截阻断；右键单击弹出 macOS 原生毛玻璃快捷菜单（“显示主窗口”、“退出应用”）；Windows 端保持左键直接拉起、右键弹出菜单的良好体验
- **概览页宿主卡片视觉升级**：宿主接入卡片采用等高弹性布局与呼吸感间距，优化状态切换按钮与操作提示，文案更简洁易懂
- **Material Design 3 视觉规范治理**：深度统一界面语义设计令牌，消除深色模式色彩穿透，下沉跨平台文件拾取与通用弹窗架构

#### 🐛 跨平台与稳定性修复
- **Windows 切号速度与成功率大幅提升**：通过 CIM 内核态过滤使目标进程与配置扫描加速 25 倍，重构 Windows 凭据管理器存储逻辑并增加重试兜底，彻底解决偶发切号卡死与失败问题
- **Windows 启动脚本兼容性修复**：修复 PowerShell 执行策略限制与批处理换行符解析异常，确保 Windows 环境下一键唤醒代理稳定可靠
- **官方直连模式环境变量隔离**：修复直连模式启动官方 App 时误残留代理环境变量的问题，确保运行环境纯净
- **并发竞态与原子落盘治理**：修复核心并发死锁与配置落盘风险，消除凭据层静默吞异常，补全标准错误追踪链路

---

### 🌐 English

#### ✨ Core Features & Architecture
- **Independent App & CLI Proxy Control**: Decoupled proxy integration between the IDE host and CLI tools, allowing independent activation. Introduced `agy-studio` wrapper script for lossless command-line argument passthrough.
- **Zero-Touch Environment Launch on macOS**: Refactored macOS Antigravity App integration using pure process environment variables, eliminating modifications to native application bundles or system files.
- **Enhanced Update Workflow**: Added local installer cache validation and reuse, bilingual release notes toggle, and hierarchical notification badge management.

#### 🎨 Experience & UI Polish
- **Unified Cross-Platform System Tray**: Optimized macOS tray interaction—left-click instantly restores and focuses the main window without menu interruptions, while right-click displays a native macOS styled menu. Preserved Windows left-click launch and right-click menu behavior.
- **Overview Host Cards Redesign**: Adopted intrinsic height matching, balanced spacing, and clear, human-centered copywriting for host integration cards.
- **Material Design 3 Token Standardization**: Unified color tokens across light and dark themes, decoupling common dialog scaffolding and cross-platform file pickers.

#### 🐛 Cross-Platform & Stability Fixes
- **Accelerated Windows Account Switching**: Utilized CIM kernel-level filtering to boost process scanning by 25x. Refactored Credential Manager payloads with automatic retry fallbacks, eliminating account switching hangs on Windows.
- **Windows Launcher Script Compatibility**: Fixed execution policy blocks and CRLF line-ending issues in PowerShell and batch wrappers.
- **Direct Mode Environment Hygiene**: Prevented proxy environment variable leakage when launching official apps in direct connection mode.
- **Concurrency & Atomic Storage Hardening**: Resolved concurrency deadlocks, secured atomic file persistence, and enhanced error tracing across credential layers.

---

## [1.3.2] - 2026-09-04

### 🇨🇳 中文

#### ✨ 体验与界面优化
- **精简调用详情弹窗性能指标**：去除了独立“速度与流式指标”卡片中冗余的单 Token 耗时、纯生成耗时、流式等待间隔及末字到达耗时；将核心指标输出速率（TPS）直接融入第一板块“路由与调用信息”，紧随首字响应耗时展示，弹窗布局更紧凑工整，无需多余上下滚动
- **用量成本与文案呈现优化**：完善用量大盘及调用日志中英文国际化文本，优化成本标签的展示逻辑

#### 🐛 稳定性与协议修复
- **用量统计协议与多模型结构兼容**：深度修正本地会话与语言服务日志中的 Token 用量协议解析，全面兼容多种模型返回的复杂数据结构；支持多步推理（Steps）增量补全统计，杜绝复杂多轮会话下 Token 漏计或断层问题
- **配额抓取稳定性提升**：优化账号实时配额抓取路由策略，优先通过官方高可用端点拉取配额与订阅层级数据，避免生产主端点偶发限流导致的抓取超时与状态滞后

---

### 🌐 English

#### ✨ Improvements & Experience
- **Streamlined Request Details Dialog**: Removed the redundant "Speed & Streaming Metrics" card (TPOT, generation duration, stream gap, and time-to-last-token); integrated Tokens Per Second (TPS) directly into the "Routing & Call Information" card right after TTFT, making the modal more compact and eliminating unnecessary scrolling.
- **Usage Cost & Localization Tweaks**: Enhanced bilingual strings and cost label formatting across usage dashboard and activity logs.

#### 🐛 Stability & Bug Fixes
- **Usage Protocol Parsing & Steps Incremental Tracking**: Corrected Token usage parsing from conversation logs and SQLite, compatible with multi-model response schemas and multi-step reasoning completion to ensure accurate Token accounting.
- **High Availability Quota Endpoint**: Prioritized official daily endpoint for quota retrieval to avoid rate-limiting and connection timeouts on the primary endpoint.

---

## [1.3.1] - 2026-09-03

### 🇨🇳 中文

#### ✨ 体验与界面优化
- **整合时间范围选择器**：用量页面的快捷预设（今天、1 天、7 天等）和日历选择原本是分开的两个按钮，容易看岔，这次整合成了一个连贯的胶囊选择器。选好日期后会直接在上面显示具体区间，点它也能随时重调
- **增加人民币汇率换算**：接入实时汇率，看用量时中文界面会附带换算后的人民币金额（如约合 ¥476），切到英文界面时则保持简洁的纯美元展示
- **字号与排版微调**：去掉了金额前面没必要的大于等于（≥）符号，顺手放大了用量指标卡的主字号，扫一眼更清晰
- **统一全站滑动切换标签**：全站的标签页和切换按钮统一样式，都换成了白底悬浮药丸和微灰底槽，点击时带平滑的弹簧滑动效果。模型管理顶部的服务商列表也同步去掉了老旧的下划线
- **顶栏按钮对比度提升**：之前浅色模式下顶栏的筛选和刷新按钮容易和底色混在一起，这次统一改成 34dp 高度、纯白实色背景搭配细边框，辨识度高多了

#### 🐛 稳定性与性能修复
- **会话日志增量解析**：优化了用量数据的解析路径，改成增量计算，本地历史日志很多时打开用量页不再卡顿
- **解决横向滚动嵌套崩溃**：修复了标签页横向滚动嵌套导致的崩溃问题（IllegalStateException），快速切换时间或拉伸窗口时不会再闪退
- **修复字段解析与定价兜底**：修正了缓存解析中的字段倒置 bug，遇到未收录价格的新模型时自动降级处理，避免费用算错
- **切号与更新提示优化**：微调了多端切号的租约协同机制；如果当前网络连不上更新服务器，会弹出明确提示引导排查

---

### 🌐 English

#### ✨ Improvements & Experience
- **Unified Time Range Picker**: Merged preset chips (Today, 1d, 7d, etc.) and custom date range into a single continuous capsule. The selected dates are clearly displayed on the tab itself.
- **CNY Currency Conversion**: Integrated live exchange rates. The usage dashboard now shows estimated CNY amounts (`≈ ¥476`) in Chinese, while keeping pure USD values in English.
- **Legibility & Layout Tweaks**: Removed unnecessary "≥" prefixes from amounts and enlarged metric numbers for quicker glances.
- **Standardized Sliding Tabs**: Aligned all tab bars and segmented toggles with a clean floating-pill style and smooth spring motion. Replaced legacy underlines in Model Management.
- **Better Top Bar Contrast**: Fixed low contrast on light themes by switching filter buttons to solid white cards with defined borders.

#### 🐛 Stability & Performance
- **Faster Usage Log Parsing**: Added incremental calculation for session logs, removing stutter when opening the dashboard with heavy history.
- **Fixed Nested Scroll Crash**: Resolved a Compose layout crash (`IllegalStateException`) caused by nested horizontal scrolls when toggling time filters or resizing windows.
- **Parsing & Pricing Fallback**: Fixed a field order bug in cache decoding and improved fallback pricing for unlisted models.
- **Switching & Update Prompts**: Tuned account switching lease locks and added clear troubleshooting tips when update checks are blocked by network issues.

---

## [1.3.0] - 2026-09-02

### 🇨🇳 中文

#### ✨ 新增功能
- **支持官方 Gemini 3.8 Flash**：完整接入最新的 Gemini 3.8 Flash（包含 High / Medium / Low 三档推理变体）。调整了官方接口的探测优先级，并在 IDE 使用中自动同步最新可用模型，不再需要反复手动刷新
- **用量统计页面改版**：重新设计了用量看板，支持按模型筛选、定时刷新和自定义日期范围；优化了走势图的刻度排版，文字不再互相重叠；同时接入了最新的模型价格数据，费用算得更准
- **软件更新安全性增强**：客户端安装包下载加入了 Ed25519 签名验证和哈希校验，防止更新文件在传输过程中被篡改

#### ⚡ 体验与性能优化
- **移除容易误导的“卡顿”提示**：大模型深度思考和调用工具时的自然停顿容易被机械算法误判为网络卡顿。现已彻底去掉速度统计中的“卡顿 X 次”红标，页面更清爽，重点保留首字延迟（TTFT）、输出速度（TPS）和会话总耗时等客观指标
- **大幅缩短启动等待时间**：后台账号探测、用量扫描和检查更新改为并行处理，在弱网环境下打开软件的速度提升明显
- **降低系统资源占用**：优化了 macOS 系统代理检测的缓存机制，不再频繁调用系统底层命令；退出软件时自动清理后台任务，避免残留僵尸进程
- **长会话稳定性提升**：为长思考会话增加了租约锁保护，模型正在深度推理时不会因为后台并发切号而意外中断

#### 🐛 问题修复
- **修复潜在闪退隐患**：排查并消除了界面数据解析中残留的强制空断言，极端空数据场景下运行更稳定
- **过滤探活日志干扰**：自动忽略代理根路径的心跳探测请求，调用日志列表不再被无用探针刷屏

---

### 🌐 English

#### ✨ New Features
- **Gemini 3.8 Flash Support**: Added full support for the latest Gemini 3.8 Flash models (High, Medium, and Low). Optimized official API endpoint prioritization and added real-time background catalog sync with the IDE.
- **Redesigned Usage Dashboard**: Refreshed usage page with model filtering, auto-refresh options, and custom date ranges. Fixed overlapping labels on charts and updated real-time pricing benchmarks.
- **Secure App Updates**: Added Ed25519 signature and SHA-256 integrity verification to release downloads to prevent package tampering.

#### ⚡ Improvements & Performance
- **Removed Misleading "Stall" Badges**: Removed the confusing "stalls" counter in latency dialogs. Reasoning pauses and tool calls are normal for LLMs; metrics now focus strictly on TTFT, generation speed (TPS), and total duration.
- **Faster Startup**: Decoupled background initialization tasks to run in parallel, significantly cutting down launch wait times on slower networks.
- **Lower Resource Usage on macOS**: Added caching for system proxy detection to avoid redundant `scutil` calls, and added clean shutdown hooks to prevent zombie processes.
- **Interruption Protection**: Added workflow lease locks to ensure long-thinking generation streams aren't interrupted by background account switching.

#### 🐛 Bug Fixes
- **Stability**: Fixed unsafe unwraps across UI data paths to prevent crashes on edge-case empty data.
- **Cleaner Logs**: Silenced root health check probes so they no longer clutter activity logs.

---

## [1.2.3] - 2026-08-31

### 🇨🇳 中文

#### ✨ 新增功能
- **流式响应时序追踪与输出速率度量**：调用日志全链路支持流式响应时序追踪（TTFT 首字耗时、会话总耗时、输出 Token 计数），实时计算输出生成速率（Tokens/sec）与双层时序胶囊
- **活动日志智能筛选与接口语义化**：重构筛选面板（加宽至 900dp，界面更通透），支持“仅看会话生成 (Chat / Stream)”一键切换，并自动在指标统计中聚焦核心会话；日志最大缓存容量扩容至 2000 条
- **Cockpit 插件生态联动推广与智能检测**：在运行概览新增 Antigravity Cockpit 插件联动推荐横幅，内置 `CockpitPluginDetector` 智能跨平台检测用户是否已安装插件，已安装自动静默隐藏

#### 🐛 问题修复
- **Release 独立安装包 SQL/Naming 模块缺失修复**：桌面端打包配置补充 `java.sql` 与 `java.naming` 运行时模块，彻底解决独立 App 在生产环境下 SQLite 驱动缺失导致的账号探测失效问题

---

### 🌐 English

#### ✨ New Features
- **Streaming Timing Metrics & Output Speed Tracker**: Added full-link streaming response lifecycle metrics (TTFT, Total Duration, Output Tokens) with real-time output throughput (Tokens/sec) calculation and dual-layer visual badges.
- **Enhanced Activity Filtering & Endpoint Semantics**: Redesigned filter modal (expanded to 900dp) with a 1-click "Chat / Stream Only" filter tab, semantic endpoint labels, and dynamic activity KPI recalculations; expanded log buffer to 2000 entries.
- **Cockpit Extension Ecosystem Integration & Auto-Detection**: Integrated Antigravity Cockpit extension promotion banner in overview with smart local installation prober (`CockpitPluginDetector`) that automatically hides the banner for existing users.

#### 🐛 Bug Fixes
- **Standalone App Distribution SQL/Naming Module Fix**: Added missing `java.sql` and `java.naming` modules to native distribution package to resolve SQLite driver runtime initialization failures in Release builds.

---

## [1.2.2] - 2026-08-30

### 🇨🇳 中文

#### ✨ 新增功能
- **首字延迟与总耗时双指标统计体系**：活动分析与模型耗时面板全面升级为“首字耗时 (TTFT)”与“会话总耗时”双指标并列视图，搭配动态分级色标与双层进度条，直观反映流式响应首字速度与整体会话处理时长
- **模型耗时明细弹窗 (Model Latency Detail)**：点击活动指标卡片中的“模型首字耗时”即可快速唤起全局模型耗时明细弹窗，支持模型关键字过滤、极值区间（Min ~ Max）透视与请求完成量统计

#### ⚡ 体验与性能优化
- **活动指标卡片聚焦首字响应**：概览与调用日志顶栏的主耗时指标统一切换为首字延迟（TTFT），更精准度量大模型实时交互响应体感

#### 🐛 问题修复
- **宿主账号探测前置阻断修复**：修复 IDE 与 App/CLI 宿主在未配置凭据或检测环境时的前置拦截与异常判断，优化宿主活跃账号的自动探测与识别规则

---

### 🌐 English

#### ✨ New Features
- **Dual TTFT & Total Duration Metric System**: Upgraded activity latency analytics to display both "Time-to-First-Token (TTFT)" and "Total Session Duration" side-by-side with dynamic tiered color coding and dual-layer visual progress bars.
- **Model Latency Breakdown Dialog**: Clicking on the TTFT activity metric opens an interactive model latency modal, supporting keyword filtering, min-max range inspection, and completed request tracking.

#### ⚡ Improvements & Performance
- **TTFT-Focused Activity KPI**: Aligned primary latency indicators across overview and activity views with Time-to-First-Token for a more accurate reflection of interactive streaming responsiveness.

#### 🐛 Bug Fixes
- **Host Account Probe Unblocking**: Fixed pre-check blockers during account probing across IDE, App, and CLI hosts, refining multi-host credential detection and identification rules.

---

## [1.2.1] - 2026-08-30

### 🇨🇳 中文

#### ✨ 新增功能
- **全景镂空聚光灯新手指引 (Spotlight Tour)**：内置两阶段 12 步超详细深度漫游引导，涵盖左侧主导航骨架漫游与各功能页核心聚焦（本地代理中转、客户端零配置一键接管、账号管理与防窥、第三方服务直接接入宿主列表与自由压缩策略控制、请求流审计、端口与主题定制、关于页随时重温向导）
- **高阶动效与双区域联合高亮**：采用 Spring 弹性阻尼镜头插值与文本淡入滑移动画，右侧详情页聚焦时左侧对应 Tab 同步镂空呼吸高亮；支持视口智能防溢出与自适应上下翻转

#### 🐛 问题修复
- **App 代理接入权限与环境变量重构**：修复 App 代理注入权限死锁问题，重构跨平台环境变量注入与安全自愈机制

---

### 🌐 English

#### ✨ New Features
- **Comprehensive Spotlight Tour System**: Introduced a two-phase, 12-step onboarding tour covering sidebar skeleton navigation and in-depth page feature walkthroughs (local proxy hub, zero-config one-click integration, account switching & privacy masking, custom model integration directly into host lists with flexible compression strategies, activity stream audit, network & theme settings, and reopening anytime).
- **Smooth Physics Animation & Dual Cutout Highlighting**: Powered by Spring-damped transitions, animated text fades, dual-area union cutouts (highlighting target content and associated sidebar tab simultaneously), and smart viewport clamping with adaptive top/bottom flipping.

#### 🐛 Bug Fixes
- **App Proxy Permissions & Environment Refactoring**: Fixed permission deadlocks during App proxy injection, refactoring cross-platform environment variable propagation and self-healing mechanisms.

---

## [1.2.0] - 2026-08-30

### 🇨🇳 中文

#### ✨ 新增功能
- **多账号无缝切换与事务安全**：支持全宿主环境（IDE / App / CLI）的活跃账号秒级一键切换，引入事务机制与自动回滚保障凭据一致性
- **8 大主题微浸润卡片体系 (Tinted Tonal Surfaces)**：全面重塑视觉设计，新增「晨曦粉紫」、「清冽海蓝」、白曜纯白蓝调等 8 套主题，结合微浸润卡片与 Logo 动态主题变色
- **macOS 沉浸式透明标题栏**：落地 macOS 原生全屏透明标题栏与侧边栏红绿灯安全避让，与系统外观浑然一体
- **出站代理与网络健康体检**：支持配置 HTTP/Socks5 出站网络代理，自动感知 macOS 系统代理，并将代理连通性纳入健康体检 (Doctor)
- **调用日志多维筛选与报文详情**：支持按客户端来源、状态码与耗时进行多维组合过滤，调试模式下支持查看请求与响应完整报文

#### ⚡ 体验与性能优化
- **宿主探查与重启亚秒级加速**：优化 Windows 注册表内存缓存与守护线程异步广播，消除子进程开销；强杀采用树状查杀 (`taskkill /F /T`) 消除等待延迟
- **流式代理首字与异常防卡死**：优化代理流式响应首字延迟（TTFT），支持多层瞬态重试与流式首块缓冲重试，有效防止上游异常时 IDE 挂起
- **结构化客户端识别**：智能识别官方 IDE 结构化 User-Agent、插件端及跨端请求来源并在日志与概览中精确标记
- **国内构建与镜像加速**：配置阿里云 Maven 镜像源，提升国内开发与 CI 依赖解析效率

#### 🐛 问题修复
- **Windows 平台 App 代理注入与 Shim 修复**：内置原生 PE Shim 二进制程序，彻底解决 Windows 端 Antigravity App 代理注入、端口探测与进程拉起异常
- **Shim 状态自愈与残留清理**：修复 App 代理半成品接入时的状态误报，支持检测 `.original` 备份残留并在重置时安全原子还原
- **CI 与单测时序稳定性**：放宽流式尝试单测空闲超时，收敛 CI 矩阵至 macOS 与 Windows 双目标平台，消除时序竞态偶发报错

---

### 🌐 English

#### ✨ New Features
- **Seamless Multi-Account Switching & Transaction Safety**: Supported 1-click account switching across IDE, App, and CLI hosts with transactional rollback for credential consistency.
- **8-Theme Tinted Tonal Surfaces**: Overhauled UI design with 8 theme palettes (including Dawn Lilac, Glacial Blue, Pure White/Azure), featuring tinted tonal surface cards and dynamic logo color adaptability.
- **macOS Immersive Transparent Title Bar**: Integrated native macOS transparent title bar styling with traffic light button avoidance for a seamless OS appearance.
- **Outbound Proxy & Network Doctor**: Added support for HTTP/Socks5 outbound network proxies, auto-detection for macOS system proxies, and proxy connectivity health checks.
- **Activity Multi-Dimensional Filtering & Full Payload Inspection**: Enabled multi-criteria log filtering by client source, status code, and duration, with full request/response payload viewing in Debug mode.

#### ⚡ Improvements & Performance
- **Sub-Second Host Discovery & Restart**: Introduced registry memory caching and async daemon broadcasting to eliminate Windows child process overhead; used tree kill (`taskkill /F /T`) to eliminate termination delays.
- **Stream TTFT & Hanging Prevention**: Optimized proxy stream Time-To-First-Token (TTFT), supporting multi-tier transient retries and first-chunk buffer retries to prevent IDE hangs on upstream glitches.
- **Structured Client Identification**: Accurately detected and highlighted official IDE structured User-Agents, plugin clients, and cross-platform request origins.
- **Accelerated Build Resolution**: Added Aliyun Maven mirrors for faster domestic Gradle builds and CI dependency resolution.

#### 🐛 Bug Fixes
- **Windows App Proxy Injection & Native Shim**: Embedded native PE shim binaries, completely fixing Antigravity App proxy injection, port probing, and process launch issues on Windows.
- **Shim Self-Healing & Residue Cleanup**: Resolved false "installation failed" errors during half-baked injections, supporting atomic restoration and residue cleanup.
- **CI & Test Timing Stability**: Extended idle timeouts in streaming attempt unit tests and scoped CI quality matrix to macOS and Windows targets.

---

## [1.1.0] - 2026-08-27

### 🇨🇳 中文

#### ✨ 新增功能
- **多账号与配额中心**：新增账号配额管理中心，支持多账号集中管理、宿主环境活跃账号自动探测，以及账号凭据复制与 JSON 导出备份
- **官方配额直查与快照缓存**：支持官方配额直连查询与代理模式切换，配合磁盘快照缓存提升配额刷新速度
- **Material 3 主题调色板**：升级 Material Design 3 色彩体系，支持多套个性化主题配色无缝切换

#### 🎨 体验优化
- **桌面交互与动效体系**：统一桌面按钮规范、悬停动效与下拉菜单交互，优化账号卡片与配额数据动态展示
- **概览页布局优化**：重构运行概览页面，清晰展示各宿主（IDE / App / CLI）的活跃账号与状态看板
- **多语言与文案规范**：全面优化中英文多语言词条，统一各功能模块的术语与操作反馈

#### 🐛 问题修复
- **Windows 兼容性修复**：修复 Windows 环境下宿主凭据注入、Shim 管理与跨平台权限兼容问题
- **宿主路径检测隔离**：严格隔离 IDE、App 与 CLI 的路径扫描与候选发现逻辑，避免环境误判

---

### 🌐 English

#### ✨ New Features
- **Multi-Account & Quota Center**: Added an account quota management center with multi-account centralized management, active host account auto-detection, credential copying, and JSON export/backup.
- **Direct Quota Probe & Snapshot Cache**: Supported direct official quota querying and proxy mode toggling, combined with disk snapshot caching for instant quota display.
- **Material 3 Theme Palettes**: Upgraded the Material Design 3 color system with seamless switching across multiple custom theme palettes.

#### 🎨 Improvements
- **Desktop UI & Motion System**: Unified desktop button styling, hover animations, and dropdown menus, while enhancing dynamic motion for account cards and quota metrics.
- **Overview Layout Enhancement**: Refactored the overview screen layout to clearly showcase active accounts and health status across IDE, App, and CLI hosts.
- **i18n & Terminology Polish**: Polished English and Chinese localization strings, standardizing host application terms and interactive feedback.

#### 🐛 Bug Fixes
- **Windows Compatibility**: Fixed host credential injection, Shim management, and cross-platform permission compatibility on Windows.
- **Host Path Detection Isolation**: Strictly isolated path scanning and candidate discovery across IDE, App, and CLI to prevent environment misjudgment.

---

## [1.0.2] - 2026-08-24

### ✨ 核心功能与特性

- **耗时三级色彩分级**：对首字延迟（TTFT）与请求总耗时引入主流的三级健康色彩体系（正常极速、轻微等待、超长耗时），并在列表行与详情弹窗中动态渲染
- **上下文缓存命中率统计**：顶部指标区新增全局「缓存命中率」看板，并在日志行与调用详情中实时计算呈现单次请求的缓存命中百分比与效益色彩
- **Antigravity App 宿主拦截增强**：支持 Antigravity App 的 Language Server 包装器二进制拦截、状态感知与干净一键还原，解决与 IDE 宿主的冲突与生命周期问题
- **Checkpointer 压缩策略数学边界约束**：策略配置阶段强制保障数学约束，增加公式提示与实时输入防错校验，杜绝宿主秒报错
- **OpenAI Responses 思考与缓存解析优化**：增强 OpenAI / DeepSeek 等服务商的 `reasoning_tokens` 与 `cached_tokens` 深度提取，修复多轮会话中 Token 消耗统计
- **流式会话保活与 Fallback 自愈强化**：实现流式空闲心跳守护（`: ping`），增强网络抖动与异常中断自愈，优化 Fallback 备用路由无感切换

---

## [1.0.1] - 2026-08-24

### ✨ 核心功能与特性

- **模型目录多厂商动态解析**：支持主流大模型服务商（OpenAI、Gemini、Anthropic、DeepSeek 等）模型目录智能解析、调试详情与原始响应查看
- **连通性测试与失败排查**：新增模型连通性探测失败详情（HTTP 状态码、错误原因与原始 Body）弹窗展示与快捷重试
- **模型跳过探测与手动添加**：支持自定义模型时跳过网络探测直接添加与配置模型，保障离线或内网服务商灵活接入
- **服务商与模型卡片重构**：基于 Material 3 全面重构服务商导航与模型管理卡片体系，支持分组基础模型统计与清晰的档位标签展示
- **概览页 Hero 控制台升级**：重构本地代理服务 Hero 状态看板，支持 IDE / App / CLI 宿主环境版本动态检测与层次化健康展示
- **全局 UI 视觉体系优化**：引入全新的横向 StudioTabLayout，极简化页面顶栏并将操作按钮就近收敛至卡片内部
- **系统托盘高清矢量 (SVG) 体验升级**：内置 macOS 单色模板与 Windows 彩色矢量 SVG 图标资产，支持自适应像素密度渲染，解决系统菜单栏图标模糊问题
- **macOS 原生桌面调度优化**：优化托盘菜单与窗口调度机制，修复托盘点击激活、最小化恢复与系统级前台唤醒

---

## [1.0.0] - 2026-08-23

Antigravity Studio 首个正式版本发布 🎉

### ✨ 核心功能与特性

- **BYOK 多模型智能接入**：支持 OpenAI、Anthropic Claude、Google Gemini、DeepSeek、Ollama 等主流大模型统一接入，提供强大的双向协议自动转换能力
- **Thinking 推理分级映射**：自动聚合 Claude Thinking、DeepSeek R1、OpenAI o-series 推理档位，向宿主端优雅暴露多级推理子模型
- **官方模型治理**：可在 UI 上自由禁用或隐藏官方内置模型，保持模型选择列表极简清爽
- **智能上下文自动压缩**：按模型独立配置容量上限（128K~1M），自定义触发阈值与专用摘要压缩模型
- **全链路健康体检 (Doctor Engine)**：一键检测网络、配置、代理服务、宿主环境与 Provider 连通性，异常项支持一键自愈修复
- **跨平台宿主一键接管**：高性能本地代理引擎自动监听，安全接管 Antigravity IDE / App / CLI，支持随时一键恢复官方直连
- **原生应用内更新升级**：支持版本更新日志 Markdown 富文本优雅渲染、应用内流式下载（实时速率与进度）及跨平台一键安装
- **多端原生支持与双语体验**：原生适配 macOS（Apple Silicon / Intel）与 Windows 64位桌面环境，支持中英双语无缝切换

> ⚠️ **macOS 用户注意**：首次安装后如果提示"已损坏"或"无法打开"，请在终端执行以下命令解除系统的 Gatekeeper 隔离限制：
> ```bash
> sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
> ```
