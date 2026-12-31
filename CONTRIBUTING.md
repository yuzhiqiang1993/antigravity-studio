# 贡献指南

普通故障和功能建议请走 [README 的支持入口](readme/README.zh-CN.md#支持)；可能涉及凭据、用户数据或更新安全的问题，先看[安全报告说明](.github/SECURITY.md)。代码变更直接向本仓库提交 PR，发布安装包不属于贡献流程。

## 运行原生桌面版

主窗口、托盘面板和右键菜单均使用 MyGo Native UI，开发和打包无需启动 Web 开发服务器。在仓库根目录执行 `go run .` 即可运行，IDE 调试选择根目录的 Go 包。程序和已安装版本共用数据目录、网关和单实例锁，调试前先从托盘退出其他实例。

- `bun run dev` 或 `task dev` 使用 MyGo 监听 Go 源码变化并自动重新编译、重启。开发窗口用 `⌘⌥I`（macOS）或 `Ctrl+Shift+I`（Windows、Linux）打开原生 Inspector。
- `CGO_ENABLED=0 go run -tags=mygo_nowebview .` 或 `task native:dev` 只用 Go 启动，不监听文件变化。无标签构建同样使用原生界面。`mygo_nowebview` 还会从 MyGo 中排除浏览器引擎加载代码。
- `bun run build -platform darwin/arm64` 或 `task build PLATFORM=darwin/arm64` 输出到 `build/`。这些项目命令和发布脚本均启用 `mygo_nowebview`。macOS 最低版本为 13，Linux 需要 GTK 4.14+，Windows 无需 WebView2。
- `task native:check` 校验原生词典和 HUD 拼装结果，运行 HUD 测试、MyGo 与 Go 静态检查，以及桌面入口、原生界面和托盘的 Go 测试。单独运行离屏测试可用 `CGO_ENABLED=0 go test -tags=mygo_nowebview ./internal/nativeui/... ./internal/tray -count=1`。
- `task native:build PLATFORM=darwin/arm64` 或 `go run ./scripts/native -platform darwin/arm64` 构建单个目标。多个平台用逗号分隔。每次输出到 `bin` 下独立的 `native-*` 子目录，不更新正式发布包。
- 主窗口与托盘直接使用 [原生词典](internal/nativeui/locale/messages/)。修改后运行 `bun run check:i18n`，宿主 HUD 和文档站各自构建。

## 开始修改

- 安装 **Go 1.27.3、Bun 1.3.14、Node.js 22.13+ LTS**（构建 Windows 安装包另需 NSIS `makensis`），在仓库根目录执行 `bun install --frozen-lockfile`（或 `task setup`）安装桌面工具依赖；原生调试只需根目录依赖，单独使用 `go run .` 只需 Go。调度规则、宿主边界与核心约束见 [AGENTS.md](AGENTS.md)。
- JavaScript 工具依赖由 Bun 管理，根目录与 `docs/` 各自维护 `package.json` 和 `bun.lock`。不要引入 `package-lock.json`、`yarn.lock` 或 `pnpm-lock.yaml`。新增或升级依赖时运行下表的冷却检查（默认 7 天）。
- 先找负责这项行为的包和已有用例。修改 `StudioService` 或事件时先核对原生页面、托盘与控制面的调用方。共享默认值以 Go 模型为准。
- [包依赖表](arch_boundary_test.go)覆盖所有平台。生产代码直接导入的包登记在 `allowedImports`，只在测试中导入的包登记在 `testOnlyImports`。移除最后一处生产导入时，如果测试仍需要该包，就把它移到测试表。两张表一起检查循环依赖。
- 生产源码受物理行数门禁约束（单文件最多 540 行、单函数含闭包最多 100 行），大改动前注意拆分职责。
- 测试使用一次性源码副本、独立的用户目录和共享数据目录。仅复制源码**不会**隔离本机账号、宿主配置或进程；需要验证切号、宿主启动或安装时，请用一次性虚拟机和测试数据，不要用日常账号。

## 界面语言与文案

主窗口、托盘和 Composer HUD 支持简体中文、繁體中文、English、日本語、한국어、Español、Português (Brasil)、Bahasa Indonesia、Tiếng Việt、Русский。主题包另接受法语和德语资源。界面语言与浏览器地区、模型回复语言分别设置。

- 在 [studio_languages.json](pkg/model/studio_languages.json) 登记语言自称和别名。区域名按完整标签逐级匹配，例如 `zh_Hant_HK.UTF-8` 匹配 `zh-Hant` 后使用 `zh-TW`。首启无法识别系统语言时使用英文，旧调用没有传语言时沿用中文。
- 在 `internal/nativeui/locale/messages/<语言>.json` 中维护相同的键和占位符。原生页面使用 `Page.T`，后台通知显式传入语言。新增语言后运行 `go generate ./internal/nativeui/settings` 同步设置页语言清单。
- 数量相关文案在 `messages` 保留默认值，在同一文件的 `plurals` 中登记整句变体。使用 `count` 或 `param` 指定数量字段。格式化数字时另传原始值 `rawCount`。俄语的 11、21、22 应分别验证。
- Go 展示文案放在所属包的 `messages.go`，用 `LocalizedMessage.Text(lang)` 取值。整数计数用 `PluralMessage.Text(lang, count)` 选择词形，保留 `Other` 作为默认值。多端共用的工具标签在 `pkg/model/action_labels.json`。HUD 的独立词典放在 `pkg/host/hud/hud_messages_*.js`。状态判断优先使用状态码或稳定的键，保留历史记录匹配和上游原文。
- 公告按 Studio 的语言标签请求，已读状态由 `id:updated_at` 标识。增补语言时同步检查服务端公告发布契约和 Web 编辑器。主题包可选的本地化资源按字段回退。
- 检查字号、计数和长名称。主窗口按 1360 × 760 验证，托盘按 368 × 600 验证，右键菜单按 264 像素宽验证。窄位置保留动作与对象，原因和操作建议放在说明里。切换语言后复核菜单、插值、日期、单位和保存失败时的回滚。
- 提交前运行 `bun run check:i18n` 及下表对应的构建和 Go 测试。HUD 修改需重新拼装并检查同步。

## 原生性能验证

改动刷新、缓存或内存回收时，用同一构建模式、同一份隔离数据和相同窗口尺寸对比改动前后。记录平台、采样时长、CPU 和系统报告的进程内存，区分以下场景。

- 冷启动和主窗口静置分开采样，记录当前页面、账号数量和是否有在途请求。
- 分别测普通模式关窗、轻量模式关窗和托盘面板展开。主窗口或托盘浮窗可见时会跳过主动全量内存修剪。Go 运行时的软上限不能当作进程内存上限。
- 从托盘恢复主窗口，检查页面切换、动效和数据刷新。涉及后台服务时，再核对网关、调度与额度刷新是否按配置工作。

## 选与改动对应的检查

下表命令从隔离副本的根目录执行。[CI 配置](.github/workflows/ci.yml)列出了完整门禁，[Taskfile.yml](Taskfile.yml) 提供本地快捷入口（未安装 Task 时可直接执行对应底层命令）。

| 改了什么 | 优先验证 |
| --- | --- |
| Go 业务逻辑 | 先跑受影响的包，例如 `go test ./pkg/pool -count=1 -timeout=180s`；跨包变更再跑 `go test ./... -count=1 -timeout=180s`（或 `task test`）与 `go vet ./...`。 |
| 本机控制面 / 加密同步 | `go test ./internal/control/... ./pkg/syncvault ./pkg/service -count=1 -timeout=180s`。 |
| 服务接口 / JSON 契约 | `go run ./test/e2e/rpcprobe` 及受影响的服务、原生界面和控制面测试。 |
| 原生页面或托盘 | `task native:check`，或分别执行该任务中的文案、HUD、静态检查与 Go 测试。 |
| HUD 源分片 | `bun run build:hud` 重新拼装，运行 `bun run check:hud` 和 `bun run test:hud`。 |
| 生产源码体量门禁 | `go test ./scripts -run '^TestProductionSourceLines$' -count=1 -v`（即 `task check:lines`）。 |
| Bun 依赖锁文件 | `task deps:check-age`，或分别运行 `node scripts/check-dep-age.mjs --head bun.lock --days 7` 与 `node scripts/check-dep-age.mjs --head docs/bun.lock --days 7`。本地默认检查全部非豁免依赖，CI 传入 `--base` 对比旧锁文件。 |
| 在线使用指南（`docs/`） | `bun install --cwd docs --frozen-lockfile && bun run --cwd docs docs:build`。 |

`go test -c` 生成的根目录 `*.test` 可执行文件已被 Git 忽略。需要保留测试程序时，可用 `-o` 将其输出到 `bin/`。

### 改动文件的格式门禁

在仓库根目录运行 `node scripts/check-format.mjs`，比较当前工作树与 `HEAD`；也可以运行 `node scripts/check-format.mjs <base>` 指定基点提交。比较的是磁盘上的最终内容，不是仅看暂存区：检查新增、修改、改名后的目标，以及未被 Git 忽略的未跟踪普通文件。删除项不检查，不沿符号链接读取文件。

- 仓库内所有改动的 `.go` 文件用 `gofmt -l` 检查整文件，不自动改写。
- 检查 `scripts/` 和 `pkg/host/hud/` 中的手写脚本与样式。行尾不能有空格或 tab，非空文件须以换行结束。LF、CRLF 和空文件均可。

CI 以深度 2 检出，在隔离源码副本中执行同一命令。PR 使用事件中的 `base.sha`，手动触发使用 `HEAD^1`；显式传入空值或无法解析到提交的基点都会失败，不回退到 `HEAD`。

PR 中写清原有行为、改动后的行为、实际运行的检查和未验证的平台（见 [PR 模板](.github/PULL_REQUEST_TEMPLATE.md)）。禁止将真实账号、个人邮箱、本机绝对路径、Token、API Key、私钥或私有会话数据写入测试夹具、提交信息或截图。引入第三方代码、字体或图标时说明来源，保留原许可和署名；项目的 [MIT 许可证](LICENSE) 不替代第三方许可。
