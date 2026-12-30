<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="88">

# Antigravity Studio

把 Antigravity 用顺手的本地桌面助手：管账号密码本与独立浏览器、把其他模型接进原生客户端且不丢上下文、查日志算用量、可选多账号自动切号；懒得自己配，还能直接丢给 AI 帮你搞定。纯本地运行，没有中转服务器。

[English](../README.md) · **简体中文** · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md)<br>
[Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Bahasa Indonesia](README.id.md) · [Tiếng Việt](README.vi.md) · [Русский](README.ru.md)

[![Release](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![License](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![QQ 群](https://img.shields.io/badge/QQ%E7%BE%A4-613214996-12B7F5?style=flat-square)](#支持)

[AI 一键安装](#ai-setup) · [功能演示](#功能演示) · [能干什么](#它能帮你干什么) · [主题广场](https://yuzhiqiang1993.github.io/antigravity-themes/) · [下载](#下载) · [使用](#使用) · [使用指南](https://yuzhiqiang1993.github.io/antigravity-studio/) · [界面截图](#界面截图) · [常见问题](#常见问题) · [更新日志](../CHANGELOG.md)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../img/zh/overview-dark.png">
    <img alt="Antigravity Studio 中枢界面预览" src="../img/zh/overview.png" width="92%">
  </picture>
</p>

<a name="ai-setup"></a>

## 不知道怎么下载安装？复制下面这段话发给 AI

把下面这段提示词直接复制发给任意支持终端或电脑操作的 AI 助手（Antigravity、Claude Code、Codex、Cursor 等），AI 会自动识别你的系统架构、校验并安装最新版 Antigravity Studio、帮你装好 AI 控制模块（`studioctl` 与技能指南 / MCP），再一步步引导你上手：

```text
请帮我从零下载、安装并配置本机的 Antigravity Studio（开源仓库：https://github.com/yuzhiqiang1993/antigravity-studio ），全程用通俗的话告诉我每一步在做什么，不要让我自己去翻网页或手动找安装包：

1. 检测我的操作系统和 CPU 架构（macOS Apple Silicon/Intel、Windows x64、Linux x64/ARM64），优先读取官方最新元数据 https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest/download/latest.json（无法访问时参考 https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest ），找出最新版对应的官方安装包下载地址与官方 SHA-256 摘要（可在 latest.json 的 base64 manifest 或 Release 页核对）。
2. 如果我已经装过旧版且正在运行，先提醒我从托盘退出旧版；然后下载对应安装包并计算本地 SHA-256 进行比对，摘要不一致立刻停止，不要跳过校验。
3. 按我的系统完成安装并启动 Antigravity Studio（涉及 sudo、系统权限或安全弹窗前先征得我同意）：
   - macOS：挂载 DMG 并复制到 `/Applications/Antigravity Studio.app`，核对校验无误并经我同意后仅对该应用执行 `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`，不要关闭全局 Gatekeeper；
   - Windows：运行 `.exe` 安装程序，如遇 SmartScreen 或 Defender 误报，教我按官方 SHA-256 核验后放行；
   - Linux：Debian/Ubuntu 安装 `.deb`，其他发行版解压 `.tar.gz` 到合适目录。
4. 安装并接通 Studio 的 AI 控制模块资源：
   - 引导我在刚打开的 Studio 欢迎页（或左侧栏「AI 助手与指南」）点击「一键安装」（若已装但未开启则点「一键启用」），自动安装 `studioctl` 命令行工具及本机已检测 AI 助手（Antigravity / ~/.agents / Claude Code / Codex / Cursor）的技能指南 `SKILL.md`；如果你需要通过 MCP 接入，提示我从同一页面复制 MCP JSON 配置并告诉我怎么粘贴生效；
   - 安装完成后运行 `studioctl status --json`（如 `studioctl` 暂未进 PATH，可直接用主程序执行 `ctl status --json`）确认本机控制面已连通，并顺手用 `studioctl update changelog --json` 告诉我当前版本有哪些核心亮点。
5. 全部就绪后，根据当前状态列出接下来建议做的事（如接入 Antigravity 客户端、用账号密码本与独立浏览器管日常账号、把 DeepSeek / Claude / Ollama 等外部或本地模型接进原生 Antigravity、按需开启多账号池、浏览安装社区主题与输入框精灵等），问我想先从哪一项开始并陪我完成。全程不要在聊天中向我索取账号密码、Token、API Key 或备份口令。如果安装和配置顺利，最后可以顺带给我主仓链接和社区主题仓库 https://github.com/yuzhiqiang1993/antigravity-themes 方便我收藏。
```

## 功能演示

https://github.com/user-attachments/assets/56421265-6e84-4f2f-b978-e81ce126fbb6

> 2 分 18 秒中文演示：四端接入、多账号自动接力、单号代理与 Google 常用链接、BYOK 接 DeepSeek / Ollama、输入框状态栏、跨端会话和本地用量。

## 它能帮你干什么

- **懒得自己研究配置，直接丢给 AI 搞定**：点一下「一键安装」装好 `studioctl` 和技能指南（或复制 MCP 配置），把提示词发给本机 AI 助手（Antigravity、Claude Code、Codex、Cursor 等），装软件、接客户端、配独立浏览器和查单次报错都能让 AI 代劳。
- **本机账号密码本 + 一号一独立浏览器**：进「账号管理」统一管密码、实时 2FA 动态验证码、辅助邮箱、冷静期、备注和备选代理；每个号可以绑一个隔离的浏览器环境和专属代理、区域与指纹，日常登录、过验证、去申诉一键拉起对应窗口不串号。
- **把其他模型接进原生 Antigravity，切模型不丢上下文**：内置 34 个常见预设加自定义入口，DeepSeek、OpenAI、Anthropic、Gemini、Vertex AI（支持服务账号 JSON 走项目赠金）、OpenRouter、硅基流动、百炼、方舟、Kimi、智谱，加上本机 Ollama、LM Studio、vLLM 都能直接塞进原生 Antigravity 模型下拉里用。同一段对话原地换模型接着聊，上下文和原生工具全都在；支持测 Fast 档位和调自动压缩上限。
- **多账号额度管理与自动切号（完全可选）**：只有一个号直接关掉调度照常使用其他全部功能；手头号多时，一屏看清 Gemini 和 Claude 的 5 小时与周额度，支持故障转移、重置优先、粘性会话、负载均衡四种策略、单号专属代理、批量唤醒和 18 条 Google 常用链接。
- **四个官方客户端都能接**：自动识别 Antigravity App、Antigravity IDE、Antigravity CLI 和 VS Code 插件，一键接入或切回直连，启动前先查节点和模型目录完整度，支持启动透传代理与 App 本地 Gemini Key 冲突一键清理。
- **输入框状态栏、下一句预测与实验开关**：在客户端输入框挂一条轻量状态栏，实时看当前路由账号、余量、速度、上下文拆解，自带一键优化提示词、下一句预测（App）和聊天文件右键菜单；「应用定制 → 实验开关」还能一键打开原生多语言、原生跨对话记忆、Computer Use 等隐藏功能。
- **主题广场与输入框互动精灵**：内置社区主题库 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes)，支持日夜双模式主题一键安装、拿自己的图片自动取色做主题、随宿主对比度和对话宽度自动适配，配合状态栏还能在输入框上沿养互动精灵（可先逛 [在线主题广场](https://yuzhiqiang1993.github.io/antigravity-themes/)，或按 [贡献指南](https://github.com/yuzhiqiang1993/antigravity-themes/blob/main/CONTRIBUTING.md) 提 PR 上榜）。
- **子代理与安全审查分流，省主力额度**：把后台调研、审查和 PolicyGuardian 工具安全审查按全局兜底、6 类角色或精确类型分给便宜或本地模型，外部模型报错时自动回退官方防卡死。
- **跨端聊天记录、用量账单与调用日志**：四个端的聊天记录收进一张表里搜索、清理、弹窗直看消息、跨端接力、导入 `.code-workspace` 或 AI 起名；本地算清 Token 拆解、估算花费、套餐估值和模型实测速度，请求慢或报错了直接翻选号决策，也能一键点「帮我查这次」丢给 AI。
- **换机备份与可选端到端加密同步**：跨电脑同步 Google 账号列表、账号密码本、全量浏览器配置和 BYOK 模型策略，支持本地同步目录（iCloud / OneDrive / Syncthing）、GitHub / Gitee 私有仓库、S3（R2 / OSS / COS / MinIO）、WebDAV 和 `.agysync` 离线包，可选 Argon2id + XChaCha20-Poly1305 加密与敏感凭据按需开关，写前自动留回滚副本。
- **纯 Go 原生界面、全局快捷键与 10 种语言**：主窗口和托盘全面切到 MyGo 原生界面，省 CPU 和内存；支持托盘轻量模式、自定义侧栏、任意应用呼出的全局快捷键、Ed25519 + SHA-256 强制验签更新，以及简体中文、繁体中文、英语、日语、韩语、西班牙语、巴西葡萄牙语、印尼语、越南语、俄语 10 种界面语言。

## 下载

去 [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) 下对应系统的包（把下面 `<version>` 换成实际版本号）。

| 平台 | 安装包 | 说明 |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | 打开 DMG，拖进「应用程序」 |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | 打开 DMG，拖进「应用程序」 |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | 双击安装，原生版无需 WebView2 |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Debian / Ubuntu 用 `.deb`（如 `linux-x64.deb`），其他发行版用 `.tar.gz` |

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

托盘可用时，关闭主窗口后 Studio 仍在后台运行。手动覆盖安装前，请从托盘菜单退出并备份重要数据。如果托盘创建失败，关闭主窗口会直接退出 Studio。

## 使用

> 想把账号密码本与独立浏览器、把其他模型接进原生客户端、可选多账号切号、子代理分流和日志排障一次摸透，直接看在线版 [《Antigravity Studio 使用指南》](https://yuzhiqiang1993.github.io/antigravity-studio/)（也可直接在仓库里读 [docs/README.md](../docs/README.md)）。

**三步跑通**

1. **先加账号或模型**：去「账号额度」页登几个 Google 号并打开账号池选好策略；或者去「模型服务」页挑个预设填上 API Key，把要用的模型打开。
2. **给客户端开代理**：去「调度中枢」页点对应客户端的「接入」。用 CLI 的话点「启动命令」复制，在终端里跑 `agy-studio` 就行。
3. **发条消息确认走通**：切回客户端选模型发一句话，回「调度中枢」或「调用日志」看请求有没有正常走通。如果提示重启客户端，记得先保存代码。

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

<details>
<summary>中枢界面、Composer HUD 状态栏与系统托盘</summary>

![客户端界面增强 (Composer HUD)](../img/zh/composer_hud.png)

<p align="center">
  <img src="../img/zh/tray_popover.png" alt="系统托盘悬浮窗与轻量模式" width="388">
</p>

</details>

<details>
<summary>账号额度、调度设置与客户端切号</summary>

![账号额度与调度策略](../img/zh/account_quota.png)
![账号池调度设置](../img/zh/account_pool_relay.png)
![切换客户端登录账号](../img/zh/account_switch.png)

</details>

<details>
<summary>模型管理、服务商预设与子代理路由</summary>

![模型管理](../img/zh/model_management.png)
![服务商预设](../img/zh/provider_presets.png)
![子代理分角色路由](../img/zh/settings_subagent.png)

</details>

<details>
<summary>跨端会话与 AI 生成标题</summary>

![跨端会话管理](../img/zh/session_management.png)
![AI 生成标题](../img/zh/session_rename_ai.png)

</details>

<details>
<summary>用量统计、调用日志、网络体检与常规设置</summary>

![用量统计](../img/zh/usage_statistics.png)
![调用日志](../img/zh/activity_logs.png)
![网络体检](../img/zh/health_doctor.png)
![常规设置](../img/zh/settings_general.png)

</details>

## 常见问题

<details>
<summary>默认端口 8321 被占了怎么办？</summary>

Studio 不会在后台悄悄换端口，免得把现有客户端配置搅乱。去「设置 → 网络代理」换个空闲端口，再按提示同步更新客户端的代理配置就行；还指着旧端口的客户端会连不上。

</details>

<details>
<summary>账号池自动调度和「切换客户端登录账号」有什么区别？</summary>

- **账号池调度**：只在模型请求发出去时替你选号，不会动客户端当前登录的账号。撞限流或报错时会试着切到池里别的可用号，但不保证每次重试都能成功。
- **切换客户端登录账号**：直接改写客户端本机凭据，默认热切不重启；如果没切过去，可按需勾选重启 Antigravity App、IDE 或整个 VS Code（CLI 需自己在终端重开），重启前记得先保存代码。

</details>

<details>
<summary>开了代理，为什么看不到模型或者发不出去？</summary>

按这四步查一遍，基本都能定位：

1. 去「模型服务」页看目标模型有没有启用；
2. 去「调度中枢」页看本地代理在不在跑、客户端有没有接入当前端口；
3. 看账号本身有没有对应模型权限、还剩多少额度，以及第三方服务商的连通测试结果；
4. 用「网络体检」和「调用日志」看具体报错，必要时保存好工作彻底重启一次客户端。

</details>

<details>
<summary>数据存在哪？什么东西会发出去？</summary>

账号凭据、配置、用量统计和调用日志都存在你电脑本地，不会经过中转服务器。离开本机的流量主要是客户端发出的模型请求（直连 Google 或你自己配的服务商，走对应的出站代理）、你主动触发的 AI 生成标题或提示词优化，以及用于版本更新检查、公告获取、社区主题统计和匿名装机活跃计数的基础请求（不含账号凭据或对话内容）。截屏或导出日志分享前，记得先脱敏（中枢顶栏也可以直接开隐私模式）。

Antigravity App 的 Composer HUD 默认开启「下一句预测」。回复结束后，它会自动把当前会话最近最多 3 轮的问答摘录发给所选模型，可能消耗额度。在「界面增强 → 偏好设置」中可关闭预测或改用本地模型。

</details>

<a name="contributors"></a>

## 贡献者

感谢所有通过问题反馈、源码级排查、功能建议和社区支持一起打磨 Antigravity Studio 的朋友（按贡献数量与深度综合排序）。主题创作者请见 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators)。

<!-- AUTO:CONTRIBUTORS:START -->
<table>
  <tr>
    <td align="center" width="150"><a href="https://github.com/guilingzhouyi-creator"><img src="https://avatars.githubusercontent.com/guilingzhouyi-creator?s=128" width="52" height="52" alt="@guilingzhouyi-creator"/><br/><sub><b>@guilingzhouyi-creator</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aguilingzhouyi-creator">28 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/q969468098"><img src="https://avatars.githubusercontent.com/q969468098?s=128" width="52" height="52" alt="@q969468098"/><br/><sub><b>@q969468098</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aq969468098">15 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zpvel"><img src="https://avatars.githubusercontent.com/zpvel?s=128" width="52" height="52" alt="@zpvel"/><br/><sub><b>@zpvel</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azpvel">5 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/shiyangh76-max"><img src="https://avatars.githubusercontent.com/shiyangh76-max?s=128" width="52" height="52" alt="@shiyangh76-max"/><br/><sub><b>@shiyangh76-max</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Ashiyangh76-max">3 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/asdfgh1445"><img src="https://avatars.githubusercontent.com/asdfgh1445?s=128" width="52" height="52" alt="@asdfgh1445"/><br/><sub><b>@asdfgh1445</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aasdfgh1445">3 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/dev-xdyang"><img src="https://avatars.githubusercontent.com/dev-xdyang?s=128" width="52" height="52" alt="@dev-xdyang"/><br/><sub><b>@dev-xdyang</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Adev-xdyang">2 个 Issue</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/Whyddy-CUIT"><img src="https://avatars.githubusercontent.com/Whyddy-CUIT?s=128" width="52" height="52" alt="@Whyddy-CUIT"/><br/><sub><b>@Whyddy-CUIT</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3AWhyddy-CUIT">2 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/grade1984"><img src="https://avatars.githubusercontent.com/grade1984?s=128" width="52" height="52" alt="@grade1984"/><br/><sub><b>@grade1984</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Agrade1984">3 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/minhthongdoan"><img src="https://avatars.githubusercontent.com/minhthongdoan?s=128" width="52" height="52" alt="@minhthongdoan"/><br/><sub><b>@minhthongdoan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aminhthongdoan">2 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/bili8255"><img src="https://avatars.githubusercontent.com/bili8255?s=128" width="52" height="52" alt="@bili8255"/><br/><sub><b>@bili8255</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Abili8255">4 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/biqiufeng"><img src="https://avatars.githubusercontent.com/biqiufeng?s=128" width="52" height="52" alt="@biqiufeng"/><br/><sub><b>@biqiufeng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/62">1 个 Issue (#62)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/TatsuyaGit"><img src="https://avatars.githubusercontent.com/TatsuyaGit?s=128" width="52" height="52" alt="@TatsuyaGit"/><br/><sub><b>@TatsuyaGit</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ATatsuyaGit">3 个 Issue</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/msynannan"><img src="https://avatars.githubusercontent.com/msynannan?s=128" width="52" height="52" alt="@msynannan"/><br/><sub><b>@msynannan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/48">1 个 Issue (#48)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/DOXX-A"><img src="https://avatars.githubusercontent.com/DOXX-A?s=128" width="52" height="52" alt="@DOXX-A"/><br/><sub><b>@DOXX-A</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/43">1 个 Issue (#43)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CN-fyl"><img src="https://avatars.githubusercontent.com/CN-fyl?s=128" width="52" height="52" alt="@CN-fyl"/><br/><sub><b>@CN-fyl</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/61">1 个 Issue (#61)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CleoCheng"><img src="https://avatars.githubusercontent.com/CleoCheng?s=128" width="52" height="52" alt="@CleoCheng"/><br/><sub><b>@CleoCheng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/35">1 个 Issue (#35)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zhaiiker"><img src="https://avatars.githubusercontent.com/zhaiiker?s=128" width="52" height="52" alt="@zhaiiker"/><br/><sub><b>@zhaiiker</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azhaiiker">2 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/baichuan335"><img src="https://avatars.githubusercontent.com/baichuan335?s=128" width="52" height="52" alt="@baichuan335"/><br/><sub><b>@baichuan335</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/41">1 个 Issue (#41)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/fiyangtahvn"><img src="https://avatars.githubusercontent.com/fiyangtahvn?s=128" width="52" height="52" alt="@fiyangtahvn"/><br/><sub><b>@fiyangtahvn</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/28">1 个 Issue (#28)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/wuqianxing"><img src="https://avatars.githubusercontent.com/wuqianxing?s=128" width="52" height="52" alt="@wuqianxing"/><br/><sub><b>@wuqianxing</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/46">1 个 Issue (#46)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/vulcanford"><img src="https://avatars.githubusercontent.com/vulcanford?s=128" width="52" height="52" alt="@vulcanford"/><br/><sub><b>@vulcanford</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/45">1 个 Issue (#45)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/ctmgz123-commits"><img src="https://avatars.githubusercontent.com/ctmgz123-commits?s=128" width="52" height="52" alt="@ctmgz123-commits"/><br/><sub><b>@ctmgz123-commits</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/26">1 个 Issue (#26)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/xmsz-stu"><img src="https://avatars.githubusercontent.com/xmsz-stu?s=128" width="52" height="52" alt="@xmsz-stu"/><br/><sub><b>@xmsz-stu</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/5">1 个 Issue (#5)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/gzqjy"><img src="https://avatars.githubusercontent.com/gzqjy?s=128" width="52" height="52" alt="@gzqjy"/><br/><sub><b>@gzqjy</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/14">1 个 Issue (#14)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/mrfingerblack-eng"><img src="https://avatars.githubusercontent.com/mrfingerblack-eng?s=128" width="52" height="52" alt="@mrfingerblack-eng"/><br/><sub><b>@mrfingerblack-eng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/31">1 个 Issue (#31)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/1371030"><img src="https://avatars.githubusercontent.com/1371030?s=128" width="52" height="52" alt="@1371030"/><br/><sub><b>@1371030</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/8">1 个 Issue (#8)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/houko"><img src="https://avatars.githubusercontent.com/houko?s=128" width="52" height="52" alt="@houko"/><br/><sub><b>@houko</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/66">1 个 Issue (#66)</a></sub></td>
  </tr>
</table>
<!-- AUTO:CONTRIBUTORS:END -->

## 支持

觉得顺手就点个 Star。

- **主题生态与投稿**：浏览 [在线主题广场](https://yuzhiqiang1993.github.io/antigravity-themes/)，或前往 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) 通过 PR 投稿你的日夜双模式主题与互动精灵——合并后自动上架 Studio 主题广场并计入社区创作者榜。
- **问题反馈与建议**：直接提 [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues)，附上应用版本、系统版本、复现步骤和脱敏后的报错信息，别把 Token、Key 或私人对话贴上去。
- **日常交流**：QQ 群 `613214996`（答疑与发版通知）。

<a href="https://star-history.com/#yuzhiqiang1993/antigravity-studio&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date&theme=dark">
    <img alt="Star History" src="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date" width="640">
  </picture>
</a>

## 许可证与免责声明

- **许可证**：[MIT License](../LICENSE)。
- **免责声明**：独立第三方工具，与 Google 或 Antigravity 官方没有关联。请遵守各服务商的使用条款；多账号调度和独立出站代理绕不过服务商的权限、配额与风控，也不承诺防封号、持续可用或请求不中断。重要账号和数据请自行评估风险并做好备份。
