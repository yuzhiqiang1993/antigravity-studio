# Antigravity Studio

[![Latest Release](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![QQ 群: 613214996](https://img.shields.io/badge/QQ%E7%BE%A4-613214996-12B7F5.svg)](#反馈与社区)

Antigravity Studio 是一款桌面端多账号管理与本地模型代理工具，适配 **Antigravity App、Antigravity IDE、Antigravity CLI 和 VS Code 插件**。平时用 Antigravity 写代码，多账号来回切很打断节奏，单号高频调用容易撞限流，手里现成的 DeepSeek、Claude 或本地 Ollama 也不好接进来。Studio 把账号池调度、模型代理和跨端会话集中到一个桌面应用里，省去在几个客户端之间反复改配置的麻烦。

Studio 的网关运行在本机，模型请求不经过项目维护者的服务器。账号配置和用量记录保存在本地，但登录、模型调用和更新等功能仍需访问相应服务，详见[数据存在哪里？哪些内容会离开电脑？](#数据存在哪里哪些内容会离开电脑)。

> [!IMPORTANT]
> **macOS 安装后提示“已损坏”或“无法打开”？**
> 从 [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) 下载并核对安装包无误、将应用拖入「应用程序」后，打开系统「终端」执行以下命令移除隔离标记即可（原因与安全说明见 [FAQ](#macos-提示已损坏或无法打开怎么办)）：
> ```bash
> sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
> ```

## 核心功能

下方截图中的账号、会话和用量均为演示数据。

### 多账号管理与账号池调度

集中管理多个 Google 账号，统一按 **Gemini** 与 **Claude** 双额度池查看 5 小时和周额度，提供完整卡片与精简视图。卡片上会标出账号的订阅等级（Ultra / Pro / Enterprise / Free），遇到封禁或异常账号会切换为异常提示卡，方便定位或申诉；更多菜单里还收纳了福利地区、订阅管理、安全设置等 18 条 Google 常用官方链接。

开启账号池后，本地网关会在后台按所选策略分配请求：

- **故障转移**：默认用主号；主号额度低于阈值或触发限流时自动切到备用号，恢复后再切回来。
- **重置优先**：优先消耗周额度更早重置的合格账号，减少额度到期清零的浪费。
- **粘性会话**：同一对话及其子代理任务尽量留在同一账号，保住服务端上下文缓存，减少不必要的切号。
- **负载均衡**：按权重把请求分摊给池内可用账号。

你可以自定义 5 小时和周额度的换号阈值，也可以给每个账号单独配置 HTTP 或 SOCKS5 出站代理，刷新 Token、查额度和发请求都会走对应的代理通道。

![账号额度与调度策略](img/zh/account_quota.png)

<details>
<summary>查看更多账号管理截图（账号池设置 / 客户端切号）</summary>

![账号池调度设置](img/zh/account_pool_relay.png)
![切换客户端登录账号](img/zh/account_switch.png)

</details>

### 自带 API Key 接入模型（BYOK）

内置 30+ 常见服务商预设，填好 API Key 就能在 Antigravity 里直接调用第三方或本地模型：

- 包括 OpenAI、Anthropic、Gemini、Google Vertex AI（支持 API Key 或服务账号 JSON）、DeepSeek、OpenRouter、硅基流动、阿里云百炼、火山引擎方舟、Kimi、智谱，以及 Ollama、LM Studio、vLLM 等本地服务，也支持自定义接入任意兼容接口。
- 支持一键测速与连通性测试、按客户端来源查看官方模型目录，以及自定义上下文窗口和压缩预备线（仅作用于客户端提示压缩时机，不能突破模型真实上下文上限）。
- 思考过程输出、图片与工具调用按对应模型和服务商的实际能力自动适配。

![模型管理](img/zh/model_management.png)

<details>
<summary>查看服务商预设列表截图</summary>

![服务商预设](img/zh/provider_presets.png)

</details>

### 四端接入、中枢拓扑与界面增强

- **接入与直连恢复**：自动识别本机已安装的 Antigravity App、IDE、VS Code 插件与 CLI，点一下就能开启代理或恢复官方直连。桌面客户端支持自定义附加启动参数，启动前会先检查代理节点与模型目录状态；CLI 提供复制即用的启动命令。
- **中枢拓扑与隐私模式**：实时展示客户端到账号/模型的路由连线、在途请求、选号原因、上游实际响应模型与当前生效的模型目录。顶栏可开启隐私模式，隐藏项目名称、会话标题和账号邮箱。
- **客户端界面增强（Composer HUD）**：在支持的客户端对话输入框上方显示轻量状态栏与悬浮详情，直接看到当前路由账号、剩余额度、首字与输出速率、上下文占用和常见报错提示，并支持优化提示词。
- **子代理分角色路由**：在设置中可为子代理配置全局策略或按角色覆盖（官方默认 / 跟随主会话 / 指定模型），把搜索、浏览等任务分流给更合适的模型。

![中枢拓扑](img/zh/overview.png)

### 跨端会话整理与 AI 标题

把四个客户端的历史对话汇总到一个列表里，按项目、来源、上下文水位或体积筛选搜索，支持展开查看主会话与子代理的调用树和开销对比。

遇到默认标题看不清内容时，除了手动改名，也可以点一下让选定模型读取对话内容，生成几个候选短标题。只有你主动打开改标题弹窗时，工具才会把对话内容发给对应模型，用之前记得确认内容适合交给该服务商。

![跨端会话管理](img/zh/session_management.png)

<details>
<summary>查看 AI 标题生成截图</summary>

![AI 生成标题](img/zh/session_rename_ai.png)

</details>

### 本地用量、调用日志与后台体验

- **用量与速度对比**：按时间范围统计调用次数、Token 拆解（普通输入、内容生成、思考推理、缓存读取）和估算费用，支持自定义模型计费规则，并对比不同模型的首字耗时、输出速率 P50 与会话总耗时（费用估算仅供参考，不等于服务商实际账单）。
- **调用日志与网络体检**：日志支持按会话与时间流水两种组织方式，并可切换完整或精简密度，配合「网络体检」排查 DNS、直连、出站代理与本地网关问题。
- **轻量常驻与安全更新**：提供 macOS / Windows 系统托盘悬浮窗与快捷菜单；开启「轻量模式」后，关闭窗口会释放前端内存并隐藏 macOS Dock 图标；macOS 还支持在菜单栏显示实时运行指标。内建自动更新检查，下载后强制校验 Ed25519 签名与 SHA-256 摘要。

![用量统计](img/zh/usage_statistics.png)

<details>
<summary>查看调用日志截图</summary>

![调用日志](img/zh/activity_logs.png)

</details>

## 工作原理

```text
Antigravity 客户端 (App / IDE / CLI / VS Code 插件)
                       │
                       ▼  默认发往 127.0.0.1:8321（仅环回监听，端口可改）
            Antigravity Studio 本地网关
                       │
          ┌────────────┴────────────┐
          ▼                         ▼
    官方模型请求                自定义模型请求 (BYOK)
          │                         │
          ▼                         ▼  本地协议转换与流式观测
    账号池调度策略              OpenAI / Anthropic / Gemini /
 (故障转移/重置优先/粘性/均衡)    DeepSeek / Vertex AI / Ollama ...
          │
          ▼  支持单账号独立 HTTP / SOCKS5 代理
     Google 官方服务
```

## 下载与快速上手

### 安装应用

到 [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) 下载对应平台的最新版本（将 `<version>` 替换为发布版本号）：

| 平台 | 安装包 | 说明 |
| :--- | :--- | :--- |
| macOS · Apple Silicon | `Antigravity-Studio-<version>-macos-arm64.dmg` | 打开 DMG，拖入「应用程序」 |
| macOS · Intel | `Antigravity-Studio-<version>-macos-x64.dmg` | 打开 DMG，拖入「应用程序」 |
| Windows · x64 | `Antigravity-Studio-<version>-windows-x64.exe` | 运行安装程序，需系统已安装 Microsoft Edge WebView2 运行库 |
| Linux · x64 / ARM64 | `Antigravity-Studio-<version>-linux-<arch>.deb` 或 `Antigravity-Studio-<version>-linux-<arch>.tar.gz` | `<arch>` 为 `x64` 或 `arm64`；Ubuntu / Debian 可选 `.deb` |

升级前请先彻底退出旧版，再进行覆盖安装。关闭窗口默认只是隐藏到托盘，建议从托盘菜单退出，必要时先备份本地应用数据。

### 三步开始使用

1. **配置账号或模型**：在「账号」页添加 Google 账号，按需开启账号池并选好策略；或者在「模型」页选择服务商预设、填入 API Key 并启用模型。
2. **开启客户端代理**：在「中枢」页为要用的客户端点击「接入」；使用 CLI 时复制界面给出的启动命令即可。
3. **发起对话并确认状态**：在客户端选择模型开始对话，去「中枢」或「日志」确认请求已正常走通。如果界面提示重启客户端，记得先保存手头改动。

## 技术栈与本地构建

Antigravity Studio 采用单进程本地桌面架构：

- **后端与网关**：Go `1.27.3` + 纯 Go SQLite（`modernc.org/sqlite`），零 CGO 依赖
- **桌面宿主**：MyGo `0.7.4`（无需 JDK 或 Gradle）
- **前端界面**：React 19 + TypeScript + Tailwind CSS v4 + Zustand + Vite 8（使用 Bun 管理依赖）

复现 CI 构建请使用 **Go 1.27.3、Bun 1.3.14**，并准备可运行 Vite 8 和仓库验证脚本的 Node.js（建议 22.13+ LTS）。Windows 安装包另需 NSIS `makensis`。在仓库根目录执行：

```bash
# 安装根目录与前端依赖
bun install --frozen-lockfile
bun install --cwd frontend --frozen-lockfile

# 启动桌面开发模式（热重载）
bunx --no-install mygo dev

# 构建当前平台安装包（可用 -platform 指定目标，如 darwin/arm64、windows/amd64）
bunx --no-install mygo build
```

如果安装了 [Task](https://taskfile.dev/)，可以使用 `task setup`、`task dev` 和 `task build`。需要与官方更新渠道同名的安装包时，在 macOS 或 Linux 上运行 `task release PLATFORM=linux/amd64`（无 Task 时用 `sh scripts/release-build.sh linux/amd64`；DMG 需要 macOS）。两个入口使用同一套标准编译器和前端生产构建；发布入口还会检查版本、HUD、RPC/JSON 及产物，再按平台命名。打包不需要更新私钥，不会上传，也不会把本地包变成受信更新。

MyGo 0.7.4 会在 Linux 安装包内写入打包时间。同源码重新构建时，即使文件内容相同，`.deb` 和 `.tar.gz` 的 SHA-256 也可能不同；请用随官方发布提供的摘要校验**下载的那份**安装包。官方发布另对安装包清单签名，最后生成 `latest.json`。

开发验证请用隔离目录和夹具，不要触发发布工作流或上传进程内存转储。查找请求链路、扩展入口和对应测试，请从[架构导航](ARCHITECTURE.md)开始；修改时遵守[开发约定](AGENTS.md)，提交前请看[贡献指南](CONTRIBUTING.md)。

## 常见问题

### 默认端口 8321 被占用怎么办？

如果 `8321` 被占用，Studio 会依次尝试 `8322` 到 `8341`，使用第一个可用端口。自定义端口被占用时也会向后尝试最多 20 个端口，最高到 `65535`。

- 如果代理已启动，在「中枢」点击实际监听地址即可复制。仍指向旧端口的客户端需要重新接入，CLI 请用最新的启动命令重启。
- 如果这些端口都不可用，请在「设置」→「网络代理」→「本地代理服务」中填写一个空闲端口，点击「应用」重启代理。

### 自动调度和「切换客户端登录账号」有什么区别？

账号池调度只在模型请求发出去时帮你选号，不会改客户端里当前登录的账号。遇到限流或异常时会尝试切换池内其他合格账号，但不能保证每次重试都成功或会话完全不中断。

手动「切换客户端登录账号」则会更新客户端本地凭据，并按你的勾选重启 Antigravity App、IDE 或整个 VS Code（CLI 需手动重启），操作前记得先保存代码。

### 开了代理，为什么看不到模型或请求失败？

按顺序排查这几项通常就能定位：

1. 在「模型」页确认目标模型已经启用；
2. 在「中枢」页确认本地代理正在运行，且目标客户端已接入当前端口；
3. 检查账号实际拥有的模型权限、剩余额度，以及第三方服务商的连通性测试结果；
4. 用「网络体检」和「日志」看具体报错，必要时保存工作后彻底重启一次客户端。

### 数据存在哪里？哪些内容会离开电脑？

Studio 把账号凭据、配置和调用记录写在本机。会话列表还会读取各宿主已有的会话文件或数据库。**本地保存不等于离线运行**：

| 使用的功能 | 请求发往哪里、携带什么 |
| :--- | :--- |
| 登录、令牌续签、额度与官方模型目录刷新 | 访问 Google 相应服务，按请求使用授权码、刷新令牌或访问令牌。启用自动刷新后，部分请求会在后台发生。 |
| 对话、AI 标题与提示词优化 | 官方请求发往 Google；BYOK 请求发往你配置的模型端点，也可以是本地服务。模型会收到完成这次任务所需的内容，例如待优化的提示词或用于拟标题的会话片段。 |
| 侧栏网络状态 | 启动、窗口回到前台或手动重测时，Studio 按全局出站设置匿名访问 Cloudflare 和 Google。Cloudflare 根据请求的公网 IP 返回地区，Studio 只保留地区码。Google 条款页的国家版本单独展示。代理按域名分流时，两者可能不同。 |
| 连通性测试与网络体检 | 访问相应的诊断或模型端点；模型连通性测试可能发出实际探测请求。使用 AI 诊断建议时，探测结果也会作为模型输入。 |
| 检查与下载更新 | 向项目发布渠道查询版本，下载所选平台的安装包及校验文件；不需要提交账号凭据或会话内容。 |

隐私模式只改变界面显示，不会擦除本地文件里的原值。公开反馈前，请逐项检查截图和日志里的邮箱、会话标题、路径及凭据，不要上传账号导出文件。

### macOS 提示“已损坏”或“无法打开”怎么办？

这类提示通常是因为安装包尚未经过苹果开发者公证，系统给下载文件加了隔离标记（quarantine），但也可能是下载不完整或文件损坏。请先确认安装包来自官方 [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) 并核对随附的 `.sha256` 校验值；确认来源与完整性没问题后，再执行文首的 `xattr` 命令仅对该应用解除隔离。不要为了省事去全局关闭 macOS Gatekeeper。

### Studio 和 Cockpit 怎么选？

Antigravity Studio 侧重桌面端的账号池调度、第三方模型代理以及四个客户端的统一管理；[Antigravity IDE Cockpit](https://open-vsx.org/extension/yuzhiqiang/antigravity-ide-cockpit) 侧重 IDE 内部的轻量切号和上下文用量查看。看自己需要单用，也可以配合着一起用。

## 反馈与社区

- **安全问题**：请按[安全报告说明](SECURITY.md)私下联系，不要在公开 Issue 或群聊中发送细节。
- **普通问题与建议**：[GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues)（请附应用版本、系统版本、复现步骤和脱敏后的报错信息，不要上传 Token、API Key 或私人会话）。
- **QQ 交流群**：`613214996`（日常答疑、配置交流与新版本通知）。

## 许可证

项目自有源码采用 [MIT 许可证](LICENSE)。使用、修改或再分发时请保留版权和许可声明。

第三方依赖和素材仍按各自的许可分发，例如 [Inter 字体（SIL OFL 1.1）](frontend/public/Inter%20Font%20License.txt)、[Lucide 图标（ISC，部分源自 MIT 许可的 Feather）](frontend/public/lucide-react-LICENSE.txt) 和 [react-useanimations（MIT）](frontend/public/react-useanimations-LICENSE.txt)。项目许可不授予第三方商标权。

## 免责声明

本项目是独立第三方工具，与 Google 或 Antigravity 官方无任何关联。使用过程中请遵守各服务商的使用条款；多账号调度与独立出站代理无法绕过服务商的权限、配额或风控策略，也不承诺防封号、持续可用或请求不中断。涉及重要账号和数据时，请自行评估风险并做好备份。
