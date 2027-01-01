# 更新日志 (CHANGELOG)

本项目遵循 [Semantic Versioning 2.0.0](https://semver.org/lang/zh-CN/) 语义化版本规范。

## [2.2.2]

### 🇨🇳 中文

#### 新增与改进
- **账号高频操作大幅精简**（#98, @CN-fyl）：单号刷新额度改为原地静默直刷（不弹窗不阻塞，封禁账号自动顺带复查是否解封），顶栏「刷新全部」点「开始刷新」后立即关窗后台执行；「检测服务可用性 (ToS)」取消多余确认框直接开始探测；切号弹窗自动记住上次勾选的重启应用（仅预勾选当前运行中的端，保留未运行端记忆）并将「切换并重启」二次确认弹窗收拢为弹窗内行内保存提示；导入 Token 智能跳过无意义的预览确认页（非隐私模式直接粘贴、单条或纯 RT 直接开导）。
- **本机 AI 指南（`SKILL.md`）精简与一键卸载**（#97, @cowcfj）：大幅压缩 `antigravity-studio` Skill 体积（约减重 80%），收紧触发边界并增加负向排除说明与误触发退让守卫，避免在非 Studio 任务中误命中或自动拉起 Studio；在「AI 助手与指南」各助手条目新增托管 Skill「卸载」按钮（带确认且保护用户手改文件），并兼容识别 `v2.1.x`–`v2.2.1` 旧版指南自动平滑更新。
- **账号额度节奏洞察、对比与安全删除**：账号卡片支持按需展示本期请求数、Token 与估算费用，并在卡片与详情中提示双窗口消耗节奏、耗尽预测及临近重置余量；新增卡片与批量模式横向账号对比；删除账号前展示关联影响预览（在途请求、账号池保底、宿主登录与浏览器绑定）并校验目标未变更，批量停用支持 5 秒内一键撤销。
- **调度策略试算与全链路请求诊断**：调度配置支持在保存前只读试算四种选号策略并展示逐账号准入原因；活动日志请求详情新增调度/换号/重试/交付时间线，以及建连、TLS 握手与上游首字节等待分段耗时分析（BYOK 逐次发送同步标明兼容重试与工具纠偏）。
- **快捷场景方案与多页面体验提升**：设置页支持保存与管理本机命名方案，应用预设或切换方案前逐项预览与当前配置的差异；调度中枢支持按来源与名称筛选模型，模型页支持按邮箱与套餐搜索官方来源账号；编辑弹窗统一补充草稿放弃确认，侧栏编辑支持快捷键撤销，存在在途会话时退出托盘前增加确认。
- **用量统计、会话检索与日志清理性能**：会话发现、冷缓存解码、历史日志读取与跨日对账改为分批让行并响应取消，前台查询到来时取消启动预热，隐藏页面或切换范围时停止旧查询；活动日志清理按批释放写锁并随网关负载退避；会话详情翻页与搜索复用转录位置索引。

#### 修复
- **宿主构建识别与官方模型目录同步**：从本地官方二进制提取宿主真实构建 CL 与共享 Hub 版本，按实际连接归属独立记录各编辑器构建并在升级时清理过时标识，修复离线与编辑器升级场景下官方模型目录未按真实构建刷新或旧缓存未失效的问题。
- **加密同步与网络设置修复**：按存储预设隔离同步草稿与访问凭据并限制凭据复用范围，同步与明文导出/离线恢复前明确冲突选择与风险提示；修复节点体检摘要跳转筛选及设置搜索切页丢失代理草稿问题。
- **原生 UI 边界与交互修复**：修复账号唤醒与筛查后台任务混用、模型页服务商草稿丢失与窄窗适配、浏览器环境绑定预览与筛选范围、密码本隐私遮罩、实验筛选后整组开关范围、主题 JSON 编辑保护、日志表头稳定、会话分页与候选标题数量、更新弹窗重复下载入口及公告窄窗已读时机等问题。

#### 社区致谢
- 感谢 @cowcfj、@CN-fyl 在本版本中反馈 AI 指南误触发问题并提出账号刷新与切号流程精简建议。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- **Streamlined High-Frequency Account Flows** (#98, @CN-fyl): Single-account quota refresh now runs silently in place without blocking dialogs (suspended accounts still auto-probe recovery), and batch "Refresh All" dismisses immediately to run in the background; "Check Service Availability (ToS)" starts directly without an extra confirmation dialog; Account Switch remembers previously checked restart targets for running apps (preserving choices for non-running hosts) and replaces the nested restart confirmation modal with an inline save-your-work notice; Refresh Token import skips redundant preview steps for direct non-private pastes, single items, and token-only batches.
- **Slimmer AI Skill (`SKILL.md`) & One-Click Uninstall** (#97, @cowcfj): Trimmed the bundled `antigravity-studio` skill by ~80%, tightened activation boundaries with explicit non-Studio exclusions and a false-trigger stand-down guard to stop unrelated chats from hijacking or auto-launching Studio; added per-assistant "Uninstall" buttons in the AI Guide (with confirmation and protection for custom edits) plus auto-upgrade recognition for `v2.1.x`–`v2.2.1` skill files.
- **Quota Pace Insights, Account Compare & Safe Removal**: Added optional per-window request, token, and cost metrics on account cards alongside burn-rate pace, exhaustion ETA, and nearing-reset hints; added side-by-side account comparison; added pre-delete impact previews (in-flight requests, pool guard, active host logins, browser bindings) with stale-target validation and a 5-second undo toast for batch disable.
- **Relay Strategy Dry-Run & Request Diagnostics**: Added read-only dry-run previews for all four scheduling strategies showing per-account eligibility reasons before saving; added routing/failover/retry timelines and network timing breakdowns (connect, TLS handshake, TTFB) in Activity request details, including BYOK retry and tool-correction markers.
- **Named Settings Profiles & UI Ergonomics**: Added local named settings profiles with field-level diff previews before applying presets or switching profiles; added model filtering by source/name in Dispatch Overview and email/tier search for official catalog accounts; added unsaved-draft discard confirmations, shortcut undo for sidebar edits, and an exit confirmation when sessions are in flight.
- **Usage, Session & Cleanup Performance**: Made session discovery, cold-cache decoding, historical log reads, and cross-day reconciliation yield in batches with cancellation; canceled startup prewarm on foreground queries and stopped stale queries when pages hide; batched activity-log pruning with gateway-load backoff; reused transcript offsets for session search and pagination.

#### Fixed
- **Host Build Detection & Official Catalog Sync**: Extracted real host build CLs and shared Hub versions from local official binaries, tracked per-editor builds by live connection ownership, cleared stale metadata on host upgrades, and invalidated outdated offline catalog caches when builds change.
- **Encrypted Sync & Network Settings**: Isolated sync drafts and credentials per storage preset, restricted credential reuse scope, and clarified conflict choices and plaintext export/restore risks; fixed node-check summary filter routing and preserved proxy drafts across settings search/tab switches.
- **Native UI Edge Cases**: Fixed background job separation between wake and Claude screening, provider draft retention and narrow-window menus in Models, browser binding path previews, vault privacy masking, filtered experiment group scopes, theme JSON edit guards, activity table stability, session pagination/title counts, duplicate download entries in update dialogs, and narrow-window announcement read tracking.

#### Acknowledgments
- Thanks to @cowcfj and @CN-fyl for reporting skill over-triggering and proposing streamlined quota refresh and account switching workflows.

#### macOS Installation Note
- If macOS reports that the app is "damaged" or "cannot be opened" after installing or upgrading from an official verified Release, run the following command in Terminal to clear the quarantine attribute: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [2.2.1]

### 🇨🇳 中文

#### 新增与改进
- **账号页批量管理与额度燃尽估算**：新增轻量批量选择模式，支持按差量批量增删标签并保留并发修改；在账号池状态区新增池内等效算力与额度燃尽 ETA 估算。
- **故障感知与节点体检一键联动**：当账号出现网络或代理异常时，支持直接联动节点体检、切换账号代理并在对应代理环境下启动托管浏览器，缩短排障路径。
- **导入 RT 弹窗重构**：优化导入界面布局，支持多行文本实时识别有效凭据，并新增一次多选多个文件批量导入。
- **独立 `studioctl` 瘦身与控制面体验优化**：将命令行与 MCP 客户端拆离桌面框架、业务服务与 SQLite 依赖，减小 Windows 独立可执行文件体积并补齐路径迁移自愈；新增纯只读工具 `studio_network_status`，统一 `settings` 参数帮助输出并按实际传参组装偏好补丁。
- **存储与运行性能改进**：为活动日志库启用增量空间回收，减少统计与额度台账冗余落盘，大报文展开改为分片异步格式化，并取消仅供事件通知产生的配置与账号列表拷贝。
- **分发与文档更新**：接入发布后自动同步 Homebrew 与 WinGet 清单，更新十语 README 首屏展示、安装指引与外语演示视频。

#### 修复
- **安全边界加固**：收紧本地网关 `Origin` 校验，剥离 BYOK 入站无关凭据头，隔离出站代理账号密码，限制 MCP 环境变量前缀，并收紧 HUD 文件操作的符号链接与敏感路径校验；加固主题 SVG 样式扫描与精灵图有界读取。
- **账号池与额度统计修复**：修复故障转移后残留代跑映射及 `quota/*` 冷却/断路器恢复边界；统一账号页、HUD 与控制面对旧版 Claude 额度分组和历史模型族的兼容读取；修复进程重启跳过段误将干净估算样本锁死在低置信度，以及额度台账裁剪活跃窗口误删历史样本的问题。
- **配置与并发写覆盖修复**：修复桌面偏好连续保存或轻量模式关窗时丢失最后一次修改、控制面更新偏好未同步到可见窗口、仅改账号标签时覆盖最新备注、拉取 BYOK 目录后覆盖同组模型配置，以及同步恢复未核对本地版本等并发覆盖问题；按最终输出上限校验自定义思考映射并拒绝无效批次。
- **原生 UI、HUD 与核心引擎修复**：将 Composer HUD 的等待确认状态结构化，修复多语界面下精灵状态识别不准的问题；支持导入带 UTF-8 BOM 的 JSONC 工作区；修复托盘隐私展示与精度、全局快捷键边界、主题草稿保留、大报文展开时的信号写入警告，以及加密同步、宿主 CLI 卸载归属与浏览器指纹守护等边界问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- **Account Batch Actions & Pool Burn Estimates**: Added a lightweight batch-selection mode supporting diff-based tag updates without clobbering concurrent edits, plus equivalent pool capacity and quota burn-rate ETA estimates.
- **One-Click Failure-to-Proxy Recovery Flow**: Connected account anomaly detection with node health checks, per-account proxy switching, and managed browser launch under the selected proxy.
- **Redesigned Refresh Token Import Dialog**: Reworked the layout with live multi-line token detection and multi-file selection import.
- **Lighter Standalone `studioctl` & Control Plane Polish**: Split the CLI and MCP client away from MyGo, core services, and SQLite to shrink the standalone Windows binary and added path-relocation self-healing; added read-only `studio_network_status`, complete flag-driven `settings --help`, and sparse preference patching.
- **Storage & Runtime Performance**: Enabled SQLite incremental auto-vacuum on the activity database, reduced redundant stats/ledger flushes, switched large payload inspection to chunked async formatting, and removed unnecessary config/account copies on event broadcasts.
- **Distribution & Docs**: Added automated Homebrew and WinGet manifest sync on release, and refreshed the 10-language READMEs, installation guides, and demo videos.

#### Fixed
- **Security Hardening**: Tightened local gateway `Origin` validation, stripped extraneous inbound credentials on BYOK requests, isolated outbound proxy credentials, restricted MCP environment variable prefixes, enforced symlink and sensitive-path checks for HUD file actions, and hardened theme SVG style scanning and bounded sprite reads.
- **Pool & Quota Accounting**: Fixed stale failover relay mappings and `quota/*` cooldown/circuit-breaker recovery contracts; aligned legacy Claude quota groups and historical model-family matching across Accounts, HUD, and control plane; prevented process-restart gaps from pinning clean value samples to low confidence and fixed ledger pruning dropping historical samples.
- **Concurrent Write & Preference Fixes**: Fixed losing pending preference edits across rapid updates or lightweight window close, control-plane preference edits not syncing to visible windows, tag updates overwriting recent notes, BYOK catalog refreshes overwriting same-group model settings, and sync restores skipping local version verification; validated custom thinking mappings against final output limits.
- **Native UI, HUD & Core Fixes**: Structured HUD `wait_confirm` states to fix sprite behavior across non-English locales; added UTF-8 BOM support for JSONC workspace imports; fixed tray privacy and precision display, global shortcut edge cases, theme draft retention, signal writes during large payload expansion, encrypted sync edge cases, CLI uninstall ownership checks, and browser fingerprint daemon handling.

#### macOS Installation Note
- If macOS reports that the app is "damaged" or "cannot be opened" after installing or upgrading from an official verified Release, run the following command in Terminal to clear the quarantine attribute: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [2.2.0]

### 🇨🇳 中文

#### 新增与改进
- **套餐估值与社区实测全面升级**：社区实测满 4 个匿名安装时改用「偏低 25% · 中间 50% · 偏高 25%」三段分位区间标尺，直接标出 `Min / P25 / P75 / Max` 边界与本机落点区间，社区窗口同步收紧至近 7 天以反映最新真实额度；本地估值补充「校准中 / 基本校准 / 已校准」状态标签、悬停原因说明与样本范围 / 中间 50%，并保留到期尚未刷新额度的历史样本。
- **主题与互动精灵生态升级**（#90, @q969468098）：单张精灵图上限提升至 512 KiB；新增纯声明式精灵点击冒泡互动（`tapCaptions` / `captions.tap`）与新空白会话登场招呼（`greet`）；主题工坊预览补齐飙速冲刺、阶段晋级与子代理跟班，并支持本地源目录重载；社区广场新增动态壁纸筛选。
- **Composer HUD 按需拆包与性能优化**（#90, @q969468098）：非核心 HUD 模块改为按功能开关按需注入并接入 AST 精简，主脚本体积由约 677 KB 降至约 426 KB；同时优化流式渲染热路径、空闲轮询节流与账号池额度摘要缓存去重，降低宿主前台与驻留开销。
- **本机 AI 控制面按需精简与能力扩展**（#95, @guilingzhouyi-creator）：`studioctl mcp` 新增 `--profile core|standard|full` 档位及 `--domains` / `--exclude-domains` 按域过滤，可按场景大幅压缩 MCP 工具上下文占用（默认保持 `full` 向后兼容）；补充备选代理、账号密码本运维与账号相关 CLI / MCP 接口，并移除已下线的控制面公告查询入口。
- **用量查询性能与缓存清理**（#93, @guilingzhouyi-creator）：修复滚动时间窗口毫秒漂移导致内存查询缓存无法命中的问题，在活跃请求期间保留历史已完成日期的缓存结果，并在迁移后自动清理旧版 `.deep_stats_cache.json.v*.bak` 残留备份，大幅缩短 30 天用量聚合耗时。
- 界面细节与文档完善：统一按钮图标尺寸并替换刷新图标，优化宿主升级胶囊、未接入工具卡片、设置页快捷场景与状态栏卡片单行等高排版；心跳上报补充系统时区维度，补齐十语 README 贡献者墙。

#### 修复
- **修正周额度与 5 小时额度折算偏差**：同一 `(5h, 周)` 周期改按段起点到最新快照的首尾净差计算，自动冲抵上游并发预扣退还导致的微回升复算；汇总前对共享额度池同周期重复观测去重，有效周期 ≥ 3 时采用加权中位数抑制在途尾差。
- **提升套餐估值数据完整性**：本地估算跳过请求用量不完整的扣减区间，避免少量额度的短样本挤掉接近满额的观测，社区样本仅上报用量与公共费率完整的数据。
- 修复代理路径规范化将单段 `/v1internal/<resource>`（如 `/v1internal/cascadeNuxes`）误剥离为 `/` 导致 `nuxHub` 目录刷新持续返回 404 的问题（#94, @guilingzhouyi-creator）。
- 修复主会话模型追踪器（`mainSessionModelTracker`）采用 FIFO 误淘汰活跃长会话及重启后丢失 `inherit` 父模型记忆的问题，改为 LRU 并在缓存未命中时从活动日志库回填；同步修正 CLI / MCP / `SKILL.md` 中对 `token_threshold` 的描述以对齐 `v2.1.1` 实际行为（#92, @q969468098）。

#### 社区致谢
- 感谢 @q969468098、@guilingzhouyi-creator 在本版本中提供的主题精灵底座建议、Windows 用量性能排查、代理路径与会话追踪源码定位及 MCP 工具精简方案。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- **Plan Value & Community Benchmarks Overhaul**: Community Benchmarks now render a 3-zone quartile scale (Lower 25% · Middle 50% · Upper 25%) for tiers with at least 4 anonymous installs, showing `Min / P25 / P75 / Max` bounds and your exact landing zone directly on the pin, backed by a tighter 7-day rolling community window. Local estimates add Calibrating / Refining / Calibrated badges with hover explanations, sample range / Middle 50% spreads, and retention of expired unrefreshed samples.
- **Theme & Composer Sprite Platform Upgrade** (#90, @q969468098): Raised the per-sprite-sheet size limit to 512 KiB; added declarative tap-to-chat reactions (`tapCaptions` / `captions.tap`) and new-chat greetings (`greet`); expanded Theme Studio previews with turbo sprint, stage-up, subagent squad, and local source directory reload; added an animated wallpaper filter to the Community Gallery.
- **On-Demand Composer HUD Splitting & Performance** (#90, @q969468098): Split optional HUD modules for on-demand injection with AST minification (cutting the main bundle from ~677 KB to ~426 KB), paired with streaming render hot-path tuning, idle polling throttling, and cached/deduplicated pool quota pushes.
- **MCP Tool Filtering & Control Plane Expansion** (#95, @guilingzhouyi-creator): Added `--profile core|standard|full` and `--domains` / `--exclude-domains` filters to `studioctl mcp` to shrink MCP tool schema context on demand while keeping `full` as the default; expanded CLI/MCP coverage for fallback proxies, password vault maintenance, and account operations, and removed the deprecated control-plane announcements endpoint.
- **Usage Query Caching & Backup Cleanup** (#93, @guilingzhouyi-creator): Fixed rolling-window millisecond drift breaking in-memory usage cache hits, preserved historical date caches during active traffic, and automatically pruned stale `.deep_stats_cache.json.v*.bak` backups to speed up 30-day usage queries.
- UI polish and docs: standardized button icon sizing with an updated refresh icon, refined host-upgrade pills, unlinked-tool cards, and single-row equal-height settings cards; added system timezone telemetry and synced the 10-language README contributor walls.

#### Fixed
- **Weekly-to-5-Hour Quota Ratio Accuracy**: Switched paired quota tracking to net start-to-end span drops within each `(5h, weekly)` cycle so transient upstream reservation refunds cancel out cleanly instead of being double-counted; deduplicated shared-pool peers per cycle and switched to a weighted median when 3+ usable cycles are available.
- **Plan Value Integrity**: Skipped intervals with incomplete request usage, prevented short low-delta samples from crowding out near-full cycles, and restricted community benchmark uploads to complete usage and public-rate samples.
- Fixed `NormalizeProxyPath` stripping single-segment `/v1internal/<resource>` paths (such as `/v1internal/cascadeNuxes`) down to `/`, eliminating recurring `nuxHub` 404 refresh errors (#94, @guilingzhouyi-creator).
- Fixed `mainSessionModelTracker` evicting active long sessions under FIFO and losing `inherit` parent models across restarts by switching to LRU with activity-DB fallback recovery; clarified `token_threshold` descriptions in CLI, MCP, and `SKILL.md` to match `v2.1.1` behavior (#92, @q969468098).

#### Acknowledgments
- Thanks to @q969468098 and @guilingzhouyi-creator for sprite platform proposals, Windows usage profiling, proxy/session tracker diagnostics, and MCP tool-filtering design in this release.

#### macOS Installation Note
- If macOS reports that the app is "damaged" or "cannot be opened" after installing or upgrading from an official verified Release, run the following command in Terminal to clear the quarantine attribute: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [2.1.1]

### 🇨🇳 中文

#### 新增与改进
- 升级原生 UI 框架 `mygo` 至 `v1.0.0-beta.19`：Windows D3D11 统一通过 `Present1` 提交帧以消除多数游戏加加/覆盖层双入口 Hook 引起的闪屏，并带入隐藏窗口释放 GPU 显存等上游改进；同时在「设置 → 常规偏好 → 更多配置」及本机控制面新增「图形渲染模式」（Windows 可选「自动 / 关闭局部刷新 / 软件渲染」，非 Windows 可选「自动 / 软件渲染」，彻底退出重启后生效，外部启动环境变量仍优先）并同步更新排障文档（#76, @q969468098）。
- 重构模型「自动压缩上限配置」弹窗：移除当前宿主暂未读取的压缩预备线滑块与黄色触发区，改用聚焦 `max_token_limit` 的单列面板与工作窗口/主模型输出预留比例尺，自定义模式支持一键填入安全上限，底层继续保留 `token_threshold` 透传兼容（#89, @q969468098）。
- 统一收口 BYOK 默认检查点压缩策略并与官方主力模型对齐：默认开启同步压缩（`is_sync`）与模型上报 Token 计数（`use_model_reported_token_count`，上游缺失 `usage` 时宿主自动回退本地估算），摘要重试次数 `max_retries` 设为 `4`（#89, @q969468098）。
- 宿主实验页的改动详情改为弹窗展示，查阅单次实际改写更清晰；账号密码本编辑已有条目时自动回填已保存的密码与 2FA 密钥，并支持直接清空删除对应凭据。

#### 修复
- 修复 Composer HUD 上下文进度环按未生效的 `token_threshold`（如官方默认 50K）提前变黄预警和绘制假压缩刻度线的问题，改回按真实工作上限百分比提示；同步移除调用日志上下文拆解中的预备线行，并清理官方目录注入中未被引用的冗余 `compressionPolicy` 字段（#89, @q969468098）。
- 移除账号卡片上多余的「未入池」标签，保持卡片视觉清爽。

#### 社区致谢
- 感谢 @q969468098 在本版本中提供的 Windows 图形渲染实测反馈以及宿主压缩参数深度排查。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Upgraded `mygo` to `v1.0.0-beta.19`: Windows D3D11 now consistently presents via `Present1` to eliminate dual-hook flicker with overlays such as GamePP and releases GPU memory while windows remain hidden. Added a **Graphics rendering** setting under **Settings → General → More** and the local control plane (`auto` / `no_partial` on Windows / `software`, applied after a full restart with external env vars taking precedence), plus updated troubleshooting docs (#76, @q969468098).
- Redesigned the model **Compaction Limit** dialog: removed the unused preparation-threshold slider and yellow trigger band in favor of a focused `max_token_limit` panel with a working-window and output-reserve gauge and one-click safe-limit fill in Custom mode, while preserving `token_threshold` passthrough underneath (#89, @q969468098).
- Consolidated default BYOK checkpointer policies and aligned them with official flagship models: enabled `is_sync` and `use_model_reported_token_count` (falling back to local estimation when upstream omits `usage`), and set summary `max_retries` to `4` (#89, @q969468098).
- Moved Host Experiments rewrite details into a dedicated modal for clearer inspection; Account Vault now pre-fills saved passwords and 2FA keys when editing existing entries and supports explicitly clearing them.

#### Fixed
- Fixed Composer HUD context rings turning amber early and drawing misleading threshold ticks from unread `token_threshold` values (such as the official 50K value), restoring percentage-based warnings against the real working limit; removed the preparation-threshold row from Activity Log context breakdowns and dropped the unused `compressionPolicy` field from official catalog injection (#89, @q969468098).
- Removed the redundant "Not in pool" badge from account cards to keep the card layout clean.

#### Acknowledgments
- Thanks to @q969468098 for Windows rendering verification and deep investigation of host compaction parameters in this release.

#### macOS Installation Note
- If macOS reports that the app is "damaged" or "cannot be opened" after installing or upgrading from an official verified Release, run the following command in Terminal to clear the quarantine attribute: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [2.1.0]

### 🇨🇳 中文

#### 新增与改进
- 账号池换号门槛拆分为 5 小时与周额度两个独立阈值，账号页、调度设置与 CLI/MCP 均支持分别调整，兼容旧版配置与 `--min-percent` 快捷参数（#80, @q969468098）。
- 账号池配置支持按使用场景选择调度策略，保存前展示策略变化并保留既有阈值与排除名单；「设置 → AI 策略」集中展示标题生成、提示词润色、调研子代理与工具安全审查所用模型，点击直达对应设置（#84, @q969468098）。
- 账号列表与本机控制面状态查询新增 `pool_member` 字段，与调度池准入统计口径保持一致；账号页将「已排除」调整为「未入池」并补充悬停说明（#86, @guilingzhouyi-creator）。
- OpenAI Chat / Responses 兼容服务商可在高级设置、CLI（`--send-prompt-cache-key`）与 MCP（`send_prompt_cache_key`）中单独开启会话提示缓存键 `prompt_cache_key`（默认关闭，网关明确拒绝时自动剥离重试）（#81, @q969468098）。
- 宿主实验页与本机控制面新增「暂停实验」开关（保留已选名单与自定义标志），分开展示保存名单与最近一次实际改写（区分用户覆写与自动路由保护）；为高影响实验补充提示，「全部开启」增加二次确认（CLI 需 `--confirm`，MCP 需 `confirm=true`）（#88, @guilingzhouyi-creator）。
- Windows 安装包附带独立控制台版 `studioctl.exe`，自动更新托管脚本（保留手改脚本），解决非交互管道与子进程重定向无输出问题；CLI 与 MCP 补齐安装状态查询及按服务商单独刷新模型目录的能力（#83, @q969468098）。
- 性能优化：HUD 补读上下文用量改为从会话末尾倒序读取并跳过已结束工具的大字段，降低后台页缓存循环读取；轻量模式堆内存软上限放宽至 96 MiB，后台与轻量模式 GOGC 调至 50%，消除多账号活跃会话下的高频 GC 抖动与 CPU 占用（#85, @guilingzhouyi-creator）。
- 同步优化 HUD 单语动态注入与热路径回流、活动库版本化查询缓存与行级增量刷新、长对话与带图请求字段解析、额度倒计时更新以及设置页唤醒刷新，降低日常 CPU 与重绘开销。
- 新增「认识 Studio」默认 AI 指南入口并升级通用提示词，全面重写中英文使用指南并同步双语界面截图；补充 Windows 下游戏加加（GamePP）引起界面闪烁时的实测排查步骤（#76, @q969468098）。

#### 修复
- 修复 Windows 独立浏览器启动隐藏窗口、关闭超时、绑定弹窗默认错选首个账号、Clash 监听端口与地区名解析缺失以及本机指纹模式手动时区不生效 5 项问题；同步过滤 Edge `--no-startup-window` 后台预热进程、改用 Win32 进程句柄等待关窗退出，并为编辑页锁定的浏览器内核按钮补充提示（#77, @q969468098）。
- 修复手动全局代理未绕过本机回环地址导致本机 BYOK 网关（`127.0.0.1` / `localhost` / `::1`）请求全量 502 的问题，关闭直连回退时同样直连本地网关（#78, @q969468098）。
- 修复 `STICKY_SESSION` 粘性会话选号受历史累计绑定数干扰导致偏离效用排序的问题：新会话按当前额度和重置时间优先选排名第一的合格账号，老会话继续尽量复用原账号（#80, @q969468098）。
- 修复重启 Studio 后未手动拉取服务商目录时，已绑定的 BYOK 起名/润色模型直接失效的问题，并修复开启视觉能力时漏写 `text` 输入模态导致多模态对话模型被误过滤的问题（#82, @q969468098）。
- 修复 Windows GUI 进程在无可用控制台时写 `os.Stderr` 失败提前返回导致 `logs/app.log` 长期为 0 字节的问题（#75, @q969468098）。
- 修复 Windows 下性能面板和 `studio_system(action="perf")` 的 CPU 占用与物理内存字段全部返回 `null` 的问题（#87, @guilingzhouyi-creator）。
- 修复流式响应解码失败偶发空回调崩溃、HUD 本地任务将 Claude 余量误显为 Gemini 余量、后台写库或补读上下文切回上一轮模型、右侧面板全屏未隐藏输入框精灵、退出时托盘刷新与主线程互等、收起托盘后后台继续刷新会话、共享额度池单号估值误计入与重启后周窗口游标停滞、损坏旧日志阻塞模型耗时统计、快捷键设置失败提前切换轻量模式、设置页预设保存误报冲突、减少动态效果下账号卡片悬停跳动，以及 Google 两步验证快捷链接 404 等问题。

#### 社区致谢
- 感谢 @q969468098、@guilingzhouyi-creator 在本版本中提供的详实复现、源码级定位、性能采样与改进建议。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Split account pool switching thresholds into independent 5-hour and weekly minimums across the Accounts page, pool settings, CLI, and MCP while keeping legacy configs and `--min-percent` compatible (#80, @q969468098).
- Added scenario-based pool strategy selection with pre-save diff previews (preserving existing thresholds and exclusion lists), plus a unified **Settings → AI Routing** overview showing active models for titles, prompt optimization, research subagents, and PolicyGuardian with one-click jumps (#84, @q969468098).
- Added `pool_member` to control-plane account lists and status responses to match scheduler eligibility (`relay_pool_count`), and clarified the Accounts UI label as "Not in pool" with an explanatory tooltip (#86, @guilingzhouyi-creator).
- Added an opt-in `prompt_cache_key` toggle for OpenAI Chat and Responses compatible providers in Advanced Settings, CLI (`--send-prompt-cache-key`), and MCP (`send_prompt_cache_key`), disabled by default and auto-stripped on explicit upstream rejection (#81, @q969468098).
- Added a reversible **Pause experiments** toggle that keeps selected flags and custom overrides intact, separated saved lists from last applied gateway rewrites (distinguishing user overrides from automatic routing guards), added risk hints for high-impact flags, and required explicit confirmation for "Enable all" (`--confirm` in CLI, `confirm=true` in MCP) (#88, @guilingzhouyi-creator).
- Bundled a standalone console `studioctl.exe` in the Windows installer with automatic managed-wrapper upgrades (preserving hand-edited scripts) to fix empty stdout on piped/non-interactive calls, and added control-plane installation status inspection and per-provider model catalog refresh (#83, @q969468098).
- Performance tuning: HUD context backfill now scans from the tail of the session and skips large payloads on finished tool steps to curb background page-cache churn; raised lightweight mode's soft heap limit to 96 MiB and background/lightweight GOGC to 50% to eliminate high-frequency GC thrashing and CPU spikes (#85, @guilingzhouyi-creator).
- Optimized single-locale HUD injection and layout measurements, versioned activity DB query caching and row-level diff updates, long-conversation/image request parsing, quota countdown updates, and window-wake refreshes.
- Added a "Get to know Studio" default AI guide entry, rewrote the Chinese and English user guides with matching screenshots, and expanded Windows GamePP flicker troubleshooting steps (#76, @q969468098).

#### Fixed
- Fixed five Windows isolated-browser bugs—hidden startup window, close timeout, bind-dialog preselecting the first account, Clash listener/region parsing gaps, and ignored manual timezones in native-fingerprint mode—while filtering Edge `--no-startup-window` preload processes, using native Win32 process handles for faster close waits, and adding a locked-kernel tooltip in the editor (#77, @q969468098).
- Fixed manual global outbound proxies intercepting loopback BYOK gateways (`127.0.0.1` / `localhost` / `::1`) with 502 errors, bypassing proxies for loopback targets even when direct fallback is disabled (#78, @q969468098).
- Fixed `STICKY_SESSION` new-session allocation being skewed by historical binding counts instead of current utility ranking, while preserving existing session stickiness (#80, @q969468098).
- Fixed bound BYOK title and prompt-optimization models failing after restart before manually fetching the provider catalog, and preserved the `text` input modality when saving vision-capable chat models (#82, @q969468098).
- Fixed Windows GUI builds leaving `logs/app.log` at 0 bytes when writing to an invalid `os.Stderr` handle returned early (#75, @q969468098).
- Fixed Windows CPU usage and physical memory fields returning `null` in the performance panel and `studio_system(action="perf")` (#87, @guilingzhouyi-creator).
- Fixed nil-callback crashes on stream decode failure, HUD displaying Gemini quota for local Claude tasks, background session writes reverting the displayed model, Composer sprites remaining visible during right-pane fullscreen, tray-exit deadlocks and hidden-tray background refreshes, shared-pool valuation skew and stalled weekly cursors after restart, corrupted old logs blocking latency stats, premature lightweight-mode switches on failed shortcut registration, false settings preset conflict alerts, hovered account card jumps under Reduce Motion, and a broken Google 2FA shortcut link.

#### Acknowledgments
- Thanks to @q969468098 and @guilingzhouyi-creator for detailed reproductions, source-level diagnostics, performance traces, and suggestions in this release.

#### macOS Installation Note
- If macOS reports that the app is "damaged" or "cannot be opened" after installing or upgrading from an official verified Release, run the following command in Terminal to clear the quarantine attribute: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [2.0.0]

### 🇨🇳 中文

#### 新增与改进
- 主窗口、托盘和菜单全部切换为 Go + MyGo 原生界面，移除旧版 WebView 和对应前端构建链，日常运行与待机时的 CPU、内存占用明显降低。侧栏支持排序、显隐、固定和重置；设置页精简了重复项，新增配置项搜索定位高亮和「轻驻留 / 省额度 / 恢复默认」三套场景预设，Studio 外观设置归并到「应用定制」。
- 新增全局快捷键支持，可分别配置「拉起 / 隐藏主窗口」和「展开 / 收起托盘面板」（默认关闭），在任意应用里直接呼出或收起 Studio；设置页提供可视化按键录制、系统保留键与冲突校验、实时生效状态提示及一键重试。
- 新增多账号独立浏览器环境与防关联隔离（#68）：自动检测本机已安装浏览器和运行状态，支持新建托管独立 Profile 或关联已有配置，按账号绑定浏览器、代理、硬件与区域指纹及启动网址；申诉、验证、常用链接与 OAuth 授权统一走绑定浏览器，保留错号提醒、复制链接兜底、随备份同步和单卡关闭。
- 新增本机账号密码本与账号生命周期管理：可保存登录信息、动态验证码、共享备注和冷静期，支持固定到侧栏或在账号卡片上原地弹窗查看并快捷拉起浏览器；新增本机手动禁用账号（联动调度、刷新与展示）、重置 Refresh Token（支持远程撤销授权）及活跃账号 10 秒热滞留上浮重排，移除旧版「同步宿主授权」入口。
- 界面扩展到十种语言：在简体中文和英文之外，新增繁体中文、日语、韩语、西班牙语、巴西葡萄牙语、印尼语、越南语和俄语，覆盖主窗口、托盘、Composer HUD、公告与多语主题包，并按语种统一复数词形、Token 紧凑单位与耗时显示。
- 用量页新增套餐满额本地估值、样本明细弹窗和社区基准对比，支持按同期真实扣减折算周额度与 5 小时额度比例。
- Composer HUD 新增 Antigravity App 下一句提示词预测：结合近期对话、测试与提交动作生成预填候选，支持清空复现、`Tab` 或右方向键采纳、`Esc` 取消；自动过滤敏感路径与控制类斜杠命令，活动统计与主会话隔离，不落盘任何原文。
- 侧栏新增双栏动态与公告中心（按界面语言拉取、重要公告自动弹窗、正文支持选中复制）；更新引擎支持签名分级策略、强更锁定弹窗、后台预下载与启动即时检查。
- 加密备份与云同步范围扩展至账号密码本（支持主密码与钥匙串模式，按邮箱安全合并并保留回滚副本）及独立的全量浏览器配置（含未绑定环境、默认目标与启动网址）；支持按需开关账号凭据（RT）与密码本登录密码 / 2FA 密钥（关闭时不导出，合并恢复时保留本机已有凭据），控制面同步支持离线 `.agysync` 导出、预览与合并恢复。
- 本机 AI 控制面（`studioctl` 与 MCP）升级至协议 v3，新增设置场景预设、全局快捷键读写与重试、多账号浏览器、宿主实验、加密同步、离线备份导入导出、版本变更内容与源码链接查询，以及 `network diagnose` 地区不一致结构化研判（区分代理分流导致的无害提示与真实链路故障）；启动控制面或打开 AI 指南时自动静默更新过期的托管 `studioctl` 与指南文件并简化安装确认，高频配置页与侧栏网络浮层接入「AI 帮我配」入口。
- 主题广场恢复动画壁纸预览与精灵逐帧播放，新增社区创作者 GitHub 头像展示、封面按需加载与本地包校验缓存，顶部控制区收口为两行；重排 HUD 顶栏两行排版并放开 BYOK 与新会话下的账号池额度卡片，全应用统一了下拉菜单、Tooltip 风格与全局配色纯度。

#### 修复
- 修复 BYOK 模型供应商名称仅在重名时显示的问题，统一展示服务商后缀；修复 Windows 下多页面顶栏、弹窗按钮与系统窗口控制按钮重叠的问题（#67）。
- 修复 Windows 下宿主运行期间更新已安装主题目录报 `Access is denied` 的问题，增加短暂重试与带备份回滚的文件级原地覆盖回退（#69）。
- 修复 Windows 下 `studioctl.cmd` 传入多行参数被截断并丢失 `--json` 信封的问题：改用同级 `studioctl.ps1` 绕开 `cmd.exe` 拆参，并为 `studioctl issue` 增加 `--body-file` 与 `--body-stdin`（#70）。
- 修复 `studioctl models list --query` 遗漏 `catalog_model_id`、`runtime_model_id` 与 `provider_model_id` 子串匹配导致前缀检索返回空结果的问题（#71）。
- 修复 `studioctl hud status` 在暗色模式下将双模式主题 `light_forms` 误报为 `0` 且吞掉 `last_error` 具体原因的问题，保持 HUD 实时下发按当前模式过滤并在预览与状态查询中补齐双槽计数，同时白名单脱敏保留核心错误原因（#72）。
- 修复用量统计中 `gemini-4-helium` 与 `gemini-helium` 分裂、对账冲突且未命中 `google/gemini-helium` 计价的问题（#73）。
- 修复 `v1.28.0` 保存 BYOK 压缩预设时把快照与重试默认值清零导致的存量问题（加载与写回时自动幂等修复）；澄清仅 Antigravity CLI（Gemini REST）模式有 256K 封顶，App/IDE/`agy acp` 不受限；对齐文档中自动压缩上限与预备线说明，补齐控制面直接按 `max_token_limit` 创建或调整 BYOK 压缩策略；模型卡区分「物理规格」与「压缩上限」，保存后在旧宿主进程未重启前显示「待重启」并在重启后自动消标（#74）。
- 修复 WebDAV 同步偶发 401（新增串行短连接兼容模式）、空 BYOK 配置待同步计数异常及 macOS 读取 iCloud 等云盘未物化占位文件触发 `EDEADLK` 的问题；修复嵌套 SVG 精灵切帧与内嵌图片壁纸预览、POSIX 占位 locale 语言回退、调度中枢在途耗时计时卡顿、设置页搜索框重叠、macOS 复制粘贴与密码本切窗提前清空剪贴板、支持地区名单误报受限、窗口失焦强调色置灰、主色按钮悬停与实心徽章对比度异常、macOS 应用图标在 Dock 中偏大及热切号状态检测问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Replaced the WebView desktop window, tray, and menus with a native Go + MyGo UI and removed the legacy frontend build chain, cutting idle and active CPU/memory usage. Added sidebar reordering, show/hide, pinning, and reset; restructured Settings to remove duplicates, added search-to-scroll highlighting and three presets (Light Standby / Quota Saver / Defaults), and moved Studio appearance into Customize.
- Added global keyboard shortcuts to toggle the main window and the tray panel from any app (disabled by default), with visual key recording, OS reserved/conflict checks, live registration status, and one-click retry in Settings.
- Added per-account isolated browser environments and fingerprint isolation (#68): detect installed browsers and running default profiles, create managed profiles or link existing ones, and bind browser, proxy, hardware/region fingerprints, and launch URLs per account; appeal, verification, quick-link, and OAuth flows open in the bound browser with wrong-account warnings, copy-link fallbacks, backup sync, and per-card close controls.
- Added a local Account Vault and account lifecycle controls: store login credentials, TOTP codes, shared notes, and cooldowns with optional sidebar pinning and in-place card popovers to inspect or launch the bound browser; added manual local account disable (propagated to routing, quota refresh, and UI), Refresh Token reset with remote revocation, and active-account pinning with a 10-second hot hold; removed the legacy "Sync Host Auth" entry.
- Expanded localization to 10 languages: added Traditional Chinese, Japanese, Korean, Spanish, Brazilian Portuguese, Indonesian, Vietnamese, and Russian across the main window, tray, Composer HUD, announcements, and localized themes, with locale-aware pluralization, compact token units, and duration formatting.
- Added plan quota value estimation and empirical weekly-to-5-hour quota ratios on the Usage screen, including sample detail dialogs and community benchmark comparisons.
- Added next-prompt prediction for Antigravity App in Composer HUD: uses recent chat turns, test runs, and commit actions to suggest follow-up prompts with clear-to-restore, `Tab` or Right Arrow accept, and `Esc` dismiss; filters sensitive paths and control slash commands, isolates metrics from main sessions, and never persists prompt text.
- Added a two-pane Announcements & Updates hub in the sidebar (fetched in the active language with auto-popup for important notices and selectable text), and upgraded the updater with signed enforcement tiers, required-update locks, background pre-download, and launch-time checks.
- Expanded encrypted backup and cloud sync to include the Account Vault (master password and Keychain modes, merged by email with rollback copies) and full standalone browser settings (including unbound profiles, default target, and launch URLs); added opt-in switches for account Refresh Tokens and Vault passwords/2FA secrets (omitted when off and preserved locally on merge), plus offline `.agysync` export, preview, and merge-restore via the control plane.
- Upgraded the local AI control plane (`studioctl` and MCP) to protocol v3 with settings presets, global shortcut read/write/retry, isolated browsers, host experiments, encrypted sync and offline archive import/export, release changelog lookup with source links, and `network diagnose` region-mismatch assessment (distinguishing harmless proxy split-routing warnings from real connectivity failures); outdated Studio-managed `studioctl` binaries and guide files now update silently without extra confirmation prompts, and "Configure with AI" entry points were added across key settings and the sidebar network popover.
- Restored animated wallpaper previews and frame-by-frame sprite playback in the Theme Store with creator GitHub avatars, on-demand cover loading, verified local package caching, and a compact two-row header; refined the two-row HUD bar, enabled the pool quota card for BYOK and new chats, and unified dropdown menus, tooltips, and palette saturation across the app.

#### Fixed
- Fixed BYOK provider names appearing only on name collisions so every BYOK model shows its provider suffix, and reserved safe spacing so Windows caption controls no longer overlap page headers or dialog actions (#67).
- Fixed Windows `Access is denied` errors from `os.Rename` when updating an installed host theme while Antigravity is running, adding brief retries and an in-place file replacement fallback with backup rollback (#69).
- Fixed Windows `studioctl.cmd` truncating multiline arguments and dropping the `--json` envelope by installing a sibling `studioctl.ps1` wrapper that bypasses `cmd.exe` splitting, and added `--body-file` and `--body-stdin` to `studioctl issue` (#70).
- Fixed `studioctl models list --query` missing case-insensitive substring matches on `catalog_model_id`, `runtime_model_id`, and `provider_model_id` (#71).
- Fixed `studioctl hud status` reporting `light_forms: 0` for dual-mode themes when the host is pinned to dark mode and hiding specific `last_error` causes; live HUD delivery stays strictly scoped to the active mode while preview/status inspect both slots and preserve sanitized error reasons (#72).
- Fixed `gemini-4-helium` and `gemini-helium` splitting in usage stats, triggering reconciliation conflicts, and missing `google/gemini-helium` pricing (#73).
- Fixed legacy `v1.28.0` zeroed BYOK compaction policy fields via idempotent repair on load/save; clarified that the 256K cap applies only to Antigravity CLI (Gemini REST) mode while App/IDE/`agy acp` paths are uncapped, aligned docs/UI copy for compaction limits vs. checkpoint threshold, allowed control-plane creation/updates of BYOK `max_token_limit` policies, and distinguished Physical Specs from Compaction Limit on model cards with an auto-clearing "Restart" badge while old host processes are still running (#74).
- Fixed intermittent WebDAV 401 errors via a serial short-connection mode, corrected pending sync counts for empty BYOK configs, and fixed macOS `EDEADLK` errors when reading unmaterialized iCloud/cloud-drive placeholder files; fixed nested SVG sprite frame slicing and embedded-image wallpaper previews, POSIX placeholder locale fallback, in-flight duration timer stutter in Overview, Settings search box overlap, macOS clipboard clearing on window switch, false region-restriction warnings, unfocused window accent dimming, primary button hover and solid badge contrast issues, oversized macOS Dock icon padding, and hot account-switch detection.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.28.0]

### 🇨🇳 中文

#### 新增与改进
- 增强 Composer HUD 提示词优化（#64）：支持按需注入工作区概况、近期对话摘要与规则摘要，升级意图保真与根因导向的改写规则；新增场景模板浮层、自定义改写指令、自定义跨平台快捷键（默认 `⌥P` / `Alt+P`）、写回后一键还原，以及客户端配置页专属设置弹窗。
- 新增 Antigravity App 左侧账号池额度卡片：支持折叠概览与独立配置浮层，整合顶部账号额度弹窗与账号池展示，并在客户端配置页提供可视化配置与实时预览。
- 改进账号异常归因与自助处理：细化 403 与账号不可用原因的判定优先级并自动提取验证链接；账号异常弹窗支持打开验证页后自动轮询解锁、封禁状态复检以及出口地区双核对。
- 主题与多语言联动升级：首次启动默认跟随系统语言，按 Studio 当前语言统一同步多语壁纸与互动精灵台词；自动跟随宿主「对比度」切换壁纸透明度，并随「对话宽度」同步流式聊天壁纸布局。
- 重构主题广场创作者榜为单行荣誉索引与带搜索的分层完整榜单弹窗，并将界面、图标与文档中的「互动宠物 / 输入框宠物」统一为「互动精灵 / 输入框精灵」。
- 优化 AI 会话标题生成的上下文提取与提示词，减少生成标题偏题。
- 项目许可证切回标准 MIT 协议，并同步更新中英文 README、文档站与关于页说明。

#### 修复
- 修复 BYOK 模型 `x_high` 档位对外生成 `thinkingSuffix: "x-high"` 及 `-x-high` 目录 ID 导致 Antigravity CLI 与 Orca 拆出独立模型行的问题：统一对齐官方 `xhigh` 后缀，升级时自动平滑迁移历史目录 ID 及关联配置引用，并在网关入站保留旧 `-x-high` 别名兼容（#65）。
- 修复 Antigravity App 2.43+ 下会话管理无法读取连接令牌的问题，改为从宿主 daemon 元数据解析并补全迁移后缓存核验。
- 修复切号后「当前登录」账号卡片反复跳动的问题。
- 修复宽侧栏与分屏重建导致宿主底部额度卡片入口消失，以及拖动分栏边框时互动精灵位置闪动的问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Enhanced Composer HUD prompt optimization (#64): added optional workspace, recent-chat, and rule-summary context injection; refined intent-preserving rewrite rules; and added a scenario-preset popover, custom instructions, customizable cross-platform shortcuts (default `⌥P` / `Alt+P`), one-click revert, and a dedicated settings dialog in Client Config.
- Added a left-sidebar Account Pool quota card for Antigravity App with a collapsible overview, inline configuration popover, unified quota-and-pool popup, and live preview controls in Client Config.
- Improved account anomaly classification and recovery: refined 403 and ineligible-tier priority with automatic verification link extraction, and added automatic unlock polling, ban rechecks, and dual region checks in the account anomaly dialog.
- Improved theme locale and host-layout sync: first launch now follows the system language and keeps localized theme wallpapers and sprite captions aligned with Studio's language; theme wallpapers now adapt opacity to host Contrast settings and sync layout width with Conversation Width.
- Redesigned the Theme Store creator leaderboard into a compact single-row header with a searchable full-ranking modal, and renamed **Composer Pet** labels, icons, and docs to **Composer Sprite**.
- Improved AI session title context extraction and prompts to reduce off-topic titles.
- Switched the project license back to standard MIT and updated the READMEs, docs site, and About page.

#### Fixed
- Fixed BYOK `x_high` variants emitting `thinkingSuffix: "x-high"` and `-x-high` catalog IDs that caused Antigravity CLI and Orca to split X-High into a separate model row; aligned output to official `xhigh`, auto-migrated existing catalog IDs and config references on load, and kept `-x-high` as an inbound routing alias (#65).
- Fixed session management token discovery on Antigravity App 2.43+ by reading host daemon metadata and verifying post-migration cache state.
- Fixed the active-login account badge flickering back and forth after switching accounts.
- Fixed the sidebar quota entry disappearing on wide sidebars or split-pane rebuilds, and fixed Composer Sprite jitter when resizing split panes.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.27.1]

### 🇨🇳 中文

#### 修复
- 修复聊天文件右键菜单执行「定位文件」时子进程被提前取消，以及 Windows 下中文路径在复制文件/文本与另存为对话框中出现乱码的问题（#63）。
- 修复 Antigravity App 2.43 官方模型目录中 `deprecatedModelIds` 的 `newModelId` 废弃替换映射解析，补齐音乐生成与语音合成角色字段，并避免 BYOK 图标复用串用到禁用项或 Orchestrator / Coordinator 入口。
- 为账号页「额度重置券」核销统一增加二次确认弹窗，展示目标账号、券名、适用范围与余量提醒并禁用回车误触，防止误点直接核销。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Fixed
- Fixed chat file context menu **Reveal in Folder** terminating its child process early and fixed garbled non-ASCII/Chinese paths in Windows clipboard copy and Save As dialogs (#63).
- Fixed parsing of `newModelId` entries in `deprecatedModelIds` from the Antigravity App 2.43 official model catalog, added music generation and TTS role mappings, and prevented BYOK icon reuse from picking disabled or Orchestrator/Coordinator entries.
- Added a unified confirmation dialog for claiming banked quota reset vouchers on the Accounts screen, showing the target account, voucher scope, and spare-quota warning while disabling Enter auto-submit to prevent accidental claims.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.27.0]

### 🇨🇳 中文

#### 新增与改进
- 扩展本机 AI 控制面（`studioctl` 与 MCP 工具）：支持账号状态检查、最近失败记录查询、脱敏问题反馈草稿生成、模型来源核对、会话检索与跨端复制、近 7 天用量与响应延迟统计、备份迁移检查、消息实际执行账号核对，以及 HUD 与宠物参数调整，并收紧敏感操作范围与确认边界。
- 简化「AI 助手与指南」欢迎弹窗为单列直给通用提示词与按需一键安装，并在账号菜单、模型卡片、测试失败弹窗、调用日志错误详情与宠物调校面板提供一键复制场景化 AI 排查指令。
- 适配 Gemini Helium 模型的探针思考档位、官方身份识别与能力判定。
- 宿主实验开关适配 Antigravity App 2.43：新增原生记忆与回复语言等开关，移除 App 2.43 已默认启用的项目并整理推荐分组。
- 扩展输入框宠物配置能力：支持 `stationaryPoses` 原地停留姿态、`think` 原地沉思、`stages` 阶段级姿态覆写，以及 `paceMode`、`normalSpeed`、`waitingPose` 和 `poseDebounceMs` 姿态防抖；默认成长阶段阈值调整为 40 / 70。
- 社区主题广场在命中 5 分钟索引缓存时按 30 秒刷新服务端实时安装量与互动统计，点赞或收藏后前端即时重算创作者榜积分与社区名次；优化主题卡片悬浮过渡动效，并为工坊预览补充加载态与本地直读缓存。

#### 修复
- 细分代理请求等待与重试阶段，按真实 SSE 输出与本地步骤驱动会话状态，减少中枢与宠物状态误跳动。
- 修复激活宿主插件主题时覆盖原有 `customThemeSeeds` 自定义配色配置的问题。
- 修复主题列表内联 SVG 封面体积上限过小导致合法 SVG 封面被截断的问题，上限统一对齐至 512 KiB。
- 修复打开主题工坊预览时，缺少变体预览字段的条目触发前端异常的问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Expanded the local AI control plane (`studioctl` and MCP tools) with account checks, recent failure inspection, redacted issue drafts, model source lookups, session search and cross-host copying, 7-day usage and latency summaries, backup migration checks, serving-account verification, and HUD/pet adjustments, with stricter scopes and confirmations for sensitive actions.
- Simplified the **AI Setup & Guide** dialog into a single-column prompt view with on-demand one-click tool setup, and added one-click contextual AI troubleshooting prompts in account menus, model cards, model test failures, activity error details, and the pet tuning panel.
- Added Gemini Helium support for probe thinking tiers, official identity recognition, and capability detection.
- Updated Host Experiments for Antigravity App 2.43, adding native memory and response-language flags while removing flags already enabled by default and regrouping recommendations.
- Extended Composer Pet configuration with `stationaryPoses`, in-place `think` poses, per-stage `stages` pose overrides, `paceMode`, `normalSpeed`, `waitingPose`, and `poseDebounceMs` pose debouncing; updated default growth stage thresholds to 40 / 70.
- Refreshed live install and reaction stats every 30 seconds while serving the 5-minute community theme cache, recalculated creator rankings immediately in the UI after likes or favorites, tuned theme card hover transitions, and added a workbench preview loading state backed by a local read cache.

#### Fixed
- Split proxy waiting and retry stages and drove session state from real SSE output and local steps to reduce false status switches in Gateway Hub and the Composer Pet.
- Preserved existing `customThemeSeeds` overrides when activating a host plugin theme.
- Aligned the inline SVG cover size limit for local theme listings to 512 KiB so valid SVG covers are no longer dropped.
- Fixed a frontend exception when opening a theme preview whose variant preview metadata is missing.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.26.0]

### 🇨🇳 中文

#### 新增与改进
- 输入框宠物新增三档成长阶段切换、上下文压缩后回到初阶形态、高阶主宠带领初阶子代理巡游，以及 `5x8` / `10x8` 独立等待确认动画行与人形尺寸适配；客户端配置页支持在调校弹窗中按当前激活主题实时预览并调整宠物大小、基础步速与阶段阈值（未选用含宠物主题时自动禁用配置）。
- Antigravity App 聊天内容支持右键本地文件路径，快捷在系统文件管理器中定位或执行常用文件操作。
- 主题广场默认进入发现页并按热门排序，新增「最新」排序、7 日上新曝光、主题更新日期、发现页单卡及批量卸载，并在页面顶栏与广场底部补充 `antigravity-themes` 主题仓库 Star 入口；精简原明暗筛选、双模式角标及推荐/名称排序。
- 提速外观主题页加载与刷新：后端改为并行拉取镜像和统计数据、合并并发刷新并跳过无关壁纸编解码；前端增加按语言隔离的本地快照缓存、同构骨架屏、顶栏无占位刷新条、封面渐显与列表入场动效。
- 切号弹窗默认不勾选重启宿主应用，并突出免重启切号说明，同时保留重启勾选项供未自动生效时使用。
- 本机 AI 控制面（`studioctl` CLI 与 MCP 工具）支持配置账号代理、账号池调度与模型策略。
- 会话管理页展示总磁盘占用与当前筛选结果体积，删除会话时展示阶段进度并禁用并发操作。
- 宿主实验开关清单适配 Antigravity App 2.42+，并扩展 AICODE 路由防护。

#### 修复
- 修复 macOS 关闭 Antigravity App 后 `language_server` 与独立进程组 `Antigravity Helper` sidecar 进程残留、孤儿进程无法通过关闭按钮清理、手动关闭忽略未退出目标进程，以及 Android Studio 内置 `antigravity-acp` 被误判为 Antigravity App 运行中的问题。
- 修复使用旧版授权的账号切号后在宿主中掉登录的问题：切号前自动识别并拦截旧授权账号，提示重新授权或同步当前宿主登录凭据。
- 修复输入框宠物发送消息起步先短促冲刺再切思考慢步的问题。
- 修复主题卡片封面显示偏下、本地安装或激活主题前预设标签未按宿主语言对齐、主题工坊无撤销记录时仍显示撤销按钮且撤销后未保存状态不准，以及社区投稿入口链接有误的问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Added three-stage context growth for the Composer Pet, stage reset after context compaction, high-stage pets leading first-stage subagents, `5x8` / `10x8` dedicated wait-confirm animation rows, and chibi humanoid sizing. Client Config now provides a tuning dialog with a live preview of the active host theme to adjust pet size, base walk speed, and stage thresholds (disabled when the active theme has no pet).
- Added a context menu for local file paths in Antigravity App chat messages to reveal files or run quick actions.
- Community Themes now opens on the Discover view sorted by Popular, adds a **Newest** sort, 7-day new-release exposure, last-updated dates, single/batch uninstall directly from Discover, and `antigravity-themes` repository Star links in the header and gallery footer; removed light/dark filters, dual badges, and Recommended/Name sorts.
- Sped up Host Themes loading and refresh with parallel mirror/stats fetches, in-flight request coalescing, metadata-only local scans, per-locale local snapshot caching, matching skeletons, a non-shifting top refresh bar, cover fade-in, and staggered list transitions.
- Account switching now leaves host restart unchecked by default and highlights restart-free switching, while keeping optional host restart checkboxes available when needed.
- Extended the local AI control plane (`studioctl` CLI and MCP tools) to configure account proxies, pool scheduling, and model routing policies.
- Sessions now displays total storage usage and filtered size, and shows staged progress while blocking concurrent actions during deletion.
- Updated Host Experiments for Antigravity App 2.42+ and extended AICODE routing guards.

#### Fixed
- Fixed macOS Antigravity App termination leaving behind `language_server` and detached-PGID `Antigravity Helper` sidecar processes, failing to clean orphan App processes, silently succeeding when targets stayed alive, and misclassifying Android Studio's `antigravity-acp` binary as a running Antigravity App.
- Fixed accounts authorized under older scopes losing sign-in after switching by detecting them ahead of time and prompting re-authorization or host credential sync.
- Fixed the Composer Pet briefly sprinting at message start before slowing into thinking strolls.
- Fixed theme card cover alignment, host-locale preset label syncing before local theme install/activation, Theme Workbench showing the undo button with an empty stack or stale dirty state after undo, and the community submission link target.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.25.1]

### 🇨🇳 中文

#### 新增与改进
- 主题工坊支持「保存并应用」；主题广场支持点赞、收藏、组合筛选、排序与分页浏览，并支持快速选中本页未安装或有更新的主题进行批量操作。
- 会话管理按可视区域渲染会话卡片，减少切页和长列表滚动时的卡顿。
- 输入框宠物在打字时显示气泡提示、思考时放慢巡游速度，并在思考和输入时保持水平角度；同时支持主题声明自定义休息气泡台词。

#### 修复
- 修复统一登录下切换账号后，Antigravity App 重启仍使用旧账号的问题；切换尚未确认生效时不再误报成功，改为提示核对当前账号。
- 修复客户端版本或官方模型目录更新时绕过「闲置账号自动刷新」开关的问题；开启时模型权限补查与定时刷新共用串行队列，按 3 至 8 秒错峰执行。
- 修复账号可用性检测将不完整流式错误或请求 ID 片段误判为封禁或登录过期的问题，避免检测期间同号并发触发后台额度刷新；单号复核恢复后及时清除旧限制，批量跳过的账号也不再持续显示刷新动画。
- 修复另存社区主题时丢失壁纸或宠物配置、导出旧主题包覆盖同名插件、批量更新偶发退回旧版、安装与更新提示混淆，以及主题改名后无法识别 Studio 已应用主题的问题。
- 修复输入框宠物在打开文件、滚动页面、切换会话或从后台恢复时重置位置、丢失朝向或异常隐藏的问题。
- 调整复制的 Antigravity CLI 升级命令，安装前先清理旧版二进制。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Added **Save & Apply** in Theme Workbench, plus likes, favorites, combined filters, sorting, pagination, and quick selection of uninstalled or updatable themes per page in Community Themes.
- Rendered Sessions list cards on demand within the viewport to cut tab-switching lag and keep long session lists smooth.
- Added typing captions and slower thinking strolls for the Composer Pet, kept it level while thinking and typing, and allowed themes to customize idle sleep captions.

#### Fixed
- Fixed unified-login account switching where Antigravity App still launched with the previous account after restart, and replaced false-positive success notices with a verification prompt when a switch is not yet confirmed.
- Made model catalog quota backfills respect the **Idle Account Auto-Refresh** toggle and share the 3–8 second staggered serial queue with scheduled polling when enabled.
- Fixed account availability checks misclassifying incomplete streaming errors or request ID fragments as suspended or auth errors, prevented concurrent background quota refreshes for the same account during checks, cleared stale restrictions after single-account recovery, and stopped skipped accounts from spinning indefinitely.
- Fixed Theme Workbench losing wallpaper or pet settings when saving copies of community themes, legacy exports overwriting same-named plugins, batch updates occasionally reverting to older versions, mixed install/update hints, and renamed themes failing to match the active Studio theme.
- Fixed the Composer Pet resetting position, losing facing direction, or hiding unexpectedly when opening files, scrolling, switching conversations, or returning from the background.
- Updated copied Antigravity CLI upgrade commands to remove the previous binary before reinstalling.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.25.0]

### 🇨🇳 中文

#### 重要变更
- 项目许可证切换为 MITNC-1.0；如计划基于源码二次分发或商用，请先查阅更新后的 LICENSE 文件。
- 客户端不再内嵌旧版预设主题资源，官方主题统一通过社区主题广场安装与更新。

#### 新增与改进
- 新增「应用定制」一级页面（整合原宿主增强），拆分为「宿主主题」「客户端配置」「实验开关」三个分区，并调整侧栏主导航顺序。
- 新增可插拔主题管理、社区主题广场与 1:1 预览的主题工坊：支持兼容 `/theme` 规范的本地目录与 `.agtheme` 主题包导入、校验、导出、卸载和批量管理，提供双模式（浅/深）分别应用、版本更新感知、创作者榜、中英文双语显示以及基于本地图片取色的编辑能力。
- 本机 AI 控制面（`studioctl theme` 命令行、MCP 工具与通用说明书）同步支持查询、校验、安装、打包、编辑和激活社区及本地宿主主题。
- Antigravity App 的 Composer HUD 新增输入框上沿互动宠物（可在「客户端配置」独立开关，自动适配浅/深主题、窄窗与“减少动态效果”），随会话实时呈现慢速思考、15 秒深度思考计时、思考结束两倍速转执行提示、工具调用、后台子代理 1:1 跟随、按实际输出速率分档冲刺、等待确认招手以及限流/耗尽等细分异常休眠。
- 开放零脚本的声明式 `composerPet` v1 协议，社区主题只需声明精灵图与配置即可接入同款状态联动，支持浅/深混搭不同宠物与自定义中英文台词；主题工坊保存草稿时自动保留原有宠物配置。
- 客户端配置页新增输入框 HUD 交互式效果示例，可在开启前预览状态呈现。
- 备份与同步新增 Gitee 私有仓库后端，支持明文与端到端加密同步。
- 额度自动刷新新增「闲置账号自动刷新」独立开关，关闭后仅定时刷新正在处理官方请求的活跃账号；多个闲置账号同时到期时改为 3 至 8 秒错峰排队刷新。
- 设置页新增独立「外观」分区管理应用自身可插拔主题；重构设置页、应用定制各分区与客户端配置页为全宽流式网格布局，收整账号页顶部工具栏按钮与关于页开源生态双仓库展示。
- 降低中枢、账号、会话、用量、活动日志与托盘的重复渲染和冗余查询，压缩内嵌字体体积，并减少代理流式处理与大历史会话读取时的 CPU 和内存占用。

#### 修复
- 修复账号池可用额度在周阈值约束下的计算偏差，改为按净可调度余量重算，避免周阈值误锁死 5 小时额度。
- 修复浅色壁纸主题下 Composer HUD 文字发白看不清的问题，改为自适应采样宿主局部表面色；修复新会话存在宿主原生顶部工作区栏时，宠物精灵压住工作区文字的问题。
- 修复中枢顶部模型目录弹窗在特定窗口高度下被底栏遮挡的问题。
- 修复主题广场强制刷新时的并发竞态与 CDN 缓存滞后提示问题，修复主题工坊布局重叠和 SVG 动效预览异常。
- 修复备份同步仅改动全局标签或宿主导入抑制名单时预览遗漏的问题，并在远端写入后如实报告本机状态保存失败。
- 修复会话跨端接力时 CLI 与桌面端方向判定不准、漏查 IDE 独立目录以及误读已删除会话副本的问题。
- 收紧日志与更新临时文件的凭据脱敏和 Windows 访问权限。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Notable Changes
- Switched the project license to MITNC-1.0. Review the updated LICENSE file before redistributing or using the source commercially.
- Removed bundled legacy preset themes from the binary. Official themes are now installed and updated through the Community Themes gallery.

#### Added & Changed
- Added a top-level **Customize** screen (consolidating previous Host settings) with three sections — **Host Themes**, **Client Config**, and **Experiments** — and reordered the main sidebar navigation.
- Added pluggable theme management, a Community Themes gallery, and a 1:1 Theme Workbench: import, validate, export, uninstall, and batch-manage `/theme`-compatible folders and `.agtheme` archives, apply light and dark modes independently, detect version updates, browse the creator leaderboard, view bilingual metadata, and edit palettes from local wallpapers.
- Extended the local AI control plane (`studioctl theme` CLI, MCP tools, and universal skill guide) to list, validate, install, pack, edit, and activate community and local host themes.
- Added an interactive **Composer Pet** above the Antigravity App input box (toggleable in Client Config; respects light/dark mode, narrow widths, and Reduced Motion). It reflects live session activity including slow thinking with a 15s deep-thinking timer, 2x speed-up transitions, tool calls, 1:1 mini subagent squads, token-rate sprint tiers, confirmation waving, and per-error sleep alerts.
- Opened the zero-JS declarative `composerPet` v1 protocol so community themes can provide their own sprite sheets, palettes, effect flags, and bilingual captions, including mixed light/dark pets; Theme Workbench preserves existing pet configs on save.
- Added an interactive Composer HUD preview on the Client Config screen.
- Added a **Gitee** private repository backend to Backup & Sync with both plaintext and end-to-end encrypted modes.
- Added an independent **Idle Account Auto-Refresh** toggle under quota refresh settings; when disabled, only accounts actively handling official requests poll on a timer, and due idle accounts stagger 3–8 seconds apart.
- Added a dedicated **Appearance** section in Settings for Studio's own pluggable themes; reworked Settings, Customize, and Client Config into full-width fluid grids, tightened the Accounts toolbar buttons, and refreshed the About open-source dual-repo panel.
- Reduced redundant renders and queries across Overview, Accounts, Sessions, Usage, Activity, and Tray, compressed embedded fonts, and cut CPU and memory overhead during streaming proxy and large history reads.

#### Fixed
- Recalculated account-pool quota capacity from net schedulable headroom so weekly thresholds no longer lock out available 5-hour quota.
- Fixed invisible Composer HUD text over light wallpaper themes by sampling local host surfaces, and raised the pet anchor above native workspace bars on new-chat screens so it no longer overlaps host controls.
- Portaled the Overview model catalog popover to the top layer so it is no longer clipped by the bottom bar.
- Fixed forced-refresh race conditions and CDN lag notices in Community Themes, plus overlapping layouts and animated SVG previews in Theme Workbench.
- Included standalone global tag and host-import suppression changes in Backup & Sync previews, and surfaced local state save failures after remote writes.
- Fixed CLI-to-desktop session handoff direction detection, missing IDE standalone directories, and skipped deleted session copies.
- Tightened credential redaction and Windows file permissions for application logs and updater temp files.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.24.0]

### 🇨🇳 中文

#### 新增与改进
- 新增「备份与同步」页面，可同步 Google 账号池以及自定义模型和路由策略。默认使用本地同步目录（如 iCloud Drive），同时支持 GitHub、S3、WebDAV 和离线 `.agysync` 备份包导入导出；支持明文与端到端加密两种模式，同步前可预览差异并处理冲突。
- 新增本机 AI 控制能力和「AI 助手与指南」引导弹窗。内置 `studioctl` 命令行、标准 MCP 服务和跨工具通用说明书（同步到 `~/.agents/skills` 及常见本地 AI 目录），默认仅限本机访问且不暴露账号密钥；首次安装自动弹出并常驻侧边栏，支持一键安装接入工具并复制通用学习提示词，让任意本地 AI 协助完成账号登录、接入客户端、开启界面增强、添加自定义模型或排障。
- 会话管理支持跨客户端交接，可将已有会话克隆到桌面端或 CLI 继续对话；同时支持扫描并导入 `.code-workspace` 工作区。
- 设置页「性能与资源」新增会话列表自动刷新间隔设置。
- 优化调度中枢动画渲染、大会话库后台索引与转录增量读取，并按会话隔离界面增强缓存，降低 Windows 下的 CPU 占用以及托盘模式下的后台重复采样。
- 将用量页的币种切换移入费用卡片，方便直接对照查看。
- 统一侧边栏导航与各页面的中英文标题，并将各页面刷新按钮统一为更清晰的线性刷新图标。

#### 修复
- 调宽折叠态侧边栏并将展开按钮收进右内边，不再压住 macOS 窗口绿灯或探入内容区。
- 修复跨目录镜像摘要导致部分会话被识别错所属客户端的问题。
- 修复侧边栏备份入口图标动效未正常触发的问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Added a **Backup & Sync** screen to sync Google accounts, custom providers, and routing policies. Uses a local sync folder (such as iCloud Drive) by default, and also supports GitHub, S3, WebDAV, and offline `.agysync` archives, with plaintext or end-to-end encrypted storage, pre-sync diffs, and conflict choices.
- Added local AI control (`studioctl` CLI, standard MCP server, and a universal skill installed to `~/.agents/skills` and major local AI folders) along with an **AI Setup & Guide** dialog shown on first launch and pinned in the sidebar. Enabled locally by default without exposing account secrets, with one-click setup and a universal prompt so any local AI assistant can handle sign-in, host setup, HUD settings, custom providers, or troubleshooting.
- Added cross-host session handoff (cloning sessions between desktop hosts and CLI) and `.code-workspace` workspace import in Sessions.
- Added a session list auto-refresh interval setting under Performance & Resources.
- Lowered Windows CPU usage in Overview animations, sped up large session database indexing and incremental transcript reads, and isolated Composer HUD log caches per session to cut background polling in tray mode.
- Moved the currency toggle into the Cost card on the Usage screen.
- Aligned sidebar and page titles in both languages and unified refresh icons across all screens.

#### Fixed
- Widened the collapsed sidebar and tucked the expand handle inside the right edge so it no longer overlaps macOS traffic lights or sticks into the content area.
- Filtered mirrored cross-root summary entries that caused sessions to be attributed to the wrong host.
- Fixed the backup sidebar icon animation trigger.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.23.2]

### 🇨🇳 中文

#### 新增与改进
- 客户端界面增强（Composer HUD）顶栏支持独立展示当前模型池的 5 小时与周额度，点开浮层可按模型池查看各自余量与重置倒计时，同时优化折叠交互与中文文案。
- Composer HUD 顶栏新增一键隐私模式开关，并取消浮层滚动条，避免在小视口下出现双层滚动。
- 侧栏网络状态与诊断区分公网 IP 地区与 Google 条款地区，避免分流代理场景下误判为出口地区受限，同时明确匿名探测仅用于验证服务连通性。

#### 修复
- 统一 Composer HUD 的估算费用显示，固定保留两位小数。
- 修复切换出站代理后侧栏仍显示旧节点检测结果的问题，全局刷新时同步重测当前网络状态。
- 修复 Composer HUD 在直连宿主或存在旧缓存时的指标聚合偏差、模型额度池归属识别，以及提示词优化守卫与异常清理问题。
- 修复客户端调试连接在取消握手、消息限流与目标切换时的竞态和资源泄漏，以及设置页界面增强配置与启动注入预览的状态竞态。
- 修复部分 BYOK 模型在工具调用探测中因缺少 `mode` 参数枚举约束而传参不合规导致的探测误判。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Updated the Composer HUD top bar to display 5-hour and weekly quotas separately for the active model pool, with a per-pool breakdown and reset countdowns in the popover, along with refined collapse controls and Chinese copy.
- Added a one-click privacy mode toggle to the Composer HUD top bar and removed popover scrollbars.
- Separated public IP region from Google Terms region in the sidebar network indicator and diagnostics to prevent false region-restriction warnings under split-routing proxies, clarifying that anonymous probes verify reachability only.

#### Fixed
- Standardized estimated cost formatting in Composer HUD to always display two decimal places.
- Fixed stale node detection results remaining visible after switching outbound proxy settings, and ensured global refresh re-probes network status.
- Fixed Composer HUD metric aggregation when switching between direct host sessions and cached history, active quota family detection, and prompt optimization concurrency cleanup.
- Fixed race conditions and target leaks in host debug connections, as well as state races in the HUD settings panel and launch injection preview.
- Added an explicit `enum` constraint and description for the `mode` parameter in BYOK tool-call probes to avoid invalid arguments on stricter models.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.23.1]

### 🇨🇳 中文

#### 新增与改进
- 设置页新增「实验开关」独立分区，集中提供 20 项 Antigravity App（2.41+）精选实验开关，覆盖原生多语言界面、Computer Use 桌面操控、内置浏览器导入 Chrome Cookie、底部终端面板、侧栏文件浏览器、运行中资源管理器等能力。
- 实验开关页采用分组双列网格布局，支持顶部全局一键全开 / 一键全关、各分组总开关、按名称或标志名实时搜索与状态筛选；原「宿主增强」页保留客户端界面增强（Composer HUD）与宿主路径配置。
- 重构账号页的账号池额度计量与态势面板：统一以 1 个 Pro = 100% 累加计量（Free 25%、Pro 100%、Ultra 5x 500%、Ultra 20x 2000%），周额度耗尽时对应 5 小时可用记为 0；调度未开启时也支持预览已选账号容量。
- 账号池态势面板新增池内成员明细，支持按容量权重排序、直接点击 Ultra 标签切换 5x / 20x、一键筛选「只看池内账号」以及快速调整池成员。

#### 修复
- 精简账号池预检与上游网络异常的报错提示，按实际跌破阈值的配额窗口（5 小时 / 周额度 / 双方）明确说明低额度原因，减少模糊提示。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Added a dedicated **Experiments** tab in Settings with 20 curated Antigravity App (2.41+) experiment flags, including native UI localization, Computer Use, Chrome cookie import for the built-in browser, bottom terminal panel, side-panel file explorer, and running resource manager.
- Arranged experiment flags in a grouped two-column grid with global enable/disable-all actions, per-group toggles, live search (by name or flag key), and status filters; the **Host** tab now focuses on Composer HUD and host paths/launch settings.
- Reworked pool quota aggregation and the status panel on the Accounts screen to use an additive Pro-unit scale (1 Pro = 100%, Free 25%, Ultra 5x 500%, Ultra 20x 2000%), counting 5-hour availability as 0 when weekly quota is exhausted, and allowing capacity previews while scheduling is off.
- Added a pool member breakdown inside the quota panel with weight sorting, inline Ultra 5x/20x switching, a "pool members only" filter toggle, and a shortcut to edit pool membership.

#### Fixed
- Simplified account-pool preflight and upstream transport error messages, reporting which quota window (5-hour, weekly, or both) fell below the threshold.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.23.0]

### 🇨🇳 中文

#### 新增与改进
- 侧栏底部常驻网络状态和出口地区，支持当前链路体检，以及本机代理节点批量测速筛选和排名。
- 用量页新增按项目、会话维度统计，支持项目路径一键复制和打开目录，并补充按轮缓存覆盖率与 Fast 性能分组。
- 识别工具安全审查（PolicyGuardian）并支持单独指定模型，切到自定义模型报错时自动回退官方（#57）。
- 重排模型卡片，支持卡片内直接开关和实测 GPT Fast 档位；BYOK 支持两轮及流式工具调用探测，同名模型自动区分来源。
- 账号支持标记 Ultra 5x / 20x 档位并按倍率加权算号池额度，卡片显示项支持按需勾选，刷新倒计时支持暂停。
- 活动日志和实时播报栏识别图像生成请求并显示出图规格，补充 `gemini-nano-banana` 计价识别。

#### 修复
- 修复 BYOK Claude 工具调用 400 报错和参数丢失，并补上 Anthropic Prompt Cache 断点注入（#58）。
- 修复超 64KB 非流式响应丢失用量统计，以及流式尾帧卡死、正文重复、工具纠偏拼出两轮回答等 BYOK 协议问题。
- 修复缺周额度时误拿 5 小时余量顶替、快捷唤醒和批量筛查结果串台、限流退避并发结算等账号池问题。
- 修复 Windows 进程扫描竞态、端口切换失败带崩原网关、长文本复制截断，以及旧快照覆盖托盘和中枢状态的问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Added live network status and exit region in the sidebar footer, plus route checks and batch local proxy node screening with rankings.
- Added project and session breakdowns to Usage, quick copy/open actions for project paths, per-turn cache coverage, and Fast tier grouping.
- Added PolicyGuardian tool-safety review detection with dedicated model routing and automatic official fallback on errors (#57).
- Redesigned model cards with inline GPT Fast toggle and testing; added two-turn and streaming BYOK tool-call probes and source labels for duplicate names.
- Added Ultra 5x/20x account tiers with weighted pool quota calculation, customizable card fields, and paused state for refresh countdowns.
- Added image generation detection with output spec badges in Activity and the live bar, plus `gemini-nano-banana` pricing support.

#### Fixed
- Fixed BYOK Claude tool-calling 400 errors and dropped parameters, and added Anthropic Prompt Cache breakpoints (#58).
- Fixed missing usage stats on non-streaming responses over 64KB, plus BYOK streaming deadlocks, duplicate text segments, and doubled tool-correction answers.
- Fixed 5-hour quota filling in for missing weekly buckets, stale results colliding in quick wake and batch screening, and concurrent rate-limit backoff settlement.
- Fixed Windows process scan races, failed port switches disrupting the active gateway, truncated long clipboard copies, and stale snapshots overwriting tray or Overview state.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.22.3]

### 🇨🇳 中文

#### 新增与改进
- 新增桌面宿主启动代理透传与注入配置管理：从 Studio 启动宿主时可自动透传本机可达的无认证 HTTP 代理并保留本机回环直连；启动项配置弹窗支持预览即将注入的参数与环境变量、按项移除单个配置，以及一键检测路径、回环直连、代理链路和登录认证通道。
- 统一模型名称与推理档位展示：独立记录实际发往和响应模型，在活动日志、中枢实时播报条、托盘浮窗与编辑器 HUD（路由弹层、上下文弹层和子代理卡片）统一展示带推理档位的模型名与自定义 BYOK 模型名；活动页调度列按官方、三方与混用场景自适应列宽和表头。
- 调整设置页布局与交互反馈：拆分「宿主增强」独立标签页并归并辅助模型设置；活动列表速率列悬停可查看不可测原因；客户端界面增强启用补充生效前加载状态与动作反馈；识别 Tab 补全模型并将 499 取消横幅调整为中性提示；缩短宿主版本检测缓存并在全局刷新时强制复查。

#### 修复
- 修复多历史会话场景下活动日志库持续高读盘、高 CPU 与多窗口并发重查放大问题（#54）。
- 修复活跃长会话带大 WAL 文件时后台高频冷开和整表扫描导致的持续高读盘问题，同时避免活步骤轮询推迟 HUD 用量刷新，并在无活跃注入窗口时跳过后台推送构建（#55）。
- 修复开启账号池调度时，官方 App 用量页有余量但对话输入框仍提示已达上限且重置时间错位的问题；开启调度时按账号池最新配额动态刷新目录中的配额状态，缺少有效额度证据时省略旧状态，关闭调度保持原样直通（#56）。
- 修复编辑器 HUD 上下文窗口在刷新或无活跃会话时退回物理上限，以及在途流式请求尚未返回用量时隐藏上下文条的问题。
- 修复官方同模型跨账号切换时思考签名作用域未保留，以及共享摘要索引时间变化覆盖 Studio 自定义会话标题的问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Added desktop host launch proxy passthrough and injection controls: launching a host from Studio can forward a reachable unauthenticated local HTTP proxy while keeping loopback direct; the launch config dialog previews injected flags and environment variables, lets you remove individual entries, and validates paths, loopback bypass, proxy reachability, and sign-in endpoints in one click.
- Unified model names and reasoning tiers across views: separately tracks upstream and response models, displays tiered official model names and BYOK names consistently across Activity, Overview live bar, tray flyout, and Composer HUD (routing popover, context popover, and subagent cards), and adapts Activity routing table columns for official, third-party, and mixed traffic.
- Refined settings layout and activity feedback: split Host Enhancement into its own settings tab with auxiliary model settings grouped together, added hover tooltips explaining unmeasurable speed values in Activity, added pending feedback when enabling host UI enhancement, recognized Tab completion models with a neutral banner for 499 cancellations, and shortened host version cache TTL with forced recheck on global refresh.

#### Fixed
- Fixed high disk read, high CPU usage, and concurrent re-query amplification on the activity log database with large session histories (#54).
- Fixed sustained high disk reads on active long sessions with large WAL files by removing full-table count scans, adding WAL-size cooldown and concurrent coalescing without holding host file handles open, keeping live-step polling from delaying HUD usage refreshes, and skipping push builds when no injected HUD target is active (#55).
- Fixed official App composer quota lockouts and mismatched reset times when pool relay is enabled while the usage page still shows remaining quota; catalog quota entries now project live pool snapshots and omit stale unknown entries, while disabled relay keeps raw passthrough (#56).
- Fixed Composer HUD context limits snapping back to the physical limit on refresh or idle state, and hiding the context bar while a streaming request has not yet returned usage.
- Fixed dropped thought-signature scope across same-model official account failovers and Studio custom session titles being overwritten by shared summary index timestamp changes.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.22.2]

### 🇨🇳 中文

#### 新增与改进
- 新增本地 Gemini API Key 冲突检测与一键清除：当客户端本机存在会绕过 Studio 账号池和自定义模型的 Gemini API Key 时，在中枢宿主卡片与启动预检弹窗中明确提示，支持按需清除或保留（#51）。
- 改进流式输出速率口径与模型统计：区分精确逐 Token 速率与含思考或成块交付的估算速率（`≈`），模型统计弹窗与编辑器 HUD 会话汇总改用分桶 P50 口径并补充端到端有效速率展示，同时重构模型统计弹窗排版。
- 改进轻量模式与托盘内存管理：记住「关闭主窗口时释放界面内存」的偏好，通过托盘临时打开主窗口后再次关闭仍自动释放；托盘浮窗改为按需创建并在空闲后自动回收（#53）。
- 统一中文界面与文档文案：全量梳理前端界面、编辑器 HUD、后端提示、服务商预设与使用指南，统一 `Antigravity`、额度、服务商、代理等术语并精简冗余表述。

#### 修复
- 修复多历史会话场景下的缓存抖动、SQLite `-shm` 变动触发用量缓存误失效与后台高并发扫盘问题，并释放短标题引用的长正文内存（#54）。
- 修复上游返回空模型或残缺目录导致客户端模型列表缺失的问题，异常时自动回退并复用同源健康缓存（#50）。
- 修复 OAuth 偶发瞬态 EOF 中断及额度恢复后残留 401/EOF 报错的问题，区分业务续签与调试续签并在业务续签后及时更新刷新时间（#52）。
- 修复模型展示名重复拼接等价推理档位后缀的问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Added local Gemini API Key conflict detection and explicit cleanup: surfaces a warning on Overview host cards and launch preflight when a local Gemini API Key would bypass the Studio account pool and custom BYOK models, with one-click cleanup or keep options (#51).
- Improved streaming output speed metrics and model statistics: distinguishes exact token-by-token decoding speed from estimated speeds (`≈`) for thinking or bursty chunks, switches model statistics and Composer HUD session summaries to bucketed P50 with end-to-end effective rate, and refreshes the model latency dialog layout.
- Improved Lightweight Mode and tray memory management: preserves the release-UI-memory-on-close preference across temporary main-window openings from the tray, and creates tray flyouts on demand with idle reclamation (#53).
- Standardized Chinese UI and documentation copy across the frontend, Composer HUD, backend messages, provider presets, and user guide.

#### Fixed
- Fixed cache thrashing, spurious usage cache invalidation on SQLite `-shm` changes, and high-concurrency disk scans with large session histories, and released retained full text referenced by short session titles (#54).
- Fixed missing client models when upstream returns empty or incomplete catalogs by falling back to and reusing the last healthy same-source catalog cache (#50).
- Fixed transient OAuth EOF retries and lingering 401/EOF errors after quota recovery, splitting normal token refreshes from debug refreshes and updating `LastRefreshedAt` on normal refresh (#52).
- Fixed duplicate equivalent reasoning-level suffixes on model display names.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.22.1]

### 🇨🇳 中文

#### 新增与改进
- 新增反重力 ToS 服务可用性检测：点击「刷新全部配额」时弹出确认窗口，支持按需勾选同时执行轻量推理探针并自动记住上次选择，单号卡片「更多」菜单亦提供独立检测入口，用于识别控制面正常但推理端已被 ToS 封禁的账号；辅助推理任务命中封禁时也会及时落盘停用。
- 新增账号卡片备注管理：完整卡片与紧凑卡片底栏均支持新增、查看、编辑与清空备注，无备注时不额外占用卡片高度；清空备注后支持底部提示条一键撤销。
- 优化网关转发与本地扫描性能：BYOK 请求命中自定义变体时不再重复解析请求体，多宿主子代理父会话改为按文件变更增量索引并去重并发查询，宿主并发探测合并重复进程表扫描；前端进一步收窄状态订阅粒度并清理冗余事件监听。

#### 修复
- 修复 Windows 平台下应用主题未同步到原生窗口外观，导致右上角最小化、最大化与关闭按钮颜色与背景融为一体难以辨认的问题；现在应用内切换深色、浅色或跟随系统时，原生窗口外观与标题栏按钮会实时对齐。
- 修复账号封禁申诉链接与安全验证链接的解析错配问题，避免封禁状态误判为安全验证；调整安全验证弹窗的官方客户端操作引导，并将卡片主动作更新为「刷新账号」。
- 修复账号凭据毫秒级过期时间戳在准入判断中的边界漏洞、配额轮询停止时的潜在死锁，以及服务初始化装配竞态与模型目录键重写异常。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Added Antigravity ToS availability checks: clicking "Refresh All Quotas" now shows a confirmation dialog with a remembered option to run lightweight inference probes, and each account card's "More" menu adds a single-account availability check to catch accounts whose control plane works while inference is ToS-suspended; auxiliary tasks that hit suspension now persist the status as well.
- Added account card note management (create, view, edit, and clear) in the card footer for both full and compact layouts without adding extra vertical height when empty, with one-click undo in the snackbar after clearing.
- Improved gateway hot-path and local scanning performance: eliminated duplicate BYOK request decoding, added mtime-based incremental indexing and in-flight deduplication for parent-session resolution, coalesced concurrent host process scans, and narrowed frontend store subscriptions while removing redundant event listeners.

#### Fixed
- Fixed Windows native window controls (minimize, maximize, and close) blending into the background because the app theme mode was not synced to the native window appearance; switching between light, dark, and system themes now keeps native chrome and caption buttons aligned.
- Fixed misclassification between suspension appeal URLs and security verification URLs, updated verification guidance to walk through the official Antigravity client, and changed the card primary action to "Refresh Account".
- Fixed millisecond-timestamp credential expiry edge cases during pool admission, a potential deadlock when stopping quota polling, service wiring races, and map mutation during catalog key rewrites.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.22.0]

### 🇨🇳 中文

#### 新增与改进
- 正式精简 Release 发布产物结构，移除每包独立的 `.manifest.json` / `.sig` 侧车文件及旧式验签回退，统一为 7 个平台安装包与内嵌 Ed25519 签名清单的 `latest.json`。
- 重构账号页控制栏：主栏直接外露账号池总开关与配置入口，按开启状态分层展示策略、规则简述与阈值；启用账号池且仅选部分账号时顶部新增账号池快捷筛选。
- 账号卡片常驻展示下次刷新倒计时（未启用轮询自动隐藏），紧凑卡片底栏操作与完整卡片对齐；官方模型页新增模型拥堵状态提示。
- 支持在账号页核销配额重置券（Banked Reset），便捷恢复可用额度。
- 为 BYOK 自定义模型按品牌注入图标并按思考档位分组显示，禁用官方模型时同步清理目录分组引用。
- 升级宿主界面增强（HUD）：上下文弹窗升级为分段进度与双池额度视图，优化调度与用量弹窗排版；适配 Antigravity 2.38+ 原生上下文指示器自动退让并支持邮箱隐私脱敏。
- 将宿主 HUD 与实验标志开关收拢至设置页（实验标志在开启开发者模式后可见），关于页新增在线使用文档站入口。

#### 修复
- 修复 Windows 高负载多进程环境下宿主探测频繁报错空数组的问题：优化原生进程枚举对短命退出子进程的容错、放宽回退扫描超时预算、合并并发探测请求，并在瞬时失败时兜底返回最近一次有效宿主快照（#49）。
- 修复账号遭遇地区受限或订阅要求等非封禁 403 响应时被误判为安全验证，以及上游恢复后刷新仍无法解除异常状态的问题。
- 为应用图标补齐透明圆角遮罩，修复 Windows 桌面图标显示为直角白底方块的问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Finalized streamlined Release assets by removing per-package `.manifest.json` / `.sig` sidecars and legacy fallback verification, shipping strictly the 7 platform installers plus `latest.json` with an embedded Ed25519 manifest.
- Redesigned the Accounts control bar to expose the Account Pool master toggle and configuration entry directly, showing strategy descriptions and thresholds only when enabled, and adding a conditional Account Pool quick filter when a subset of accounts is pooled.
- Always show the next refresh countdown on account cards (automatically hidden when polling is disabled), aligned compact card footer actions with full cards, and added model congestion indicators on the Official Models view.
- Added support for claiming banked quota reset vouchers directly from the Accounts screen.
- Added brand icons and reasoning-tier grouping for BYOK models in the host model selector, and pruned stale references when official models are disabled.
- Upgraded Composer HUD with a segmented context-usage and dual-pool quota popover, refined routing/usage popover layouts, automatic yield to Antigravity 2.38+ native context indicators, and email privacy masking.
- Consolidated Composer HUD and host experiment flag overrides into Settings (experiment flags available in Developer Mode), and added an online documentation entry on the About section.

#### Fixed
- Fixed frequent empty host status errors on Windows under high process load by skipping exited short-lived processes during native enumeration, extending fallback scan timeouts, coalescing concurrent host probes, and falling back to the last observed snapshot on transient failures (#49).
- Fixed non-suspension 403 responses (such as unsupported region or subscription requirements) being misclassified as security verification and failing to clear on refresh after recovery.
- Added a proper transparent rounded mask to the application icon so it no longer renders as a white square on Windows desktops.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.21.0]

### 🇨🇳 中文

#### 新增与改进
- 中枢与活动日志列表新增每条请求的缓存命中率展示。
- 为中枢宿主卡片操作按钮补充文字说明并调整布局，操作意图更直观。
- 升级应用内自动更新验签机制，支持 `latest.json` 内嵌统一 Ed25519 签名清单，同时精简 Release 产物列表、移除冗余 `.sha256` 侧车文件（改用 GitHub 原生 SHA-256 校验；`v1.21.0` 保留过渡清单以确保旧版本平滑自动升级）。

#### 修复
- 修复账号专属出站代理弹窗的连通性测试按钮不可用问题，探测时严格隔离目标账号凭据并拦截指向本地网关的自环配置；同步修复全局出站代理带账密时的探测结果匹配。
- 修复多个 Antigravity 宿主共享会话目录时，切换宿主后会话来源仍沿用旧缓存导致标记错乱的问题。
- 修复账号触发安全验证时丢失验证链接或截断错误详情的问题，在弹窗中提供链接复制与打开入口，并在无链接场景下引导从官方宿主完成验证。
- 修复用量统计中侧栏提问克隆会话与多数据源合并导致的重复统计问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Added per-request cache hit rate display in both the Overview and Activity log lists.
- Added text labels and refined layout for Overview host card action buttons for clearer actions at a glance.
- Upgraded the in-app auto-update verification protocol to support an embedded unified Ed25519 manifest inside `latest.json`, while trimming redundant `.sha256` sidecars from Release assets in favor of GitHub's native SHA-256 digests (`v1.21.0` retains transitional per-asset manifests for seamless auto-updates from older versions).

#### Fixed
- Fixed the disabled connectivity test button in the per-account outbound proxy dialog, strictly isolating target account credentials during probes and blocking loopback configurations targeting the local gateway; also fixed result matching for global outbound proxy tests with credentials.
- Fixed stale host attribution when switching between Antigravity hosts sharing the same session directory.
- Fixed missing validation URLs and truncated error details when accounts trigger security verification, adding copy/open actions in the dialog and guidance to verify from an official host when no link is returned.
- Fixed duplicate usage counting caused by side-question cloned conversations and multi-source merging.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.20.0]

### 🇨🇳 中文

#### 新增与改进
- 正式支持 Linux 桌面端（x64 / ARM64，提供 `.deb` 安装包与 `.tar.gz` 压缩包），适配 `/proc` 端口归属与本地宿主路径探测、GNOME 系统出站代理读取，并直接使用原生系统托盘菜单。
- 官方模型页的账号选择器支持按可用与不可用分区展示账号，方便一眼识别当前可选账号。
- 重排界面增强（HUD）子代理弹窗布局，完整展示各子代理的路由账号与模型信息。
- 补齐应用窗口顶部的拖动与双击最大化区域，窗口操作更顺手。

#### 修复
- 调整前端构建打包链路，修复 `v1.19.2` 部分 Windows 安装包打开「会话」页时报 `m is not a function` 无法加载的问题（#47）。
- 修正子代理运行时的路由账号与额度归属统计偏差。
- 修复大请求体读取失败时未及时归还网关并发名额的问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Added official Linux desktop support (x64 and ARM64, shipping `.deb` packages and `.tar.gz` archives), with `/proc`-based host port attribution and path detection, GNOME system proxy lookup, and native system tray menus.
- Grouped accounts in the Official Models account selector into available and unavailable sections so usable accounts are easy to spot at a glance.
- Reorganized the Composer HUD subagent popover layout to clearly show each subagent's routed account and model.
- Completed window top drag and double-click maximize regions for smoother window handling.

#### Fixed
- Adjusted the frontend production bundling pipeline to fix the `m is not a function` crash when opening the Sessions tab on affected `v1.19.2` Windows builds (#47).
- Fixed routed account and quota attribution for running subagents.
- Released gateway concurrency slots promptly when reading oversized request bodies fails.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.19.2]

### 🇨🇳 中文

#### 新增与改进
- 调度阈值现在同时看 5 小时和周额度，避免 5 小时还够用时把登录主号的周额度跑空导致客户端无法发送。余量见底走降级或保底时，会先用备用号，实在没号再回退主号；任一窗口快到阈值也会把刷新缩短到 45 秒。
- 通过 Studio 启动的宿主，断开代理后直接切回直连透传，再连上就能恢复接管，不用反复重启宿主。如果接入的是原本没走网关的运行中宿主，会直接提示并给出快捷重启入口。
- 耗时命令转入后台运行后，中枢、托盘、HUD 和会话列表都会如实显示后台任务状态和数量，不再误判成空闲。
- 补齐 Windows 安装包的版本属性，同时缩减了安装包体积，降低被安全软件误报的概率。

#### 调整与修复
- 跟随上游调整移除独立的 Argon 额度条和唤醒项，统一为 Gemini 和 Claude 两个额度池；只要有可用额度窗口就放行，不再因为满额未用的桶缺少重置时间而被拦掉。
- 对齐官方登录授权流程与本地回调，遇到缺少项目 ID 的账号改为按需走官方流程获取真实项目，并清理此前残留的临时项目 ID。
- 修复新版客户端（2.34+）反复 401 探测导致的切代理卡顿和刷日志问题，去掉多余的代理转发特征头，无改写时直接透传官方模型目录。
- 托盘隐藏且半小时没流量时，后台非活跃账号巡检会自动放宽到 2~4 小时，全量刷新也会跳过已封禁账号，并去掉第三方动效库以减轻前端包体。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Quota thresholds now check both 5-hour and weekly windows so the signed-in host account doesn't run out of weekly quota while 5-hour quota still looks fine. Fallback paths drain backup accounts before falling back to the host account, and polling speeds up to 45s when either window nears the threshold.
- Hosts launched through Studio now switch to transparent passthrough when disconnected and resume interception on reconnect without restarting. Connecting to an already-running host that bypassed the gateway now shows a quick restart prompt.
- Long-running commands moved to the background are now tracked across Overview, Tray, HUD, and Sessions instead of showing as idle.
- Added standard version metadata to the Windows installer, reduced its file size, and lowered false-positive warnings from security software.

#### Fixed
- Removed standalone Argon quota rows and wake options to match the unified Gemini/Claude pools, and stopped blocking full-quota buckets that omit a reset time.
- Aligned OAuth login parameters and local callback handling, replaced synthetic project IDs with on-demand official onboarding, and cleaned up legacy placeholder project IDs.
- Fixed repeated 401 probe stalls and log spam on newer host builds (2.34+), stripped proxy-specific forwarding headers, and passed unmodified official catalogs straight through.
- Slowed idle background polling to 2–4 hours when hidden with no traffic for 30 minutes, skipped confirmed banned accounts during Refresh All, and dropped the third-party animation library to trim the frontend bundle.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.19.1]

### 🇨🇳 中文

#### 新增
- 桌面宿主（App、IDE、VS Code）支持配置附加启动参数，可在宿主配置弹窗或设置页直接填写。
- 账号页更多菜单新增「Google 常用链接」弹窗，收纳福利地区、订阅支付、安全服务等 18 条官方常用入口（含查看关联地区页），支持搜索、复制和浏览器打开。
- 自动更新改为启动、回前台（30 分钟冷却）和后台每 2 小时静默检查，不重启也能及时发现新版本。

#### 优化
- 调整中枢调度信息条的停留节奏与切换动效，新增鼠标悬停暂停，不再一闪而过。
- 统一中枢、日志、用量和弹窗在各主题下的底色与高亮色，活跃会话连线优先跟随当前主题色。
- 收紧精简模式活动日志的模型列宽，减少长邮箱与等级徽章被提前截断的情况。

#### 修复
- 修复更新下载点击后无即时反馈、连接阻塞无法取消以及自动安装偶发报错的问题，补充 macOS 写权限预检和失败时手动安装兜底。
- 修复提示词优化、标题生成、安全审查与子代理容易切到非主会话账号的问题，现在会优先跟随当前主会话账号。
- 修复 Windows 系统文本缩放下托盘右键菜单和浮窗右侧、底部被裁切的问题。
- 修复中枢顶部宿主卡片的更多菜单被容器裁切的问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added
- Optional extra launch arguments for desktop hosts (App, IDE, and VS Code) in the host config dialog and Settings.
- Grouped "Google Quick Links" dialog in the Accounts menu with 18 official links (region, billing, security, and terms) supporting search, copy, and browser open.
- Background update checks every 2 hours plus silent focus checks (30-minute cooldown), so running instances pick up new releases without restarting.

#### Changed
- Refined Overview dispatch ticker pacing and transitions with hover pause so updates stay readable.
- Aligned surface and accent colors across Overview, Activity, Usage, and dialogs under all themes, matching active session links to the active theme color.
- Narrowed the model column in compact Activity rows so long account emails and tier badges truncate less often.

#### Fixed
- Fixed update downloads lacking immediate feedback, stalled connections ignoring cancel, and intermittent auto-install errors; added macOS write-permission preflight checks and a manual install fallback.
- Kept prompt optimization, title generation, safety checks, and subagents on the main session's current account when eligible instead of switching away.
- Fixed Windows tray context menus and flyout popovers clipping on the right or bottom under system text scaling.
- Fixed the top host card's More menu on Overview getting clipped by the container.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.19.0]

### 🇨🇳 中文

#### 新增
- 拉起宿主前会先检查代理节点和官方模型目录，节点异常时弹窗给出重试或排查入口，避免把残缺模型列表带进客户端。
- 中枢顶栏新增模型目录预览，能直接看到当前目录来源、生效模型和已启用的自定义模型。
- 点击 Antigravity CLI 升级提示可直接复制对应平台的更新命令。
- 批量刷新额度时自动跳过需要重新登录的账号，不再反复报 `invalid_grant`；未接管代理的直连模式下也能识别子代理运行状态。

#### 调整与优化
- 移除「模型优先账号」调度策略，旧配置升级后会自动沿用原来的回退调度策略。
- 会话清理改为按实际模型调用深度判断，自动避开带子代理、大体积或置顶/运行中的会话。
- 窗口隐藏时不再频繁后台唤醒，WebView 异常退出后会自动恢复。

#### 修复
- 修复 Antigravity 2.34+ 重启后单号代跑误判并自动关闭的问题（#40），以及批量删除会话时实时通知 401 误报失败的问题。
- 适配 Argon 停供与新版高阶模型分组，修复高低阶 Pro 误判、续签网络抖动误标账号失效，以及令牌权限不足误罚整号的问题。
- 修复自定义服务商编辑与单模型开关偶发相互覆盖的问题，加固跨源凭据隔离。
- 修复 Windows 自动更新脚本中文乱码或中止、全局提示条超长文本溢出等问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added
- Pre-launch proxy and catalog checks before starting managed hosts, with retry and troubleshooting prompts when nodes fail so incomplete model lists are not injected.
- Live catalog preview in the Overview header showing the active source host, account, official groups, and enabled BYOK models.
- One-click platform update commands in the Antigravity CLI upgrade badge dropdown.
- Batch quota refresh now skips accounts that need re-login instead of repeating `invalid_grant` errors, and direct mode now detects active subagents.

#### Changed
- Removed the "Model-Priority Account" strategy; existing configs keep their previous fallback strategy after upgrading.
- Session cleanup now checks actual model call depth and protects sessions with subagents, large sizes, or pinned/running states.
- Reduced background wakeups while windows are hidden and added automatic WebView crash recovery.

#### Fixed
- Fixed single-account relay disabling itself after restarts on Antigravity 2.34+ (#40) and false failure errors on 401 live notifications during batch session deletion.
- Updated high-tier model and Argon handling, fixing Pro tier misdetection, transient refresh errors marking accounts invalid, and scope-insufficient errors penalizing whole accounts.
- Fixed provider edits and single-model toggles overwriting each other, and tightened cross-origin credential boundaries.
- Fixed Windows updater script encoding/parse issues and long text overflow in global snackbars.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.18.1]

### 🇨🇳 中文

#### 优化
- 适配官方配额调整（Argon 并入普通 Gemini 共享配额池）：当账号不存在独立 Argon 周配额桶时，完整卡片与精简卡片不再重复显示单独的「高级模型周额度」行，直接将 Argon、Carbon、Orchestrator 等模型能力标签及高级模型调度组的运行态徽章归并至 Gemini 区块展示，保持卡片高度紧凑对齐。

#### 修复
- 修正共享配额池下 Argon 模型的账号受限状态判定：当账号无独立 Argon 池且普通 Gemini 处于受限（Restricted）状态时，选号准入与模型优先调度评估同步拦截该账号。
- 修复提示词优化与标题生成等辅助请求的冷却预检范围过大问题：按目标模型族、实际消费配额池与具体模型精确判断冷却状态，避免账号仅 Claude 限流时误拦正常的 Gemini / Argon 辅助请求。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Changed
- Adapted account cards for unified Gemini quota pools (Argon merged into standard Gemini quota): when an account has no standalone Argon weekly bucket, full and compact cards omit the duplicate Advanced Weekly Quota row and merge Argon/Carbon/Orchestrator capability chips and runtime relay badges directly into the Gemini section.

#### Fixed
- Enforced `GeminiStatus == Restricted` filtering for shared-pool Argon requests across candidate admission and Model Dispatch evaluation while keeping standalone Argon pools isolated.
- Scoped auxiliary request cooldown checks (prompt optimization and title generation) to the target model family, consumed quota pool, and exact model so Claude rate limits no longer block healthy Gemini/Argon auxiliary calls.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.18.0]

### 🇨🇳 中文

#### 新增
- 子代理分角色路由与谱系视图：设置页新增子代理策略配置，支持官方默认、跟随主会话、固定模型三态切换，并可按 6 类内置角色或自定义子代理类型分别指定模型；会话列表新增子代理计数与按需展开的父子谱系面板（含耗时、费用对比与路由轨迹），删除主会话时自动清理独占子代理文件；活动流与 HUD 子代理浮层同步展示角色及策略命中标签。
- 未接管代理时的 HUD 账号与配额展示：宿主未开启代理接管或断开连接时，Composer HUD 可识别当前宿主登录账号，结合所选模型实时显示对应模型池的 5 小时与周配额余量，并在直连轮次结束后自动刷新。
- 全界面账号订阅等级徽章：为 Ultra、各档位 Pro、Enterprise 与 Free 提供分层的纯文字订阅徽章及 Ultra 金色卡片样式，并在账号页、模型管理、中枢、活动日志、托盘和批量筛查弹窗统一展示。
- 地区受限账号直达处理入口：当账号因地区暂不支持显示异常时，卡片与详情弹窗新增 Google 账户关联地区更改表单直达按钮及链接复制功能。

#### 优化
- 重构 Composer HUD 顶栏、底栏与展开浮层样式以贴合宿主明暗主题；解除顶眉账号与模型名的固定宽度截断并在中等窗口下保留模型名；将折叠入口移至输入框右上角，并将子代理胶囊移至指标行轮次统计左侧，减少长模型名下的排版挤压。
- 优化会话页与账号页交互：会话页顶栏直出快速筛选并新增上下文与体积排序，取消长标题 45 字截断、折叠角色前缀与工程路径，增加删除防误触分隔；账号页统一将状态标签与等级徽章靠右对齐，优化邮箱悬停复制反馈及卡片悬停聚焦效果，无可用许可异常补充具体的操作指引。
- 拆分单账号手动刷新通道并缩短全量批刷错峰间隔，提升刷新响应速度；提示词优化输入字符上限从 16000 提升至 24000（保持 32KB 字节上限），拦截纯斜杠指令或仅含芯片的无效输入。
- 降低后台资源占用：窗口隐藏或空闲待机时暂停高频轮询、事件推送与冗余动效绘制；超长报文展开前跳过同步 JSON 格式化；缓存总览、HUD、会话元数据与长上下文解析结果，并支持运行期日志文件自动轮转。

#### 修复
- 修复 Ultra 共享 Gemini 配额组被误归为独立 Argon 池导致接力查不到周配额的问题，兼容 Ultra 与 Pro 混池下的 Argon 校验及跨套餐同义编排模型转发；修复账号缺少项目 ID 时无法拉取额度、汇总桶缺少重置时间时误判满额，以及订阅层级被周期同步覆盖的问题。
- 修正 403 封禁提示为“反重力服务被封禁”，防止切号、续签与批量刷新覆盖封禁状态；允许对封禁账号发起切号，并在手动单刷时按需复核推理封禁状态。
- 缓解网络闪断导致的断路器误阻断，区分并细化账号池预检、网络传输与上游异常的错误来源和提示；收紧控制面与账号连接池隔离，脱敏开发者载荷中的 API Key 与 Cookie 请求头；修复 SSE 截断尾帧判定与 BYOK 生成速率回填。
- 修复旧宿主退出时反写旧凭据覆盖目标账号、宿主断开代理后 HUD 残留旧账号池路由与模型，以及提示词优化芯片重复挂载和全角冒号回写异常，并收紧提示词优化的宿主账号边界与限流保护。
- 过滤工作流与蜂群派生的子代理会话，修复会话列表滚动空白、重命名弹窗重复请求导致标题生成中断、账号卡片悬停顶部裁切、中枢调度栏箭头方向相反、批量刷新期间卡片无响应，以及身份不确定条目保存自定义计费覆盖规则后仍未计费的问题；改进 macOS 自动更新替换流程并修复下载状态机竞态。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added
- Per-role subagent routing and lineage view: configure subagent routing in Settings with Official Default, Follow Main Session, or Fixed Model modes, plus overrides by 6 built-in role buckets or custom subagent types. The Sessions list now displays subagent counts and an expandable parent-child lineage panel (latency, cost, and routing trace), cascades exclusive subagent cleanup on main session deletion, and surfaces role and policy-match tags in Activity and the HUD popover.
- Direct-mode HUD account and quota display: when proxy takeover is off or disconnected, Composer HUD identifies the currently signed-in host account, shows the 5-hour and weekly quota for the selected model pool, and refreshes asynchronously after direct turns.
- Unified subscription tier badges across the app: added distinct text tier badges for Ultra, Pro tiers, Enterprise, and Free along with gold styling for Ultra account cards across Accounts, Models, Overview, Activity, Tray, and batch screening dialogs.
- Direct region-change action for unsupported-location accounts: added an external link button and copy action to the Google account region association form on account cards and anomaly detail dialogs.

#### Changed
- Reworked Composer HUD styling to match host light/dark themes, removed fixed truncation limits on the header account and model pills at medium widths, moved the collapse trigger to the top-right of the input box, and relocated the subagent pill next to turn metrics.
- Improved Sessions and Accounts UX: surfaced quick filters and added context/size sorting on Sessions, lifted the 45-character title truncation, folded role prefixes and workspace paths, and separated the delete button; right-aligned status and tier badges on Accounts, refined hover copy feedback and card focus elevation, and clarified guidance for unlicensed accounts.
- Split single-account manual refresh from batch refresh queues with shorter stagger delays, raised the prompt optimizer character limit from 16,000 to 24,000 (within the 32 KB UTF-8 cap), and skipped pure slash commands or chip-only inputs.
- Reduced idle resource usage by pausing background polling, high-frequency event pushes, and idle animations when windows are hidden, deferring JSON pretty-printing on oversized payloads until expanded, caching Overview/HUD/session metadata, and adding runtime log file rotation.

#### Fixed
- Fixed Ultra shared Gemini quota groups being misclassified as standalone Argon pools, enabled mixed Ultra/Pro pool Argon validation and cross-tier equivalent orchestrator forwarding, synthesized and persisted fallback project IDs when `loadCodeAssist` omits `cloudaicompanionProject`, corrected missing reset-time summary buckets, and prevented periodic syncs from overwriting confirmed subscription tiers.
- Clarified 403 suspension copy as Antigravity service suspension, prevented account switching, token refresh, or batch refreshes from clearing suspended status, allowed switching suspended accounts, and added on-demand inference ban checks during manual single refresh.
- Mitigated false circuit-breaker trips on transient transport disconnects, distinguished account pool preflight errors from proxy/upstream failures, tightened control-plane and per-account connection pool isolation, redacted API key and Cookie headers in developer payloads, and fixed truncated SSE frame detection and BYOK generation speed reporting.
- Prevented exiting host processes from overwriting switched credentials, cleared stale proxy routing state in HUD after disconnecting the proxy, fixed prompt-optimizer chip duplication and full-width colon writeback, and enforced host account boundaries and cooldown throttling for prompt optimization.
- Filtered workflow and swarm subagent sessions from the main list, fixed blank session scrolling, duplicate title-generation requests on rename modal open, account card hover clipping, inverted Overview dispatch bar arrows, unresponsive cards during batch refresh, and unpriced custom override rules on uncertain-identity usage rows; hardened macOS auto-update staging and fixed download state races.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.17.2]

### 🇨🇳 中文

#### 新增
- 封禁与异常账号改用专门的状态卡片：不再显示一堆空的 `--%` 配额占位，直接按类型给出说明和快捷按钮（去申诉、重新登录、查看详情），同时保留封禁前的金色/普通 Pro 徽章区分，并禁用封禁账号的切号与唤醒。
- 账号池冷却和粘性会话状态支持持久化，重启 Studio 不会丢调度状态；活跃账号余量快到换号阈值时会自动加密刷新。
- 会话标题生成与提示词优化统一执行逻辑并记入调用日志，方便按用途筛选和核对用量。

#### 优化
- 账号列表活跃上浮支持短暂保留与鼠标悬停冻结，精简卡片直接标出当前在用的模型组；重写了异常状态和重新登录提示文案。
- 调整托盘面板与右键菜单布局，增加单请求切号上限与大请求体并发保护，并按页面拆分前端生产资源包。

#### 修复
- 适配 Antigravity App 2.34+ 取消命令行 `--csrf_token` 的变化，改为通过本地网关入站请求和切号记录识别当前登录账号，恢复账号页「当前登录」标记与模型页默认账号跟随。
- 修复删除账号后又被宿主自动导回的问题；删除当前登录账号前会弹出明确提醒。
- 修复上游算力不足（503）误触发全池熔断、429 限流后反复选中已耗尽账号，以及总览页刷新时漏掉刚完成请求的问题。
- 修复底栏 HUD 挤占输入框、拖拽闪烁与新会话残留旧状态的问题，窄屏下改为自动精简字段不再折行堆叠。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added
- Replaced empty `--%` quota rows on suspended and error accounts with dedicated status cards and direct actions (Submit appeal, Sign in again, View details), preserving prior Gold/Standard Pro badges while disabling account switching and wake for suspended accounts.
- Persisted account pool cooldown and sticky-session state across restarts, and shortened quota polling intervals when an active account approaches the switch threshold.
- Unified execution and activity logging for session title generation and prompt optimization so usage and purpose filters stay consistent.

#### Changed
- Added short retention and hover-freeze to active account promotion, showed active model groups on compact cards, and rewrote anomaly and re-login copy to be clearer.
- Reworked the tray popover and context menu layout, capped per-request failover hops with large-body concurrency guards, and split frontend production bundles by screen.

#### Fixed
- Adapted to Antigravity App 2.34+ removing `--csrf_token` from `language_server` arguments by observing authenticated host requests through the local gateway and confirmed switches, restoring the "Signed in" badge and default official catalog account.
- Prevented deleted accounts from being automatically re-imported from hosts and added a confirmation warning before removing the currently signed-in account.
- Fixed upstream capacity 503 errors tripping the entire pool circuit breaker, 429 retries re-picking exhausted accounts, and Overview drops of completions arriving during a refresh.
- Fixed bottom HUD layout crowding, drag flicker, stale data in new conversations, and narrow-width line wrapping.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.17.1]

### 🇨🇳 中文

#### 新增与优化
- 选号列表支持按订阅等级分组排序，主页锁定列表支持同步排序（#35）。
- 调整客户端界面增强启用成功的提示文案，表述更简洁直观。

#### 修复
- 修复开启多账号调度并连接 Antigravity 时，未登录、登录新账号或切号重启恢复期拉取官方模型目录返回 `502`，进而导致 `GetUserStatus` 丢失邮箱、卡死登录与切号确认的死锁问题。
- 修复 Windows 端切号时系统凭据（`CredWriteW`）超出 2560 字节上限失败的问题（超限时自动剥离非必需 `id_token` 并在调用前校验上限）。
- 修复 Windows 端切号杀停 Electron 进程树（`taskkill /F /T`）偶发非零退出码误判失败，以及重启后未等待冷启就绪即判为需手动重启的问题。
- 修复费率目录自动同步缺失，以及新模型费率匹配与客户端界面增强重复计费的问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added & Changed
- Grouped account selection lists by subscription tier and supported sorting for the home pinned list (#35).
- Simplified the success notification message when enabling Client UI Enhancement.

#### Fixed
- Fixed a deadlock when multi-account relay is enabled and Antigravity signs in or restarts during an account switch: `fetchAvailableModels` previously returned `502` before the host email was synced, causing `GetUserStatus` to omit `email` and blocking both sign-in and switch confirmation.
- Fixed Windows `CredWriteW` failures when credential payloads exceed the 2560-byte limit by stripping non-essential `id_token` and validating payload size before calling Win32 APIs.
- Fixed Windows Electron process-tree termination races (`taskkill /F /T` returning non-zero when child processes exit early) and added short polling after host restart to confirm active accounts once `language_server` finishes cold start.
- Fixed missing automatic pricing catalog synchronization, new model rate matching, and duplicate billing in Client UI Enhancement.

#### macOS Installation Note
- If macOS reports the app is "damaged" or "cannot be opened" after installing from a verified official release, run in Terminal: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

## [1.17.0]

### 🇨🇳 中文

#### 新增
- 新增官方模型目录来源与账号隔离：模型管理页支持按「来源应用」与「使用账号」获取官方模型列表，并在宿主切号或登出时自动同步或清空旧快照，防止旧版客户端或不同账号子集覆盖全局参数；账号池调度弹窗与子代理设置统一同步最新目录。
- 新增模型可用上下文可视化与压缩滑块调节：模型卡片底部新增可用上下文进度条；上下文窗口配置弹窗支持拖动滑块微调压缩预备线（遵循缓冲下限边界）、边界快选与一键还原，并补充各参数说明。
- 新增应用升级信标、后台下载与在途会话护航：侧栏底部新增常驻升级信标（支持收起为精简条）并在托盘底栏展示升级状态药丸，支持跨窗口拉起更新弹窗及轻量模式下的状态衔接；更新弹窗支持后台下载与结构化 Markdown 双语日志展示，下载校验就绪后结合在途会话空闲防抖避免重启中断流式回复。
- 新增客户端界面增强自动协调与会话均值展示：支持自动协调重连、先启用再打开对话框及开启 HUD 时由 Studio 拉起 Antigravity App 自动附带调试端口；合并顶栏入口为统一管理弹窗并展示诊断指引；对话底栏按需展示当前会话平均首字、耗时与生成速率，空会话自动隐藏不占位。
- 新增提示词优化模型选择与调用日志观测：默认依据官方目录轻量任务角色选用推荐模型，支持手动固定官方模型或已探测通过的 BYOK 变体（模型不可用时提醒重选，总超时上限 60 秒）；Studio「调用日志」记录提示词优化调用与操作 ID 并新增「调用用途」筛选维度，保留真实用量统计而不污染主会话性能指标。
- 新增模型优先账号排障筛选与账号快捷入口：模型优先账号配置列表自动排除已移出、凭据失效、受限、异常、429 限流、不支持及额度耗尽账号，已选但当前不可用的账号保留为可移除标签提示；账号页顶栏公共菜单整合「领取 Pro 福利」与「更改账号关联地区」快捷链接复制。

#### 优化
- 优化提示词优化输入体验与隔离性：保留输入框中的 Lexical Skill 芯片与图片/媒体节点，仅抽取用户文本润色并支持无需全选一键全量替换；按会话独立隔离优化进度，支持加载中点击停止。
- 优化客户端注入界面跟随能力与隔离性：悬浮条与详情面板全面跟随 Studio 中英文界面语言，并根据宿主输入框实时适配明暗与透明配色；切换或新建会话时彻底清除旧指标，严格限定本地文档主世界与会话去重，避免页面导航后误注入或向旧会话回传。
- 优化账号卡片与模型页排版及文案：账号卡片能力区采用精简短标签横向折行直接列出全部模型，并统一可用、即将停供与不可用状态下的芯片外观与前置圆点配色；统一模型管理页官方列表工具栏文案、悬浮提示与连通性测试表述；移除界面增强列表冗余的端口与窗口数展示。
- 优化系统内存与流式处理开销：减少 Gemini 流式工具参数复制、HUD 配置读取及会话统计扫表开销，移除无消费者的拓扑事件订阅；忽略版本更新时同步清理缓存、取消在途下载并保持主窗与托盘状态一致。

#### 修复
- 修复流式报错归因误判与单模型 400 粘性死绑（#34）：官方透传遇到 4xx/5xx 非流式 JSON 错误时不再误判为传输中断；识别模型或思考档位不受支持的 400 错误，仅对该账号对应模型做 15 分钟冷却并切号接力，不影响该账号在其他正常会话的绑定，全池拦截时准确归因为模型不支持而非 429 限流。
- 修复官方模型目录新增 `thinkingLevel=100` 与 `XHigh` 思考档位解析缺失的问题，并在子代理思考配置校准中正确识别 `XHIGH`，避免被误判为 `HIGH`。
- 修复保存或刷新 BYOK 模型时覆盖供应商声明的输入输出能力的问题，并保留与接口能力相符的手动设置。
- 修复总览紧凑卡片中 VS Code 宿主展示名不一致及客户端别名重复并列的问题；修复 Tooltip 误匹配 `max-w-full` 导致布局撑满整行的问题。
- 修复 BYOK 重试前未释放上游响应、恢复宿主配置失败时未保留接管收据、注销日志监听器并发竞态，以及参数插值 `$` 转义导致会话提示文案异常的问题。

#### 安装提醒（macOS）
- macOS 安装或覆盖升级后若系统提示“已损坏”或“无法打开”，请在确认安装包来自官方 Release 且校验无误后，打开「终端」执行以下命令移除隔离标记：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

### 🌐 English

#### Added
- Added per-host and per-account official catalog isolation: the Models toolbar lets you select the source app and account for official model catalogs, syncing or clearing stale snapshots on host account switches or sign-outs so smaller client subsets do not overwrite global parameters; relay config and subagent settings subscribe to the unified catalog store.
- Added model context usage bars and compaction threshold slider: model cards display an available context progress bar, and the context policy dialog adds a slider to fine-tune the compaction threshold (within buffer bounds), quick boundary presets, one-click reset, and field descriptions.
- Added sidebar update beacon, background downloads, and in-flight session protection: replaces the Settings dot with a collapsible sidebar update beacon and a compact tray status pill that opens the update dialog across windows (including Lightweight Mode); enables background downloading with structured Markdown release notes and an idle-debounce guard so restarts do not cut off active streaming sessions.
- Added Client UI Enhancement auto-reconciliation and session averages: supports automatic reconnection, enabling HUD before a composer input opens, and launching Antigravity App with the remote debugging port enabled; consolidates header controls into a single popover and shows current-session average TTFT, duration, and speed in the footer when available while collapsing empty sessions cleanly.
- Added prompt optimization model selection and Activity tracking: picks the lightweight default from the official catalog or lets you pin an official model or verified BYOK variant (with unavailability warnings and a 60s total budget); Studio Activity Logs record prompt optimization calls with operation IDs and a new Purpose filter while keeping them out of main-chat latency statistics.
- Added unavailable/429 filtering in model-first routing and account utility links: excludes removed, invalid-credential, 403/error, 429 rate-limited, unsupported, and exhausted accounts from the candidate grid (retaining unavailable selections as removable chips), and adds quick copy links in the Accounts header menu for Claim Pro Benefits and Change Account Region.

#### Changed
- Improved prompt optimization reliability and isolation: preserves Lexical skill chips and image/media nodes while extracting only user text, replaces composer text in one click without manual selection, and isolates progress per conversation with click-to-stop support.
- Improved Client HUD localization, adaptive theming, and session isolation: syncs HUD language with Studio settings, adapts colors dynamically to the host input area, clears stale metrics when switching conversations, and confines bridge bindings to verified local main-world frames with duplicate-session cleanup.
- Refined Accounts and Models presentation: displays all account model badges inline with wrapping short pills and unified status dots (available, retiring soon, unavailable), clarifies Models toolbar and connectivity test wording, and removes redundant port/target counters from the UI enhancement host list.
- Reduced runtime overhead by eliminating redundant Gemini streaming parameter copies, full-config clones in HUD reads, duplicate session scans, and unused topology subscriptions; ignoring an update now clears caches, cancels in-flight downloads, and keeps the main window and tray in sync.

#### Fixed
- Fixed streaming error attribution and model-unsupported 400 sticky lock-in (#34): stopped misclassifying non-SSE 4xx/5xx JSON error responses as transport failures; detects model/thinking-level unsupported 400 responses, applies a 15-minute per-model cooldown, triggers quota refresh, and relays to another healthy account without clearing unrelated bindings or misreporting full-pool blocks as 429 rate limits.
- Fixed official catalog parsing for `thinkingLevel=100` and `XHigh` reasoning levels, ensuring subagent thinking calibration recognizes `XHIGH` instead of falling back to `HIGH`.
- Fixed BYOK model saving and catalog refreshes overwriting provider-declared input/output capabilities, preserving valid manual settings.
- Fixed inconsistent VS Code display names and duplicate client aliases in Overview compact columns, as well as `StudioTooltip` substring-matching `max-w-full` as `w-full`.
- Fixed upstream response leaks before BYOK retries, missing takeover receipts when host restore fails, activity store listener teardown races, and `$` escape issues in localized parameter interpolation.

#### Installation Notes (macOS)
- If macOS reports that the app is “damaged” or “cannot be opened” after installing or upgrading from a verified official release, run this command in Terminal to clear the quarantine attribute: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`

---

## [1.16.0]

### 🇨🇳 中文

#### 新增
- 新增客户端界面增强：支持在运行中的客户端对话界面内直接显示实时状态栏与悬浮详情窗，查看当前调度阶段、路由归因、账号余量、生成速率与上下文窗口占用，识别 8 类常见报错，并在输入框旁提供一键提示词优化按钮与可配置的优化模型选项。
- 新增模型优先账号调度：将模型分流升级为模型优先账号三层调度，支持按具体模型配置优先使用的账号序列，自动解析上游模型标签、推荐状态及默认排序。
- 新增自定义模型计费规则：在用量排行与设置页新增计费规则配置弹窗，支持检索并关联官方定价目录、设置五维自定义单价或标记为免费，并支持针对聚合通道切换按绑定或按响应模型算价；同时补充了常见公共自定义服务商的定价匹配。
- 新增调用日志会话聚落与精简表格：支持按父会话聚合同父子代理请求；新增高信息密度的精简表格模式（默认展示时间、动作、会话、模型、账号、首字、耗时、速率与上下文），并支持在时间流水、精简表格与完整卡片间切换，同时提供双栏筛选工作台与后台安全审查过滤。
- 新增客户端目录来源选择与按需重启：模型管理官方目录支持按客户端来源切换（自动识别各客户端完整参数），防止旧版客户端小目录覆盖全局模型；切换账号弹窗支持逐个勾选是否在更新凭证后自动重启对应客户端。
- 新增单号或空池状态保护：当账号不足 2 个或调度池内仅剩当前客户端自身账号时，自动关闭多账号调度并禁用切换开关（仅保留非宿主备用号代跑时仍可开启）。

#### 优化
- 优化自定义服务商与模型卡测试交互：将单模型测速状态移至卡片底栏右侧避免能力标签折行，支持未测模型一键测速；服务商顶部合并测试结果与重测胶囊，新增批量测速等待态、仅重试失败模型以及失败诊断直达。
- 优化会话列表台账化与统计对齐：将离散会话卡片改造成统一台账布局，对齐轮次、模型调用次数、上下文水位环与体积；补全本地会话耗时解码与图片附件体积估算。
- 优化中枢与调用日志视觉及交互：消除数据刷新引起的列表闪动并保持聚落展开状态；统一视图切换菜单与日志页头控件；优化全链路拓扑图的节点排序与连线曲率，避免多节点连线交叉或溢出；全面提升明暗双主题下的状态徽标对比度。
- 优化账号卡片动态标签：账号卡片按接口下发数据动态渲染模型能力徽标，并统一配额名称与中文化标签提示。
- 优化高并发与内存性能：降低前端列表与高频在途状态的重绘开销，改用纯 CSS 骨架屏；后端在非流式请求同步开启 HTTP/2 连接协商、改用无锁配置快照并解耦账号写盘锁。

#### 修复
- 修复流式传输与调度稳定性问题：修复流式数据偶发死锁、缓冲池竞态及漏计思考 Token 导致速率缺失的问题；不再把上下文超限或用户主动取消计入账号断路器异常，并正确解析上游限流退避时间。
- 修复客户端适配与热更新问题：修复关闭多账号调度后中枢卡片账号空白、扩展读取活跃账号异常及部分客户端目录字段解析报错；修复提示词优化故障转移异常；修改模型上下文配置后明确提示重启对应客户端生效；修复应用更新下载状态竞态与临时安装脚本冲突。
- 修复接口与后台并发问题：修复 OAuth 登录结束并发丢号、单客户端并发探测锁竞争、未走网关的本地步骤误触发界面活跃状态，以及组件卸载时提示定时器未清理的问题。

### 🌐 English

#### Added
- Added Client UI Enhancement: displays a live status bar and floating detail popovers directly inside supported client chat windows, showing routing stage, account attribution, remaining quota, throughput, context window occupancy, and 8 diagnostic error categories, alongside a one-click prompt optimizer button and configurable optimizer model.
- Added model-first account routing: upgraded model routing to a three-tier model-first strategy supporting per-model priority account preferences and parsing upstream model tags, recommended flags, and default sort indices.
- Added custom model pricing rules: introduced a pricing rule editor in Usage rankings and Settings to link official pricing catalog entries, set five-dimension custom unit rates or mark models free, and choose binding-level or response-level scope for aggregated channels, along with fallback pricing namespace matching for public BYOK providers.
- Added Activity session clusters and compact table view: groups subagent requests under their parent session and adds a dense compact table mode (time, action, session, model, account, TTFT, duration, speed, and context), switchable with timeline and full card modes alongside a dual-pane filter workbench and background review exclusion.
- Added client catalog source selector and optional restart on switch: lets you choose the client source for official model catalogs (preserving full host parameters so older client subsets do not overwrite the global catalog), and lets you toggle per-client automatic restart when switching accounts.
- Added empty or single-host pool protection: automatically disables multi-account relay and its toggles when fewer than two accounts exist or only the active client account remains (while keeping relay available when a non-host backup account is usable).

#### Changed
- Improved BYOK provider and model card connectivity testing: moved per-model latency status and test triggers to the card footer right to avoid capability pill wrapping, merged provider header test metrics with a retest action, and added pending states, retry-failed-only, and direct failure diagnostics.
- Redesigned Sessions into a unified ledger layout: aligned turn counts, model call counts, context gauges, and storage size in fixed columns, while decoding local session durations and estimating image attachment tokens by resolution.
- Refined Overview and Activity visuals and controls: eliminated list flicker on refresh while keeping clusters expanded, unified view menus and page header controls, ordered topology node wiring to eliminate crossed lines and overflow, and increased status badge contrast in both light and dark themes.
- Dynamic account card badges: rendered account model capability pills dynamically from upstream metadata with localized descriptions and unified quota labels.
- Improved concurrency and memory efficiency: reduced list and in-flight re-renders using shallow checks and pure CSS skeletons, enabled HTTP/2 negotiation for non-streaming client connections, and switched config reads to lock-free snapshots.

#### Fixed
- Fixed streaming and relay stability issues: resolved streaming response deadlocks, buffer pool races, and missing thinking-token speed metrics; exempted context-overflow and client-canceled requests from circuit-breaker counts while honoring upstream retry-after durations.
- Fixed client integration and updater races: fixed blank account cards in Overview when relay is disabled, extension active-account detection, object-shaped project catalog parsing, and prompt optimizer fallback routing; added explicit client restart prompts after editing context limits and resolved update download/script race conditions.
- Fixed auth and background concurrency bugs: prevented OAuth finish race losses, serialized single-client probe invalidation, blocked unproxied local steps from marking Studio active, and cleaned up copy-toast timers on unmount.

---

## [1.15.0]

### 🇨🇳 中文

#### 新增
- 新增托盘悬浮面板与自定义右键菜单：在 macOS 和 Windows 左键点击托盘图标可弹出悬浮窗，只读查看账号池余量、最近调度记录与用量排行和分时趋势；右键弹出与主应用一致的主题菜单，支持快捷启停网关与切换调度策略。
- 新增轻量模式：在托盘底栏或设置开启后，关闭主窗口会自动销毁界面并隐藏 macOS Dock 图标，跳过启动期全盘用量扫描并回收闲置内存；从托盘或再次启动应用时可随时恢复主窗口。
- 新增 macOS 菜单栏多指标监控：支持在状态栏展示处理中会话数、今日平均耗时、生成速率或最近使用模型，提供极简、微标签和纯图标样式及设置页实时预览。
- 新增全链路模型上下文水位与压缩观测：在中枢、会话列表、调用日志与托盘调度中实时展示当前上下文水位与物理窗口占用率，支持查看系统提示词、工具、对话、MCP 与技能五类占用拆解；识别上下文压缩任务并展示压缩前后对比指标。
- 新增中枢与调用日志隐私模式：顶栏增加隐私模式开关，开启后自动脱敏项目名称、会话标题、会话 ID 与流转账号邮箱。
- 新增 Vertex AI 服务账号接入与更多服务商预设：自定义服务商（BYOK）支持通过 Google Vertex AI 服务账号 JSON 凭据鉴权与项目/区域路由，并复用全局出站代理；新增 OpenAI、Anthropic、Google Gemini、Google Vertex AI、xAI Grok、NVIDIA NIM、Hugging Face 与 DeepInfra 预设模板。
- 新增账号封禁诊断与流式接口探测：额度刷新、网关调度与唤醒支持识别服务禁用、违反服务条款或项目挂起等封禁账号，自动清空虚假满额、移出调度并提供申诉外链；接口调试支持流式生成探测与可用模型动态选择。
- 用量页支持按多选模型过滤并在切换页面时保留筛选条件；会话卡片支持直接展示累计 Token 消耗。

#### 优化
- 统一中枢调度与调用日志卡片流布局，展示关联工作区来源、会话标题、细粒度文件与多智能体操作动作以及安全审查等后台任务用途，并在宽屏下自动展开长邮箱与文件路径。
- 优化单账号唤醒速度与进度反馈：收到首个生成文本片段后立即结束流式请求并合并初始化查询，界面实时推送各模型族唤醒进度。
- 优化自定义服务商配置向导的卡片排版，并修复全局标签管理中未绑定账号的标签不显示的问题。
- 优化运行时内存占用与扫描效率：减少可见窗口期间的冗余内存修剪与重复统计查询，跳过未变更凭据的重复落盘，并对本地会话库采用增量解析。

#### 修复
- 修复在部分终端或脚本工具链环境下从界面拉起宿主应用、IDE 或 VS Code 时点击无反应的问题。
- 修复 Gemini 与 Vertex AI 自定义模型接入时的请求外壳兼容问题，以及跨模型或跨通道续聊时因思考状态校验导致的 400 报错，并保留完整的模型显示名称与路径前缀。
- 修复 Windows 下背景扫描、工作区迁移与删除会话竞争文件句柄导致的占用冲突，并在启动时自动补齐历史活动日志表缺失列。
- 修复账号唤醒在配置本地代理地址时误走调度网关触发换号的问题；常规网络或服务端异常不再将账号误标为受限状态。
- 修复宿主端重命名会话后被旧标题覆盖、macOS 状态栏图标循环重绘导致偶尔无法弹出面板，以及活动日志变动后用量汇总缓存未及时更新的问题。

### 🌐 English

#### Added
- Added tray popover panel and custom context menu: left-clicking the tray icon on macOS and Windows opens a floating panel to inspect pool balances, recent dispatches, top models, and usage trends; right-clicking opens a themed menu for quick gateway toggles and routing strategy switches.
- Added Lightweight Mode: available in the tray footer and Settings, closing the main window tears down the WebView, hides the macOS Dock icon, skips startup full-disk usage scans, and trims idle memory; the main window restores on demand from the tray or relaunch.
- Added macOS menu bar multi-metric monitor: displays active sessions, today's average duration, throughput, or latest model in the status bar with compact, badge, and icon-only styles plus live preview in Settings.
- Added end-to-end model context gauge and compaction tracking: shows live context usage and physical window occupancy across Overview, Sessions, Activity, and the tray, with a 5-category breakdown (system prompt, tools, conversation, MCP, skills) and before/after metrics for compaction tasks.
- Added Privacy Mode in Overview and Activity headers to mask project names, session titles, session IDs, and routed account emails.
- Added Google Vertex AI service-account JSON authentication (with project/region routing and shared outbound proxy support) and new provider presets for OpenAI, Anthropic, Google Gemini, Google Vertex AI, xAI Grok, NVIDIA NIM, Hugging Face, and DeepInfra.
- Added account ban diagnostics and streaming API debug probing: quota refresh, routing, and quick wake now detect disabled services, ToS violations, and suspended projects, clearing false full quotas, isolating affected accounts, and surfacing appeal links; API debug supports streaming probes and dynamic model selection.
- Added multi-model filtering in Usage (persisted across tab switches) and cumulative token badges on session cards.

#### Changed
- Unified Overview and Activity feeds into a shared card layout displaying workspace origin, session titles, file-level and multi-agent actions, background task classifications, and adaptive expansion on wide screens.
- Accelerated single-account wake by closing the stream on the first generated text chunk, merging redundant setup requests, and pushing per-family progress updates in real time.
- Improved the BYOK provider wizard layout and ensured unassigned global tags remain visible in filter bars.
- Reduced memory footprint and database overhead by throttling trims while windows are visible, skipping unchanged credential writes, and switching local session database parsing to incremental decoding.

#### Fixed
- Fixed host app, IDE, and VS Code launch failures caused by inherited runtime environment variables when Studio is started from terminal or script toolchains.
- Fixed Gemini and Vertex AI BYOK request/response envelope unwrapping and 400 errors from incompatible thinking signatures when switching models mid-conversation, while preserving full model display names and path prefixes.
- Fixed Windows SQLite file-sharing conflicts between background scans, workspace moves, and session deletion, and auto-migrated missing columns in legacy activity log tables on startup.
- Fixed account wake routing through the local gateway instead of directly to upstream, and stopped marking transient 5xx/network errors as restricted accounts.
- Fixed host-side session renames being overwritten by stale titles, macOS status-bar icon redraw loops blocking clicks, and stale usage summary caches after activity log updates.

---

## [1.14.1]

### 🇨🇳 中文

#### 新增
- 账号卡片菜单支持快捷唤醒指定账号，直达模型与提示词配置并执行探测，探测完成后自动刷新该账号配额。
- 模型选择列表中支持行内编辑并保存各服务商模型的自定义显示名称。

#### 优化
- 配额计算与显示统一为两位小数精度（0.01% - 99.99%），避免微量消耗被四舍五入显示为满额，或微小余量被误判为耗尽。
- 精简子代理配置策略为「跟随主模型」与「全局指定模型」两档，移除易混淆的只读档位标签。
- 优化账号池控制栏空间布局，移除额度胶囊中与分组页签重复的模型族名称，精简开关状态文案，防止窄窗口下折行挤压。

#### 修复
- 修复 Windows 热更新在非默认安装路径下被安装至 AppData 导致拉起旧版的问题，并在退出后增加进程句柄释放缓冲与超时保护，避免写锁冲突导致静默安装中止。
- 修复网关调用子代理触发 400 报错的问题；调整为在网关代理入口按会话实时重写目标模型与思考配置，移除目录档位覆写，并排除后台非对话预检请求，避免思考档位冲突。
- 修复解析服务商模型目录时丢失命名空间前缀导致同名覆盖的问题。

### 🌐 English

#### Added
- Quick wake from account cards: trigger quick wake directly from any account's action menu to configure models and prompts in a compact modal, automatically refreshing quota upon completion.
- Custom model display names: inline editing and saving of model display names in the model selection list.

#### Changed
- Quota display precision to two decimal places: remaining quota percentages and pool averages now calculate directly from fractional balances, clamping non-empty/non-full values between 0.01% and 99.99% to avoid rounding errors.
- Simplified subagent settings: consolidated subagent execution strategies into "Follow Primary Model" and "Globally Specified Model", removing redundant read-only tier labels.
- Compact account pool control bar: removed duplicate family labels in quota badges and trimmed toggle texts to prevent wrapping in narrow viewports.

#### Fixed
- Windows hot update installation failure: fixed directory drift on non-default install locations and added process handle release buffers and timeout protections to prevent file lock conflicts during silent updates.
- Subagent 400 errors during model dispatch: models and thinking configs are now rewritten per-session in the proxy gateway, preventing background health checks from being assigned high-tier models with incompatible thinking tiers.
- Stripped provider model namespace prefixes: preserved complete model paths when upstreams return leaf names, preventing namespace collisions across same-named models.

---

## [1.14.0]

### 🇨🇳 中文

#### 新增
- 长会话塞满历史截图或大文件触发 413 报错时，自动摘除早期轮次的图片与附件重发，保留近期上下文继续对话。
- 单次生成请求大小上限提升到 256 MiB。
- 检测 Antigravity 客户端配置的外部企业网关，发现冲突时提示待更新，不改动原有外部配置。
- 自定义服务商（BYOK）模型拒绝 `reasoning_effort` 等可选参数时，自动去掉不支持的字段重发。
- 流式请求空闲时发送保活帧，出站 HTTP/2 连接定期发送 Ping 探针，减少代理或 NAT 环境下长连接静默断开。
- 设置页「关于」标签支持显示新版本红点提示。

#### 修复
- 官方模型的长对话自动压缩配置现在能被客户端正常识别。
- 中途切换模型续聊时，不再因旧模型的思考状态或工具调用顺序报错；上游 gzip 响应也能正常解压。
- 生成请求固定使用 900 秒超时，不再被短请求超时覆盖。
- 额度刷新遇到 401 时，不再残留旧余量和正常状态；重登或恢复后自动切回可用。
- 请求遇到 429 限流但本地仍显示有余量时，立即触发该账号额度刷新；账号池仅处于短暂冷却时最多等待 5 秒后重选。
- 统一账号卡片、候选门槛与排序的额度口径，不再用 5 小时窗口充当缺失的周窗口，窗口到期时自动重排。
- 额度自动刷新显示真实倒计时，批量刷新中单个账号完成后立即停止旋转动画。
- 迁移会话工作区后直接同步客户端内存摘要，无需重启客户端即可生效；同时支持带注释与尾逗号的 `settings.json`。
- 非交互式 CLI 会话不再被误判为损坏会话或回退显示首条长 Prompt。
- 中途断开的请求不再计入平均耗时和吞吐速率统计。

### 🌐 English

#### Added
- When a long session hits a 413 payload limit from accumulated screenshots or attachments, earlier inline media is stripped and the request is retried automatically while keeping recent context intact.
- Increased the single generation request size limit to 256 MiB.
- Detects external enterprise gateway configurations in Antigravity clients and marks conflicts as needing update without modifying external files.
- Automatically drops unsupported optional parameters such as `reasoning_effort` and retries when rejected by a BYOK provider.
- Sends keepalive frames on idle streams and enables HTTP/2 ping probes on outbound connections to prevent silent drops behind proxies or NAT.
- Added an update indicator dot on the "About" tab in Settings.

#### Fixed
- Context compression settings for official models are now written to the client experiment field so auto-compression takes effect.
- Switching models mid-conversation no longer fails on prior thinking blocks or tool-result ordering, and gzip-encoded upstream responses are decompressed properly.
- Generation requests now consistently use the 900-second timeout instead of falling back to the short API timeout.
- A 401 error during quota refresh now clears stale quota snapshots and marks the account expired, recovering automatically once re-authenticated.
- Upstream 429 rate limits on accounts showing remaining local quota now trigger an immediate quota refresh, and selection waits up to 5 seconds when eligible accounts are in brief cooldown.
- Aligned quota calculations across account cards, admission thresholds, and sorting; missing weekly windows are no longer backfilled from 5-hour windows, and lists re-sort when windows expire.
- Auto-refresh shows a live countdown, and per-account spinners stop as soon as each account finishes refreshing.
- Moving a session across workspaces updates the running client summary in memory without requiring a client restart, and `settings.json` files with comments or trailing commas are now supported.
- Non-interactive CLI sessions are no longer misclassified as corrupted or shown with a raw long prompt fallback.
- Interrupted responses are excluded from average duration and throughput calculations.

---

## [1.13.0]

### 🇨🇳 中文

#### 新增
- 调用日志支持按时间范围切片，日期选择器可自定义区间。

#### 修复
- 自动更新清理旧安装包时，不再误删下载目录里同名的其他文件。
- 设置 `NO_PROXY` 后，本应直连的地址不再走代理。
- 重新登录账号后，凭据不会再被过期的刷新结果覆盖。
- Claude 筛查不再把凭据过期误判为账号受限。
- 备用账号预览与实际选号一致，不再推荐其他客户端正在登录的账号。
- 未检测到客户端登录时，默认主号不再被置顶。
- 会话在多个客户端重复出现时，重命名会提示哪些位置更新失败。
- 读取配置或运行状态失败时，不再显示默认值或误报「网关已停止」。
- 用量统计和数据图表不再出现无 Token 的占位模型。
- 「平均耗时」只统计成功完成的会话，失败与限流不再拉低均值。
- 模型耗时面板查询失败时提示加载失败，不再显示「暂无数据」。

### 🌐 English

#### Added
- Activity logs can now be sliced by time range, with a custom date-range picker.

#### Fixed
- Update cleanup no longer deletes unrelated files with similar names in the downloads folder.
- `NO_PROXY` is now respected, so hosts meant to connect directly no longer go through the proxy.
- Credentials are no longer overwritten by stale refresh results after signing in again.
- Claude screening no longer reports an expired credential as a restricted account.
- Backup account previews match actual selection and no longer suggest accounts signed in by other clients.
- The default primary account is no longer pinned when no client login is detected.
- Renaming a session that exists in several clients now reports which locations failed to update.
- Configuration and status read failures no longer show defaults or a false "gateway stopped".
- Placeholder models without tokens no longer appear in usage statistics and charts.
- "Average duration" only counts successfully completed sessions, so failures and rate limits no longer skew the mean.
- The model latency panel now reports a load error instead of "no data".

---

## [1.12.6]

### 🇨🇳 中文

#### 修复
- 修复账号页面切换到 Claude 标签后，离开再回来会重置回 Gemini 的问题；搜索关键词、标签筛选、层级筛选和排序方向等视图状态现在也会保留。
- 改进 Windows 平台的自动更新流程：点击「安装并重启」后，应用会先完全退出、再静默安装、安装完成后自动重启，不再需要手动关闭进程或重新打开应用。

### 🌐 English

#### Fixed
- Fixed the accounts screen resetting back to the Gemini tab after navigating away and returning; search query, tag filter, tier filter, sort mode and sort direction are now preserved across page switches.
- Improved the Windows auto-update flow: clicking "Install and Restart" now fully quits the app, silently runs the installer, and automatically relaunches after installation completes, eliminating the need to manually close the process or reopen the app.

---

## [1.12.4]

### 中文

#### 新增
- 账号池额度阈值的预设档位新增 1%，后端有效下限同步放宽，选择 1% 时不再被回退为默认的 5%。

#### 修复
- 修复第三方 BYOK 模型在 VS Code 插件等宿主菜单里选中后显示成官方 Claude 模型的问题。原因是官方模型目录占用了 `MODEL_PLACEHOLDER_M400` 到 `M405` 等枚举槽位，而自定义模型也从邻近位置正序取号，撞号后客户端按枚举查回排在前的官方模型。现在自定义模型改用高位倒序分配，并实时避开官方已占用的槽位；升级后旧配置会自动迁移，无需重新保存服务商。

### English

#### Added
- Added a 1% preset to the account pool quota threshold, with the backend effective lower bound relaxed accordingly so the selection is no longer reset to the default 5%.

#### Fixed
- Fixed BYOK models showing up as an official Claude model after being selected in host menus such as the VS Code extension. The official catalog already occupied runtime enum slots like `MODEL_PLACEHOLDER_M400` through `M405`, while custom models allocated from nearby slots in ascending order; the collision made the client resolve to the earlier official entry. Custom models now allocate from a high descending range and skip slots the official catalog occupies, and existing configurations are migrated automatically after upgrading.

---

## [1.12.3]

### 中文

#### 优化
- 总览页待接入工具抽屉栏增加手动检测按钮，支持立即刷新本地宿主状态并重新核对远端最新版本。

#### 修复
- 修复开启系统代理或全局出站代理（尤其是 Windows 系统代理）时，Google OAuth 登录换票、续期和导入报 `EOF` 失败的问题；同步修正浏览器回调页状态与图标显示。
- 修复账号在刷新额度遇到网络波动或上游响应偶发漏字段时被误判显示为 Free 的问题。
- 修复用量统计切换时间段（如近 7 天、近 30 天）时视图数据不刷新及部分历史会话未计入统计的问题。
- 修复宿主工具在本地升级后回到应用仍显示旧版本并继续提示更新的问题。

### English

#### Improved
- Added a manual check button to the unintegrated hosts drawer on the overview page to immediately refresh local host status and recheck the latest remote versions.

#### Fixed
- Fixed Google OAuth token exchange, refresh, and import failing with `EOF` when using a system proxy or global outbound proxy (especially Windows system proxy), and corrected the browser callback page status and app icon display.
- Fixed Pro accounts occasionally appearing as Free when quota refreshes hit transient network errors or incomplete upstream responses.
- Fixed the usage view not updating when switching time ranges (such as 7 days or 30 days) and missing historical sessions stored only as transcripts.
- Fixed host tools still showing the old version and update prompt after being upgraded locally.

---

## [1.12.2]

### 中文

#### 优化
- 启动时检查到新版本后在后台自动下载并校验更新包，下载完成后再提示安装，不会自动退出或安装。

#### 修复
- 修复升级到 1.12.1 后应用仍显示旧版本并重复提示更新的问题。

### English

#### Improved
- Automatically download and verify updates in the background after the startup check. Installation is offered only after the package is ready; the app does not quit or install automatically.

#### Fixed
- Fixed the app still reporting an older version and repeatedly offering the same update after upgrading to 1.12.1.

---

## [1.12.1]

### 中文

#### 新增
- 支持账号凭据跨工具导入导出，兼容 Studio、Magpie、CPA / CLIProxyAPI 和 Sub2API 格式；支持多文件导入及批量导出 Refresh Token。

#### 优化
- 当前已登录账号仍保留切换入口，方便重新应用账号或同步到其他宿主。
- 精简账号导出弹窗，调整格式选择、安全提示和按钮文案。

#### 修复
- 修复第三方模型（BYOK）请求等待首包或持续生成时，约 20 秒后超时、中断的问题。
- 修复 IDE 登录账号识别及凭据同步问题，避免未检测到宿主登录时误显示本地主账号为已登录。
- 修复无关后台进程阻碍宿主代理切换的问题；宿主未启动语言服务时，也可断开代理接管并恢复配置。
- 修复总览“今日请求”和“平均耗时”的统计口径，平均耗时不再仅取最近 50 条记录。
- 修复更新元数据中的下载地址，改为使用正式版本安装包链接。

### English

#### Added
- Import and export account credentials across Studio, Magpie, CPA / CLIProxyAPI, and Sub2API formats, with support for multi-file imports and bulk Refresh Token exports.

#### Improved
- Keep the switch action available for accounts already signed in, so they can be reapplied or synced to another host.
- Simplify the account export dialog, including format selection, security notices, and button labels.

#### Fixed
- Fix BYOK requests timing out after approximately 20 seconds while waiting for the first response or streaming output.
- Fix IDE account detection and credential syncing. The local primary account is no longer shown as signed in when no host login is detected.
- Prevent unrelated background processes from blocking host proxy switching. Proxy takeover can now be disconnected and configuration restored even when the host language service is not running.
- Correct today's request count and average duration on the overview page. Average duration now includes all valid requests for the day instead of only the latest 50.
- Use official release download URLs in update metadata.

---

## [1.12.0]

### 中文

#### 新增与优化
- 支持 Gemini 4 Argon 额度展示与调度，按账号实际权限区分独立额度和共享额度。
- 账号列表新增精简视图，一屏查看更多账号，并记住视图偏好。
- 模型耗时统计支持多选对比，查看哪些模型回复更快、生成速度更高。
- 设置页新增网络一键体检，连接异常时可查看检测结果和处理建议。
- 一键唤醒支持 Argon，自动匹配账号可用的模型。

#### 修复
- 修复 Windows 后台检测时弹出黑框、客户端版本号与更新提示缺失的问题。
- 修复断开代理后被后台重新接管，以及接入状态显示不准确的问题。
- 修复同一会话保存在多个客户端目录时无法重命名的问题。
- 修复用量自动刷新失效、切换日期后显示错误范围数据的问题。

#### 升级提醒
升级前请退出旧版 Studio 并备份应用数据；升级后不要让新旧版本同时使用同一份数据。

### English

#### Added and improved
- Added Gemini 4 Argon quota display and scheduling, distinguishing separate and shared quotas based on each account's access.
- Added a compact account view that shows more accounts at once and remembers your preference.
- Model timing statistics now support side-by-side comparisons of response times and generation speeds.
- Added one-click network checks in Settings, with results and suggestions for connection problems.
- Account wake-up now supports Argon and automatically selects models available to the account.

#### Fixed
- Fixed console windows appearing during background checks on Windows, along with missing client version numbers and update notices.
- Fixed clients being reconnected to the proxy after disconnection and incorrect connection status displays.
- Fixed renaming sessions stored in more than one client directory.
- Fixed usage statistics failing to refresh automatically or showing data from the wrong date range.

#### Before upgrading
Quit the old version of Studio and back up your application data. Do not run old and new versions against the same data at the same time.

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
