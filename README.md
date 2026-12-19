<div align="center">

<img src="img/icon.png" alt="Antigravity Studio" width="88">

# Antigravity Studio

给 Antigravity 用的桌面端多账号调度与模型代理工具。纯本地网关，无遥测，不经过任何第三方中转服务器。

**简体中文** · [English](README.en.md)

[![Release](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![License](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](LICENSE)
[![QQ 群](https://img.shields.io/badge/QQ%E7%BE%A4-613214996-12B7F5?style=flat-square)](#反馈与社区)

[功能](#功能) · [下载](#下载) · [使用](#使用) · [使用指南](https://yuzhiqiang1993.github.io/antigravity-studio/) · [界面截图](#界面截图) · [本地构建](#技术栈与本地构建) · [常见问题](#常见问题) · [更新日志](CHANGELOG.md)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="img/zh/overview-dark.png">
    <img alt="Antigravity Studio 中枢界面预览" src="img/zh/overview.png" width="92%">
  </picture>
</p>

## 功能

- **四个客户端都能接**：Antigravity App、Antigravity IDE、Antigravity CLI 和 VS Code 插件自动识别，点一下就能接入本地代理或切回官方直连。桌面端支持填附加启动参数，启动前还会先帮你查一遍节点和模型目录有没有异常。
- **多账号池，撞限流自己切**：把多个 Google 账号放进一个面板，统一看 Gemini 和 Claude 两个池子的 5 小时与周额度。开账号池后有四种策略可选：主号优先的故障转移、谁快重置先用谁的重置优先、保缓存命中的粘性会话，还有按权重分摊的负载均衡。换号阈值同时盯 5h 和周额度，单账号能配独立的 HTTP/SOCKS5 出站代理，顺手也带了批量唤醒和 18 条 Google 常用链接。
- **自带 Key 接第三方和本地模型（BYOK）**：内置 30 多个预设，OpenAI、Anthropic、Gemini、Vertex AI（支持直接拖入服务账号 JSON 走项目赠金）、DeepSeek、OpenRouter、硅基流动、百炼、方舟、Kimi、智谱，加上本地的 Ollama、LM Studio、vLLM，填上 Key 就能用。还能测延迟、调上下文压缩预备线（提前触发客户端压缩，改不了模型物理上限）。
- **中枢拓扑 + 输入框状态栏（Composer HUD）**：哪条对话走了哪个号、为什么选它、上游实际回了什么模型，中枢页连线一眼看清，截图分享前点顶栏隐私模式就能隐藏敏感信息。支持的客户端还能在输入框上方挂一条轻量状态栏，直接看当前路由账号、剩余额度、输出速率和上下文占用，顺带一键优化提示词。
- **子代理分流，省主力额度**：调研、浏览、审查这些子代理任务没必要全跑最贵的模型。设置里可以先定一条「全局兜底策略」，也能按角色或精确类型单独指定走官方默认、跟主会话，还是切到别的模型。
- **跨端会话汇总与 AI 起名**：四个客户端的聊天记录收拢到一个列表里，按工程、来源、上下文水位或清理规则筛着看，能展开主会话和子代理的调用树和开销对比。默认标题看不出写的啥，点一下让指定模型生成几个短标题就行。
- **本地用量、日志、加密同步与本机 AI 控制**：按时间段算 Token 拆解（普通输入、缓存读取、正文输出、思考推理）、缓存命中率和估算花费，支持自定义计费单价；支持账号池与 BYOK 配置的端到端加密备份同步（本地 / iCloud / WebDAV / S3 / GitHub），并内置环回鉴权的 `studioctl` CLI 与 MCP 控制面。请求不对劲时，去日志翻完整请求数据和选号决策，或者跑一遍网络体检定位卡在 DNS、直连还是本地网关。
- **后台省内存，更新验签**：macOS、Windows、Linux 都有系统托盘；开了轻量模式，关掉主窗口就释放前端内存（macOS 顺便藏掉 Dock 图标），代理和调度在后台照常跑。应用内更新强制校验 Ed25519 签名和 SHA-256 摘要，校验不通过不会跳过验签。

## 下载

去 [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) 下对应系统的包（把下面 `<version>` 换成实际版本号）。

| 平台 | 安装包 | 说明 |
| :--- | :--- | :--- |
| macOS (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | 打开 DMG，拖进「应用程序」 |
| macOS (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | 打开 DMG，拖进「应用程序」 |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | 双击安装，依赖 Microsoft Edge WebView2 运行库 |
| Linux (x64 / ARM64) | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Debian / Ubuntu 用 `.deb`（如 `linux-x64.deb`），其他发行版用 `.tar.gz` |

**macOS 首次打开**

没买苹果开发者公证，拖进「应用程序」后直接点开会被系统报“已损坏”或“无法打开”。先对照 Release 页安装包右侧的 SHA-256 确认文件没下坏，再在终端跑下面这行，只给这一个应用解除隔离（别去全局关 Gatekeeper）：

```bash
sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
```

**Windows 安全提示**

个人免费工具没买商业代码签名证书，Windows 拦一下很常见：

- **SmartScreen 蓝屏（“Windows 已保护你的电脑”）**：确认包来自官方 Release 且校验无误后，点「更多信息」→「仍要运行」。
- **Windows Defender 误报隔离**：先在 PowerShell 跑 `Get-FileHash` 核对 SHA-256，一致后把 `%LOCALAPPDATA%\Programs\Antigravity Studio`（以及放安装包的下载目录）加到 **Windows 安全中心 → 病毒和威胁防护 → 管理设置 → 排除项**，不要按 ThreatID 全局放行。

```powershell
Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
```

**Linux 安装与托盘**

提供 `x64` 和 `arm64` 的 `.deb` 与 `.tar.gz`。托盘走原生菜单，GNOME 桌面需要装好 AppIndicator / StatusNotifier 扩展才能看到图标。

**覆盖升级前先退出旧版**

点关闭按钮默认只是藏到托盘里，没真退出。手动覆盖安装前先从托盘菜单彻底退出，重要数据随手备一份。

## 使用

> 想把账号池调度、BYOK 模型接入、子代理分流、网络体检和排障一次摸透，可以直接看在线版 [《Antigravity Studio 使用指南》](https://yuzhiqiang1993.github.io/antigravity-studio/)（也可直接在仓库里读 [docs/README.md](docs/README.md)）。

**三步跑通**

1. **先加账号或模型**：去「账号」页登几个 Google 号并打开账号池选好策略；或者去「模型」页挑个预设填上 API Key，把要用的模型打开。
2. **给客户端开代理**：去「中枢」页点对应客户端的「接入」。用 CLI 的话点「启动命令」复制，在终端里跑 `agy-studio` 就行。
3. **发条消息确认走通**：切回客户端选模型发一句话，回「中枢」或「日志」看请求有没有正常走通。如果提示重启客户端，记得先保存代码。

**工作原理**

```text
Antigravity 客户端 (App / IDE / CLI / VS Code 插件)
                       │
                       ▼  本地请求发往 127.0.0.1:8321（仅环回监听，端口可改）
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

## 界面截图

> 截图中的账号、会话和用量均为演示数据。

<details>
<summary>中枢界面、Composer HUD 状态栏与系统托盘</summary>

![客户端界面增强 (Composer HUD)](img/zh/composer_hud.png)

<p align="center">
  <img src="img/zh/tray_popover.png" alt="系统托盘悬浮窗与轻量模式" width="388">
</p>

</details>

<details>
<summary>账号额度、调度设置与客户端切号</summary>

![账号额度与调度策略](img/zh/account_quota.png)
![账号池调度设置](img/zh/account_pool_relay.png)
![切换客户端登录账号](img/zh/account_switch.png)

</details>

<details>
<summary>模型管理、服务商预设与子代理路由</summary>

![模型管理](img/zh/model_management.png)
![服务商预设](img/zh/provider_presets.png)
![子代理分角色路由](img/zh/settings_subagent.png)

</details>

<details>
<summary>跨端会话与 AI 生成标题</summary>

![跨端会话管理](img/zh/session_management.png)
![AI 生成标题](img/zh/session_rename_ai.png)

</details>

<details>
<summary>用量统计、调用日志、网络体检与常规设置</summary>

![用量统计](img/zh/usage_statistics.png)
![调用日志](img/zh/activity_logs.png)
![网络体检](img/zh/health_doctor.png)
![常规设置](img/zh/settings_general.png)

</details>

## 技术栈与本地构建

Antigravity Studio 采用单进程本地桌面架构：

- **后端与网关**：Go `1.27.3` + 纯 Go SQLite（`modernc.org/sqlite`），零 CGO 依赖
- **桌面宿主**：MyGo `0.7.4`
- **前端界面**：React 19 + TypeScript + Tailwind CSS v4 + Zustand + Vite 8（使用 Bun 管理依赖）

复现 CI 构建请使用 **Go 1.27.3、Bun 1.3.14** 及 **Node.js 22.13+ LTS**（构建 Windows 安装包另需 NSIS `makensis`）。在仓库根目录执行：

```bash
# 安装根目录与前端依赖
bun install --frozen-lockfile
bun install --cwd frontend --frozen-lockfile

# 启动桌面开发模式（热重载）
bunx --no-install mygo dev

# 构建当前平台安装包（可用 -platform 指定目标，如 darwin/arm64、windows/amd64）
bunx --no-install mygo build
```

如果装了 [Task](https://taskfile.dev/)，可直接用 `task setup`、`task dev` 和 `task build`。需要与官方发布渠道同名的安装包并跑完产物检查时，在 macOS 或 Linux 上运行 `task release PLATFORM=darwin/arm64`（无 Task 时运行 `sh scripts/release-build.sh darwin/arm64`；打包不需要更新签名私钥，不会自动上传）。

> MyGo 0.7.4 会在 Linux 安装包内写入打包时间戳，同源码重新构建时 `.deb` 和 `.tar.gz` 的 SHA-256 可能不同；请以官方发布附带的摘要校验你实际下载的那份安装包。

开发验证请用隔离目录和夹具，不要触发发布工作流或上传进程内存转储。包职责、模块边界与开发约定见[开发指南](AGENTS.md)，提交 PR 前请看[贡献指南](CONTRIBUTING.md)。

## 常见问题

<details>
<summary>默认端口 8321 被占了怎么办？</summary>

如果 `8321` 被占用，Studio 会依次尝试向后顺延绑定 `8322` 到 `8341` 中第一个可用端口（自定义端口被占时同样向后尝试最多 20 个端口，最高到 `65535`）。

- 代理启动后，在「中枢」点实际监听地址即可复制；还指着旧端口的客户端需要重新点一次接入（CLI 用新启动命令重启）。
- 如果顺延区间全被占了，去「设置 → 网络代理 → 本地代理服务」填一个空闲端口点「应用」即可。

</details>

<details>
<summary>账号池自动调度和「切换客户端登录账号」有什么区别？</summary>

- **账号池调度**：只在模型请求发出去时替你选号，不会动客户端当前登录的账号。撞限流或报错时会试着切到池里别的可用号，但不保证每次重试都能成功。
- **切换客户端登录账号**：会直接改写客户端本地凭据，并按你的勾选重启 Antigravity App、IDE 或整个 VS Code（CLI 要自己在终端重开），切之前记得先保存代码。

</details>

<details>
<summary>开了代理，为什么看不到模型或者发不出去？</summary>

按这四步查一遍，基本都能定位：

1. 去「模型」页看目标模型有没有启用；
2. 去「中枢」页看本地代理在不在跑、客户端有没有接入当前端口；
3. 看账号本身有没有对应模型权限、还剩多少额度，以及第三方服务商的连通测试结果；
4. 用「网络体检」和「日志」看具体报错，必要时保存好工作彻底重启一次客户端。

</details>

<details>
<summary>数据存在哪？哪些内容会离开电脑？</summary>

账号凭据、配置、用量统计和调用日志都写在本机（会话列表还会读取各宿主本地会话文件或数据库），无遥测上报。**本地保存不等于纯离线运行**：

| 使用的功能 | 请求发往哪里、携带什么 |
| :--- | :--- |
| 登录、令牌续签、额度与官方模型目录刷新 | 访问 Google 相应服务，按请求使用授权码、刷新令牌或访问令牌；启用自动刷新后会在后台定期查询。 |
| 对话、AI 标题与提示词优化 | 官方请求发往 Google；BYOK 请求发往你配置的模型端点（也可为本地服务）。主动点 AI 标题或提示词优化时，对应文本会发给你选定的模型。 |
| 侧栏网络状态、连通性测试与网络体检 | 侧栏按全局出站设置匿名访问 Cloudflare（仅保留地区码）和 Google 条款页；连通性测试与体检访问对应诊断或模型端点（点 AI 诊断建议时探测结果会作为模型输入）。 |
| 加密备份同步（可选） | 仅在你主动配置后，将端到端加密后的备份密文读写到你指定的本地/iCloud 目录、WebDAV、S3 兼容存储或私有 GitHub 仓库。 |
| 检查与下载更新 | 向项目 GitHub 发布渠道查询版本并下载对应平台安装包及签名清单，不携带任何账号凭据或会话数据。 |

隐私模式只改变界面展示，不会擦除本地文件原值。公开贴图或发日志前请逐项检查邮箱、路径与凭据，不要上传账号导出文件。

</details>

<details>
<summary>Studio 和 Cockpit 怎么选？</summary>

Antigravity Studio 侧重桌面端的账号池调度、第三方模型代理以及四个客户端的统一管理；[Antigravity IDE Cockpit](https://open-vsx.org/extension/yuzhiqiang/antigravity-ide-cockpit) 侧重 IDE 内部的轻量切号和上下文用量查看。看自己需要单用，也可以配合着一起用。

</details>

## 反馈与社区

觉得顺手就点个 Star。

- **安全问题**：请按[安全报告说明](SECURITY.md)私下报告，不要在公开 Issue 或群聊中贴漏洞细节。
- **问题反馈与建议**：直接提 [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues)，附上应用版本、系统版本、复现步骤和脱敏后的报错信息，别把 Token、Key 或私人对话贴上去。
- **日常交流**：QQ 群 `613214996`（答疑与发版通知）。

<a href="https://star-history.com/#yuzhiqiang1993/antigravity-studio&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date&theme=dark">
    <img alt="Star History" src="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date" width="640">
  </picture>
</a>

## 许可证与免责声明

- **许可证**：项目自有源码采用 [MIT License](LICENSE)，使用、修改或再分发时请保留版权与许可声明。第三方依赖与素材按各自许可分发，包括 [Inter 字体（SIL OFL 1.1）](frontend/public/Inter%20Font%20License.txt)、[Lucide 图标（ISC / MIT）](frontend/public/lucide-react-LICENSE.txt) 等；项目许可不授予第三方商标权。
- **免责声明**：独立第三方工具，与 Google 或 Antigravity 官方没有关联。请遵守各服务商的使用条款；多账号调度和独立出站代理绕不过服务商的权限、配额与风控，也不承诺防封号、持续可用或请求不中断。重要账号和数据请自行评估风险并做好备份。
