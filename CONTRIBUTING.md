# 贡献指南

普通故障和功能建议请走 [README 的支持入口](README.md#支持)；可能涉及凭据、用户数据或更新安全的问题，先看[安全报告说明](SECURITY.md)。代码变更直接向本仓库提交 PR，发布安装包不属于贡献流程。

## 运行原生桌面版

主窗口、托盘面板和右键菜单默认使用 MyGo Native UI。在仓库根目录执行 `go run .` 即可运行，IDE 调试选择根目录的 Go 包。程序和已安装版本共用数据目录、网关和单实例锁，调试前先从托盘退出其他实例。

- `bun run dev` 或 `task dev` 使用 MyGo 监听 Go 源码变化并自动重新编译、重启。无需启动 Vite。开发窗口用 `⌘⌥I`（macOS）或 `Ctrl+Shift+I`（Windows、Linux）打开原生 Inspector。
- `CGO_ENABLED=0 go run -tags=mygo_nowebview .` 或 `task native:dev` 只用 Go 启动，不监听文件变化。无标签构建同样使用原生界面。`mygo_nowebview` 还会从 MyGo 中排除浏览器引擎加载代码。
- `bun run build -platform darwin/arm64` 或 `task build PLATFORM=darwin/arm64` 输出到 `build/`。这些项目命令和发布脚本均启用 `mygo_nowebview`。macOS 最低版本为 13，Linux 需要 GTK 4.14+，Windows 无需 WebView2。
- 旧版源码保留用于回归。`bun run dev:web` 或 `task dev:web` 显式选择 `studio_webview`，开启旧版 Vite 开发入口。若同时指定两个标签，以 `mygo_nowebview` 为准。

- `task native:check` 校验原生词典、MyGo 响应式读取、Go 静态检查、主窗口及托盘测试。单独运行离屏测试可用 `CGO_ENABLED=0 go test -tags=mygo_nowebview ./internal/nativeui/... ./internal/tray -count=1`。
- `task native:build PLATFORM=darwin/arm64` 或 `go run ./scripts/native -platform darwin/arm64` 构建单个目标。多个平台用逗号分隔。每次输出到 `bin` 下独立的 `native-*` 子目录，不更新正式发布包。
- 桌面文案使用同一套十语词典。改动原词典后运行 `bun scripts/sync-native-locales.mjs --write`，再运行无参数版本核对。宿主 HUD 和文档站保留各自的构建入口。

## 开始修改

- 安装 **Go 1.27.3、Bun 1.3.14、Node.js 22.13+ LTS**（构建 Windows 安装包另需 NSIS `makensis`），在仓库根目录执行 `bun install --frozen-lockfile && bun install --cwd frontend --frozen-lockfile`（或 `task setup`）安装根目录与前端冻结锁文件依赖；原生调试只需根目录依赖，单独使用 `go run .` 只需 Go。调度规则、宿主边界与核心约束见 [AGENTS.md](AGENTS.md)。
- 依赖统一由 Bun 管理，保持根目录、`frontend/` 与 `docs/` 的 `bun.lock` 同步，不要引入 `package-lock.json`、`yarn.lock` 或 `pnpm-lock.yaml`；新增或升级前端依赖须通过 `node scripts/check-dep-age.mjs` 冷却检查（默认 7 天）。
- 先找负责这项行为的包和已有用例。修改 RPC 时从 Go 契约开始，再运行 `task bindings`（无 Task 时运行 `bunx --no-install mygo generate && bun run --cwd frontend check:bindings`）并人工逐字段审查 `frontend/src/mygo.ts` 差异；不要直接编辑 `frontend/src/mygo.ts`。
- 网关、浏览器、配额和速率的共享默认值由 Go 模型定义。修改这些常量后，运行 `go test ./scripts -run '^TestFrontendDefaults$' -write-frontend-defaults` 更新 [studioDefaults.json](frontend/src/studioDefaults.json)。常规测试只校验，不写入文件。
- [包依赖表](arch_boundary_test.go)覆盖所有平台和测试文件。移除最后一处直接导入时，一并删掉对应的授权。
- 生产源码受物理行数门禁约束（单文件最多 540 行、单函数含闭包最多 100 行），大改动前注意拆分职责。
- 测试使用一次性源码副本、独立的用户目录和共享数据目录。仅复制源码**不会**隔离本机账号、宿主配置或进程；需要验证切号、宿主启动或安装时，请用一次性虚拟机和测试数据，不要用日常账号。

## 界面语言与文案

主窗口、托盘和 Composer HUD 支持简体中文、繁體中文、English、日本語、한국어、Español、Português (Brasil)、Bahasa Indonesia、Tiếng Việt、Русский。主题包另接受法语和德语资源。界面语言与浏览器地区、模型回复语言分别设置。

- 在 [studio_languages.json](pkg/model/studio_languages.json) 登记语言自称和别名。区域名按完整标签逐级匹配，例如 `zh_Hant_HK.UTF-8` 匹配 `zh-Hant` 后使用 `zh-TW`。首启无法识别系统语言时使用英文，旧调用没有传语言时沿用中文。
- 前端按业务模块补齐 `frontend/src/i18n/locales`，主词典接入 `lookup.ts`，加载失败时需要的最小词典接入 `entry.ts`。组件用 `useTranslation()`，后台通知用 `currentMessage`，纯函数显式传语言。新文案用 `{name}` 参数，翻译完整句子，让参数位置符合目标语言的语法。
- 涉及数量时，在对应语言的 `plurals.ts` 注册需要变化的整句，在 `lookup.ts` 关联词典。业务词典保留默认文案。传入数字 `count`，或在变体中用 `param` 指定数量字段。显示千分位时用 `countParams`，自定义缩写同时传 `rawCount`。例如俄语的 11、21、22 要分别验证，不能从带分隔符的显示值反推原始数量。
- Go 展示文案放在所属包的 `messages.go`，用 `LocalizedMessage.Text(lang)` 取值。整数计数用 `PluralMessage.Text(lang, count)` 选择词形，保留 `Other` 作为默认值。多端共用的工具标签在 `pkg/model/action_labels.json`。HUD 的独立词典放在 `pkg/host/hud/hud_messages_*.js`。状态判断优先使用状态码或稳定的键，保留历史记录匹配和上游原文。
- 公告按 Studio 的语言标签请求，已读状态由 `id:updated_at` 标识。增补语言时同步检查服务端公告发布契约和 Web 编辑器。主题包可选的本地化资源按字段回退。
- 检查字号、计数和长名称。主窗口按 1360 × 760 验证，托盘按 368 × 600 验证，右键菜单按 264 像素宽验证。窄位置保留动作与对象，原因和操作建议放在说明里。切换语言后复核菜单、插值、日期、单位和保存失败时的回滚。
- 提交前运行 `bun run --cwd frontend check:i18n`、`bun run --cwd frontend verify` 及下表对应的构建和 Go 测试。HUD 修改需重新拼装并检查同步。

## 选与改动对应的检查

下表命令从隔离副本的根目录执行。[CI 配置](.github/workflows/ci.yml)列出了完整门禁，[Taskfile.yml](Taskfile.yml) 提供本地快捷入口（未安装 Task 时可直接执行对应底层命令）。

| 改了什么 | 优先验证 |
| --- | --- |
| Go 业务逻辑 | 先跑受影响的包，例如 `go test ./pkg/pool -count=1 -timeout=180s`；跨包变更再跑 `go test ./... -count=1 -timeout=180s`（或 `task test`）与 `go vet ./...`。 |
| 本机控制面 / 加密同步 | `go test ./internal/control ./pkg/syncvault ./pkg/service -count=1 -timeout=180s`。 |
| RPC / JSON 契约 | `task bindings` 后执行 `go run ./test/e2e/rpcprobe` 与 `task frontend:build`。 |
| 前端逻辑或页面 | `bun run --cwd frontend verify` 与 `bun run --cwd frontend check:bindings`（即 `task frontend:verify`）；`task frontend:build` 做类型检查、生产构建与资源检查。 |
| HUD 源分片 | `bun run --cwd frontend build:hud` 重新拼装，再用 `bun run --cwd frontend check:hud` 核对同步。 |
| 生产源码体量门禁 | `go test ./scripts -run '^TestProductionSourceLines$' -count=1 -v`（即 `task check:lines`）。 |
| 前端依赖锁文件 | `task deps:check-age`（或对根目录、`frontend/` 与 `docs/` 的 `bun.lock` 运行 `node scripts/check-dep-age.mjs --days 7`）。 |
| 在线使用指南（`docs/`） | `bun install --cwd docs --frozen-lockfile && bun run --cwd docs docs:build`。 |

### 改动文件的格式门禁

在仓库根目录运行 `node scripts/check-format.mjs`，比较当前工作树与 `HEAD`；也可以运行 `node scripts/check-format.mjs <base>` 指定基点提交。比较的是磁盘上的最终内容，不是仅看暂存区：检查新增、修改、改名后的目标，以及未被 Git 忽略的未跟踪普通文件。删除项不检查，不沿符号链接读取文件。

- 仓库内所有改动的 `.go` 文件用 `gofmt -l` 检查整文件，不自动改写。
- `frontend/` 下的手写 `.ts`、`.tsx`、`.mts`、`.cts`、`.js`、`.jsx`、`.mjs`、`.cjs` 和 `.css`（包括 `frontend/scripts/`）检查整文件：行尾不能有空格或 tab，非空文件须以换行结束。LF、CRLF 和空文件均可；生成绑定 `frontend/src/mygo.ts` 除外。

CI 以深度 2 检出，在隔离源码副本中执行同一命令。PR 使用事件中的 `base.sha`，手动触发使用 `HEAD^1`；显式传入空值或无法解析到提交的基点都会失败，不回退到 `HEAD`。

PR 中写清原有行为、改动后的行为、实际运行的检查和未验证的平台（见 [PR 模板](.github/PULL_REQUEST_TEMPLATE.md)）。禁止将真实账号、个人邮箱、本机绝对路径、Token、API Key、私钥或私有会话数据写入测试夹具、提交信息或截图。引入第三方代码、字体或图标时说明来源，保留原许可和署名；项目的 [MIT 许可证](LICENSE) 不替代第三方许可。
