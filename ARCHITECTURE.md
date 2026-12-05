# Antigravity Studio Core 架构导航

Studio 是单进程桌面网关，有两个入口：React 窗口通过 **MyGo RPC** 管理状态；宿主通过**本地 HTTP 网关**发模型请求。改设置从 `StudioService` 往下找，改一次请求的行为从 `proxy.Server` 往下找。两条链在桌面启动时装配，共用仓储、账号池和事件总线。

修改前先看[四类改动的最短阅读路径](#四类改动的最短阅读路径)。依赖边界以可执行规则为准：[Go 门禁](arch_boundary_test.go)禁止 `service` 直接导入 SQL 驱动；[前端门禁](frontend/scripts/check-arch-boundaries.mjs)限制跨页面引用、绕过 IPC 直接导入生成绑定，以及运行时和类型依赖环。隔离开发环境与验证命令见[贡献指南](CONTRIBUTING.md)。

## 从启动到退出

[main.go](main.go) 有两条启动路径。`MYGO_GENERATE` 只绑定空的 `StudioService`，使用包初始化时声明的事件生成绑定；它在申请单实例锁、打开用户存储之前返回。正常启动先申请 MyGo 单实例锁，再由 `AppDataPaths` 定位并取得应用文件锁，随后进入 [newDesktopApp](desktop_app.go)：先建仓储，再把额度存储和宿主父会话解析器注入账号池，最后把池、代理和事件总线交给服务。桌面托盘与 WebView 视图自愈逻辑收拢在 [internal/tray](internal/tray) 与 [internal/webview](internal/webview)。

`startBackgroundServices` 启动代理监听，再调用 [StartStudioService](pkg/service/studio_lifecycle.go) 启动额度轮询等后台任务；`bindDesktopHooks` 绑定服务和窗口回调，随后进入 MyGo 事件循环。关闭窗口通常只隐藏到托盘。真正退出时看 [desktopApp.Close](desktop_app.go)：停止托盘、在途广播与代理，注销日志监听，关闭并排空日志补全队列，**然后**关闭服务，最后关闭活动库。队列消费者还会向服务查询会话标题，不能对调这两步。

## 一次操作如何往返窗口

- **请求**：页面或领域 store → [StudioApi](frontend/src/ipc/bindings.ts) → [分域 IPC 适配](frontend/src/ipc/domains) → [生成的 MyGo 绑定](frontend/src/mygo.ts) → Go RPC。例如读写配置进 [config_rpc.go](pkg/service/config_rpc.go)，持久化由 [ConfigStore](pkg/store/config_store.go) 负责，而不是窗口自行写文件。
- **通知**：Go 完成状态变更后由 [EventBus](pkg/service/events.go) 发类型化事件；前端经 [StudioEvents](frontend/src/ipc/events.ts) 订阅。[useAppRuntime](frontend/src/hooks/useAppRuntime.ts) 展示了如何把额度快照送进账号 store、在模型目录变更时重新取数，以及如何注销订阅。事件不是第二套写入接口。
- **系统通知**不走窗口事件总线：[服务](pkg/service/desktop_notify.go)决定是否发送，并把任务纳入服务的取消与关闭等待；未注入实例发送器时，交给[桌面平台实现](pkg/service/internal/desktopnotify)投递。Windows 主线程队列还要遵守 MyGo 进程退出状态。

## 一次模型请求走哪条路

先看 [Server.Start 的路由表](pkg/proxy/server.go) 和 [HTTP 入口校验](pkg/proxy/server_http.go)。环回监听、Host / Origin 校验属于网关边界，不由账号调度开关控制。

| 请求 | 决策与交付 |
| --- | --- |
| 官方生成，开启调度 | [officialPipeline](pkg/proxy/official_pipeline.go) 识别模型、宿主与会话；[账号池](pkg/pool/pool_selection.go) 对候选做准入、选号和预留。[执行与重试](pkg/proxy/official_pipeline_exec.go) 使用所选账号的出站客户端；[响应交付](pkg/proxy/official_delivery.go) 增量转发并观测流，更新在途状态、活动记录与本次尝试的反馈。 |
| 官方控制面 | 非生成请求在 `selectInitialAccount` 的非聊天分支使用宿主上下文，不参与生成选号。模型目录更早进入[专用处理器](pkg/proxy/server_catalog.go)：区分宿主身份与选定的目录来源，并按分支应用目录改写，不能照搬生成重试逻辑。 |
| 官方生成，关闭调度 | `relayDisabled` 分支保留请求宿主身份，由上游判断权限与余额。不跨号、不做池准入、不领半开探针、不回写池反馈。这与[已断开接管的宿主仍将流量发往网关](pkg/proxy/host_passthrough.go)是两个不同判断。 |
| BYOK 自定义模型 | 原生兼容端点或官方入口命中自定义模型变体后，进入 [handleChatCompletions](pkg/proxy/server_byok.go)。[路由解析](pkg/proxy/byok/byok.go) 把变体、绑定和供应商对应起来；同协议可直通，跨协议经 [protocolAdapters 与下游编码器](pkg/proxy/codec/conversion.go) 转换请求和响应。流式转换处理 `NeutralChunk`，不是把整段输出攒齐再编码。 |

## 额度、宿主与会话：谁拥有数据

**额度**：[手动刷新 RPC](pkg/service/account_wake_screening_rpc.go) 交给 [QuotaService](pkg/service/quota_service.go)；后台 [QuotaPoller](pkg/quota/quota_poller.go) 按到期时间调度。[装配处](pkg/service/studio_account_wiring.go) 给两者同一个 `Refresher`，并从网关在途会话确定活跃账号，而非从主号或历史绑定推断。[Refresher](pkg/quota/refresher.go) 合并同号在途抓取；`fetchAndCommit` 先保存额度快照，再发送额度更新事件。窗口只需消费快照和刷新状态，不另起上游轮询。

**宿主和会话**：[AppDataPaths](pkg/store/paths.go) 区分 Studio 配置根与共享运行目录；账号、配置和额度是 Studio 管理的 JSON 状态，活动 SQLite 库默认在共享目录。活动库提供会话用量，不是会话主表。[会话目录汇总](pkg/service/session_catalog.go) 扫描[物理根目录](pkg/session/session_roots.go)，合并[宿主状态引用、CLI 历史与 SQLite 摘要](pkg/service/session_references.go)，按会话 ID 去重，区分已确认来源、推断来源和扫描不完整；上游会话标题生成与提示词优化独立在 [pkg/auxiliary](pkg/auxiliary)，`pkg/service` 内部子包（[internal/](pkg/service/internal) 下的 `hostroute`、`hud`、`sessionstate`、`sysmetrics`、`updatemgr`、`desktopnotify`）承担具体状态协调与推送。改名、移动或删除时先走 `sessionMutationTarget` 解析操作目标，不把列表中的来源标签当作物理路径。

## 更新：发现新版不等于信任安装包

1. **发布端**：[发布工作流](.github/workflows/release.yml) 调用[清单签名工具](scripts/sign-manifest.go)，把版本、最终文件名、大小和 SHA-256 绑定到签名清单，并把清单与 Ed25519 签名内嵌进 `latest.json`。单纯打包不会建立这份信任。
2. **发现**：[Checker / BuildResultResolved](pkg/update/checker.go) 比较版本、匹配平台资产。只有内嵌清单的签名、版本、资产名和大小通过预检，才给出下载地址。`HasUpdate` 可以为真而没有下载地址；预检还没有验证安装包字节。
3. **下载及安装**：[Downloader](pkg/update/downloader.go) 独立验证同一份内嵌清单与签名，不回退到侧车文件。临时文件通过[大小和摘要校验](pkg/update/manifest_verify.go)才发布为成品，缓存命中也要校验。手动或自动安装前，[updatemgr.Manager](pkg/service/internal/updatemgr/update_manager.go) 调用 [VerifyDownloadedArtifact](pkg/update/installer.go) 重验签名和磁盘文件，不把“下载完成”当作安装授权。[信任生命周期测试](pkg/update/checker_test.go) 覆盖下载、缓存及篡改边界。

## 四类改动的最短阅读路径

### 1. 新增兼容供应商预设

在 [AllProviderPresets](pkg/model/provider_presets.go) 增加 `ProviderPresetTemplate`，填稳定 ID、已有协议、默认基地址、分类和双语展示字段。[GetProviderPresets](pkg/service/model_rpc.go) 直接返回该表，[编辑器](frontend/src/screens/Models/dialogs/useProviderEditorDraft.ts) 通过 RPC 读取，无需复制一份前端列表。**预设不是新协议**：协议值必须能在 [protocolAdapters](pkg/proxy/codec/conversion.go) 找到；不要为一个品牌增加转发分支，也不要让切换预设把已有凭据带到其他来源。对照[编辑器来源约束测试](frontend/scripts/verify-provider-editor.test.mjs)及 [BYOK 路由与转发测试](pkg/proxy/byok_forward_test.go)。

### 2. 修改选号策略

实现入口分别是[故障转移](pkg/pool/failover_relay.go)、[重置优先及 AccountSelector 接口](pkg/pool/reset_priority.go)、[粘性会话](pkg/pool/sticky_session.go)和[平滑加权轮询](pkg/pool/swrr.go)。**内置策略的装配点是 [NewAccountPool](pkg/pool/pool.go)**：它构造实例并调用 `newSelectorRegistry(..., failover, resetFirst, sticky, swrr)`；[selector_registry.go](pkg/pool/selector_registry.go) 负责按策略键登记、查找与可选能力，`WithSelector` 是额外注入入口。

策略只在[候选筛选管线](pkg/pool/selection_pipeline.go)和[准入](pkg/pool/admission.go)允许的范围内选。首选、单账号、复用绑定及失败重选都要保留精确模型权限；Gemini / Claude 的额度作用域、快照版本和半开租约随[本次尝试](pkg/pool/attempt.go)结算，不能让迟到反馈误伤另一族或新快照。严格余量门槛比较真实比例，而非 UI 取整值。优先看[模型权限测试](pkg/pool/model_support_test.go)、[尝试隔离与租约测试](pkg/pool/attempt_isolation_test.go)及[策略切换和关调度回归](pkg/pool/relay_regression_test.go)。

### 3. 扩展既有宿主能力

从 [InjectHostProxy / RestoreHostProxy](pkg/service/host_rpc.go) 跟到 [HostManager 的接管与恢复入口](pkg/host/detector_proxy.go)。在 [hostAdapters](pkg/host/host_registry.go) 找到目标宿主的 `detectDetail`、`inject` 或 `restore` 回调，再改对应实现；探测细节在 [detector_host_strategies.go](pkg/host/detector_host_strategies.go)。`vscode` 是 `extension` 的别名，不新增宿主。沿用集成锁、[ownership 收据与恢复](pkg/host/ownership)；只处理可确认归属的进程与配置，不把“配置已写入”报告成“运行中宿主已接收”，未注册或不支持的操作要报错。对照[注册表、接管回滚与恢复串行化测试](pkg/host/host_test.go)及[所有权恢复测试](pkg/host/ownership/ownership_test.go)。

### 4. 修改 RPC 契约

在对应领域的 [StudioService 方法](pkg/service) 修改 Go 签名、注释及 [model 数据结构](pkg/model)的 JSON 字段；若变更事件，同时改 [MyGoEvent 声明和发送端](pkg/service/events.go)。注册服务的入口仍是 [main.go 的生成分支](main.go) 与 [bindDesktopHooks 的运行分支](desktop_app.go)。先确认工作树，再按 [task bindings](Taskfile.yml) 重新生成、审查 `mygo.ts` 差异；不要手改生成物。同步[分域适配](frontend/src/ipc/domains)、[事件适配](frontend/src/ipc/events.ts)、[前端类型](frontend/src/types)和消费该结果的 store / 页面。

[check-bindings](frontend/scripts/check-bindings.mjs) 对比的是 **RPC 方法名和事件名集合**，并不比较参数类型、返回结构、JSON 字段或可空性。这些要逐字段核对，再用 [frontend:build](Taskfile.yml) 的类型检查和对应领域用例验证；[生成入口回归](main_test.go)另行约束运行中实例不能阻塞生成。
