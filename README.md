<div align="center">

<img src="img/icon.png" alt="Antigravity Studio" width="84">

# Antigravity Studio

**Google Antigravity 的原生增强伴侣与本地模型网关 — 覆盖 App、IDE、CLI 与 VS Code。**

原生客户端直接接入 DeepSeek / Claude / Ollama 且不丢上下文 · 实时输入框 HUD、双模式主题与像素精灵 · 单号直接用，多号调度默认可选 · 纯本地运行，零中转服务器。

**简体中文** · [English](readme/README.en.md) · [繁體中文](readme/README.zh-TW.md) · [日本語](readme/README.ja.md) · [한국어](readme/README.ko.md)<br>
[Español](readme/README.es.md) · [Português (Brasil)](readme/README.pt-BR.md) · [Bahasa Indonesia](readme/README.id.md) · [Tiếng Việt](readme/README.vi.md) · [Русский](readme/README.ru.md)

[![Release](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![License](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](LICENSE)
[![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-555?style=flat-square)](#download)
[![主题广场](https://img.shields.io/badge/%E4%B8%BB%E9%A2%98%E5%B9%BF%E5%9C%BA-antigravity--themes-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[核心亮点](#features) · [快速安装](#download) · [AI 一键安装](#ai-setup) · [主题广场](https://yuzhiqiang1993.github.io/antigravity-themes/) · [使用指南](https://yuzhiqiang1993.github.io/antigravity-studio/) · [快速上手](#usage) · [演示视频](#demo-video) · [常见问题](#faq) · [更新日志](CHANGELOG.md)

</div>

<table>
  <tr>
    <td align="center" width="50%">
      <img src="img/demo-hud-pet.webp" alt="原生输入框实时 HUD 与像素精灵状态联动" width="100%"><br/>
      <sub><b>原生输入框 HUD &amp; 互动像素精灵</b> · 思考、调工具、飙速输出实时响应，同屏看余量、缓存命中、速率与上下文占比</sub>
    </td>
    <td align="center" width="50%">
      <img src="img/demo-hud-subagent.webp" alt="派发子代理时 1:1 刷出迷你像素精灵小队" width="100%"><br/>
      <sub><b>1:1 子代理像素小队</b> · 派发子代理时自动冒出迷你分身巡逻，支持零 JS 声明式自制皮肤</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="img/zh/provider_presets.png" alt="34 个内置模型服务商预设（BYOK）" width="100%"><br/>
      <sub><b>34+ 模型预设直插原生列表（BYOK）</b> · DeepSeek / Claude / Vertex AI / Ollama 原地切模型不丢上下文</sub>
    </td>
    <td align="center" width="50%">
      <img src="img/zh/customize_themes.png" alt="社区双模式主题广场与像素精灵" width="100%"><br/>
      <sub><b>社区双模式主题 &amp; 取色工坊</b> · 21+ 日夜双模式主题一键安装，支持 <a href="https://yuzhiqiang1993.github.io/antigravity-themes/">在线广场试玩</a></sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="img/zh/overview-dark.png">
        <img src="img/zh/overview.png" alt="Antigravity Studio 四端统一原生中枢" width="100%">
      </picture><br/>
      <sub><b>四端统一原生桌面中枢</b> · 纯 Go + MyGo（无 WebView2），一屏接管 App / IDE / CLI / VS Code</sub>
    </td>
    <td align="center" width="50%">
      <img src="img/zh/usage_statistics.png" alt="本地用量统计、缓存节省与花费追踪" width="100%"><br/>
      <sub><b>本地用量与花费账单</b> · Token 拆解、缓存命中率、估算费用与分端占比</sub>
    </td>
  </tr>
</table>

<a name="features"></a>

## 核心亮点

- **把外部与本地模型直接接进原生 Antigravity（BYOK）**：内置 34 个常见预设 + 自定义入口（DeepSeek、OpenAI、Anthropic、Gemini、Vertex AI 赠金、OpenRouter、硅基流动、百炼、方舟、Kimi、智谱，以及本机 Ollama / LM Studio / vLLM），直接出现在原生模型下拉列表里；同一段对话随时原地切模型，完整保留上下文和原生工具，并支持把子代理与 PolicyGuardian 分流到便宜或本地模型。
- **实时输入框 HUD、社区主题与互动像素精灵**：在输入框上方挂一条轻量状态栏，实时看当前路由、5 小时/周余量、首字与吐字速率、缓存命中和上下文拆解，自带一键润色提示词和下一句预测（App）；内置 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) 双模式主题广场、照片取色工坊与零 JS 像素精灵，还能一键管理实验开关。
- **单号零负担，多号按需开**：只有一个 Google 账号？关掉账号池就能正常使用 BYOK、HUD、主题、会话和用量统计；需要管多个账号时，内置本机账号密码本（密码、实时 2FA 动态码、冷静期）、一号一隔离浏览器（专属代理、区域、指纹）和可选的多号调度策略（故障转移、重置优先、粘性会话、负载均衡）。
- **四端统一、跨机加密同步与 AI 控制面**：纯 Go + MyGo 原生应用（低内存无 WebView2，支持 10 种界面语言），同时覆盖 App、IDE、CLI 与 VS Code 插件；支持跨四端聊天记录搜索/接力、Argon2id + XChaCha20-Poly1305 端到端加密同步，以及一键安装 `studioctl` + `SKILL.md` / MCP 交给本机 AI 助手自动配置和排障。

<details>
<summary><b>完整功能一览</b>（四端接入、BYOK 分流、主题定制、账号与浏览器、同步、控制面）</summary>

| 模块 | 核心能力 |
| :--- | :--- |
| **四端接入** | 自动识别 Antigravity App、IDE、CLI 与 VS Code 插件，一键接入/恢复直连、启动前节点与模型目录体检、启动透传代理、清理 App 本地 Gemini Key 冲突。 |
| **模型与分流** | 34 个内置预设 + 自定义、Vertex AI 服务账号 JSON、测 Fast 档位、自定义压缩上限、子代理与 PolicyGuardian 按角色/类型分流并自动回退官方防卡死。 |
| **定制与主题** | Composer HUD（实时状态、提示词润色、下一句预测、文件右键菜单）、App 实验开关、[antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) 主题广场、照片取色工坊、对比度/栏宽自动联动与 `.agtheme` 导出。 |
| **账号与浏览器** | 本机账号密码本（密码、实时 2FA、辅助邮箱、冷静期、备注）、一号一隔离浏览器（代理/区域/指纹）、18 条 Google 常用链接、批量唤醒与可选多账号池。 |
| **会话与观测** | 四端聊天记录搜索/直看/清理/跨端接力、导入 `.code-workspace`、AI 起名、套餐估值与社区分位基准、完整选号时间线与分段耗时分析、隐私模式截图脱敏、一键「帮我查这次」排障。 |
| **备份与同步** | 跨机同步账号、密码本、隔离浏览器与 BYOK 规则，支持本地目录（iCloud / OneDrive / Syncthing）、GitHub / Gitee 私有库、S3（R2 / OSS / COS / MinIO）、WebDAV 与 `.agysync` 离线包，可选 Argon2id + XChaCha20-Poly1305 端到端加密与写前自动回滚副本。 |
| **AI 控制面** | 一键安装 `studioctl` CLI 与本机助手 `SKILL.md`（Antigravity / Claude Code / Codex / Cursor）或本地 stdio MCP（支持按域裁剪 tools），仅环回监听 + `0600` 令牌鉴权，绝不暴露敏感凭据。 |
| **原生客户端** | 纯 Go + MyGo 原生界面（无需 WebView2），托盘轻量模式、自定义侧栏、全局快捷键、Ed25519 + SHA-256 强制验签更新、10 种界面语言。 |

</details>

<a name="download"></a>

## 快速安装

### 方式一：包管理器一行安装（推荐）

**macOS（Homebrew）**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

**Windows（WinGet）**

```powershell
winget install --id yuzhiqiang1993.AntigravityStudio -e
```

<a name="ai-setup"></a>

### 方式二：发一句话让 AI 帮你装

把下面这段直接发给任意能执行命令的 AI 助手（Antigravity、Claude Code、Codex、Cursor 等），它会自动识别系统架构、核验安装并接通 `studioctl` / `SKILL.md` / MCP（完整执行步骤见 [docs/AI_INSTALL.md](docs/AI_INSTALL.md)）：

```text
请帮我安装并配置本机的 Antigravity Studio（https://github.com/yuzhiqiang1993/antigravity-studio）。
先阅读仓库里的 docs/AI_INSTALL.md，优先通过 Homebrew / WinGet 安装（不可用时核对官方 SHA-256 直装），全程用大白话告诉我进度。
涉及 sudo 或系统权限弹窗前先问我，不要在聊天里向我索取密码、Token 或 API Key。
```

### 方式三：手动下载安装包

前往 [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) 下载对应系统的包（`<version>` 替换为实际版本号）：

| 平台 | 安装包 | 说明 |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | 打开 DMG，拖进「应用程序」 |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | 打开 DMG，拖进「应用程序」 |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | 双击安装，无需 WebView2 |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Debian / Ubuntu 用 `.deb`，其他发行版用 `.tar.gz` |

<details>
<summary><b>手动安装首次放行、Linux 托盘与覆盖升级说明</b></summary>

个人免费构建未购商业签名证书，建议优先使用上方 Homebrew / WinGet，或先对照 Release 页核对 SHA-256 后按下方放行：

- **macOS 提示“已损坏”或“无法打开”**：确认 SHA-256 无误并拖入「应用程序」后，仅对该应用清除隔离标记（不要全局关闭 Gatekeeper）：
  ```bash
  sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
  ```
- **Windows SmartScreen / Defender 提示**：先校验哈希，再在 SmartScreen 点「更多信息 → 仍要运行」；如被误隔离，仅将 `%LOCALAPPDATA%\Programs\Antigravity Studio` 加入排除项：
  ```powershell
  Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
  ```
- **Linux 托盘**：GNOME 桌面需安装 AppIndicator / StatusNotifier 扩展以显示系统托盘图标。
- **手动覆盖升级前先退出旧版**：托盘开启时关窗会留在后台运行；手动重装前请先从托盘菜单退出旧版。应用内自动更新会自动完成 Ed25519 签名与 SHA-256 校验。

</details>

<a name="usage"></a>

## 快速上手

> 完整图文指南见 [在线使用文档](https://yuzhiqiang1993.github.io/antigravity-studio/)（仓库本地版：[docs/README.md](docs/README.md)）。

1. **按需准备一项**：去「模型服务」挑个预设填好 API Key / 本机地址启用模型；或者直接保留当前单号（关掉多号池调度），在「应用定制」挑一套主题和精灵；号多时再在「账号额度」按需添加。
2. **接入客户端**：去「调度中枢」点对应客户端的「接入」。使用 CLI 时点击「启动命令」复制并在终端运行 `agy-studio`。
3. **切回客户端直接用**：在原生下拉里选模型发一句话，即可在输入框 HUD、调度中枢和调用日志里看到实时路由与消耗。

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
 可选账号池调度 / 单号直通       OpenAI / Anthropic / Gemini /
 (故障转移/重置优先/粘性/均衡)    DeepSeek / Vertex AI / Ollama ...
          │
          ▼  支持单账号独立 HTTP / SOCKS5 代理
     Google 官方服务
```

<a name="demo-video"></a>

## 功能演示

https://github.com/user-attachments/assets/56421265-6e84-4f2f-b978-e81ce126fbb6

> 2 分 18 秒中文演示：四端接入、BYOK 接 DeepSeek / Ollama、输入框 HUD、多账号调度、单号代理与 Google 常用链接、跨端会话和本地用量。

<details>
<summary>27 秒英文无声快览（Composer HUD、社区主题精灵、34+ BYOK 预设与用量统计）</summary>

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

</details>

<a name="screenshots"></a>

## 更多界面截图

<details>
<summary>Composer HUD 详情、模型管理、子代理分流与系统托盘</summary>

![Composer HUD 上下文窗口拆解](img/zh/composer_hud.png)
![模型管理](img/zh/model_management.png)
![子代理分角色路由](img/zh/settings_subagent.png)

<p align="center">
  <img src="img/zh/tray_popover.png" alt="系统托盘悬浮窗与轻量模式" width="388">
</p>

</details>

<details>
<summary>账号额度、可选调度策略、密码本与隔离浏览器</summary>

![账号额度与调度策略](img/zh/account_quota.png)
![账号池调度设置](img/zh/account_pool_relay.png)
![切换客户端登录账号](img/zh/account_switch.png)
![本机账号密码本与实时 2FA](img/zh/account_vault.png)
![一号一独立浏览器配置](img/zh/browser_profiles.png)

</details>

<details>
<summary>跨端会话、AI 起名、调用日志、网络体检、加密同步与常规设置</summary>

![跨端会话管理](img/zh/session_management.png)
![AI 生成标题](img/zh/session_rename_ai.png)
![调用日志](img/zh/activity_logs.png)
![网络体检](img/zh/health_doctor.png)
![跨机备份与端到端加密同步](img/zh/backup_sync.png)
![常规设置](img/zh/settings_general.png)

</details>

<a name="faq"></a>

## 常见问题

<details>
<summary>如何在原生 Antigravity 里接入 DeepSeek、Ollama、Claude 或 OpenRouter 且不丢上下文？</summary>

在 Studio 左侧进「模型服务」挑一个内置预设（34+ 服务商预设，支持 DeepSeek、OpenAI、Anthropic、Gemini、Vertex AI、OpenRouter 及本机 Ollama / LM Studio / vLLM），填好 API Key 或本机地址并启用模型，再到「调度中枢」接入客户端。模型会直接出现在原生下拉列表里，同一段对话随时原地切换，上下文和原生工具全部保留。

</details>

<details>
<summary>只有一个 Google 账号，也能只用 BYOK、HUD 和主题精灵吗？</summary>

可以。多账号池调度默认完全可选——关闭后客户端直用当前登录号，不会跨号接力，BYOK 模型、子代理分流、输入框 HUD、社区主题与像素精灵、跨端会话管理和本地用量统计全部正常使用。

</details>

<details>
<summary>默认端口 8321 被占了怎么办？</summary>

去「设置 → 网络代理」换一个空闲端口，按提示同步更新客户端配置即可。Studio 不会在后台静默跳端口，避免已有配置突然断连。

</details>

<details>
<summary>账号池调度和「切换客户端登录账号」有什么区别？</summary>

- **账号池调度**：只在请求发出时决定使用哪个账号，不改客户端本身登录态；撞限流或报错时会尝试切换池内其他可用号。
- **切换客户端登录账号**：直接更新客户端本机登录凭据，默认热切不重启；必要时可按需勾选重启运行中的 App / IDE / VS Code（CLI 在终端重开即可）。

</details>

<details>
<summary>开了代理，为什么看不到模型或者发不出去？</summary>

按四步排查即可定位：

1. 在「模型服务」确认目标模型已启用；
2. 在「调度中枢」确认本地代理正在运行且客户端已接入当前端口；
3. 检查账号实际模型权限、剩余额度以及第三方服务商的连通测试结果；
4. 打开「网络体检」与「调用日志」查看具体报错，必要时保存工作后彻底重启客户端。

</details>

<details>
<summary>数据存在哪？什么东西会离开本机？</summary>

账号凭据、密码本、配置、用量统计与调用日志全部留在本地，没有中转服务器。离开本机的流量仅包括：客户端发往 Google 或你自配服务商的模型请求、手动触发的 AI 起名/提示词润色，以及轻量的版本更新检查、公告获取、主题统计和匿名活跃计数（不含凭据和对话正文）。

Antigravity App 的 Composer HUD 默认开启「下一句预测」，每轮回复后会将当前对话最近最多 3 轮摘录发往所选模型（可能消耗额度），可在「应用定制 → 偏好设置」中关闭或改用本地模型。

</details>

<a name="contributors"></a>

## 贡献者

感谢所有通过问题反馈、源码级排查、功能建议和社区支持一起打磨 Antigravity Studio 的朋友（按贡献数量与深度综合排序）。主题创作者请见 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators)。

<!-- AUTO:CONTRIBUTORS:START -->
<table>
  <tr>
    <td align="center" width="150"><a href="https://github.com/guilingzhouyi-creator"><img src="https://avatars.githubusercontent.com/guilingzhouyi-creator?s=128" width="52" height="52" alt="@guilingzhouyi-creator"/><br/><sub><b>@guilingzhouyi-creator</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aguilingzhouyi-creator">31 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/q969468098"><img src="https://avatars.githubusercontent.com/q969468098?s=128" width="52" height="52" alt="@q969468098"/><br/><sub><b>@q969468098</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aq969468098">17 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zpvel"><img src="https://avatars.githubusercontent.com/zpvel?s=128" width="52" height="52" alt="@zpvel"/><br/><sub><b>@zpvel</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azpvel">5 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/shiyangh76-max"><img src="https://avatars.githubusercontent.com/shiyangh76-max?s=128" width="52" height="52" alt="@shiyangh76-max"/><br/><sub><b>@shiyangh76-max</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Ashiyangh76-max">3 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/asdfgh1445"><img src="https://avatars.githubusercontent.com/asdfgh1445?s=128" width="52" height="52" alt="@asdfgh1445"/><br/><sub><b>@asdfgh1445</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aasdfgh1445">3 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/dev-xdyang"><img src="https://avatars.githubusercontent.com/dev-xdyang?s=128" width="52" height="52" alt="@dev-xdyang"/><br/><sub><b>@dev-xdyang</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Adev-xdyang">2 个 Issue</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/Whyddy-CUIT"><img src="https://avatars.githubusercontent.com/Whyddy-CUIT?s=128" width="52" height="52" alt="@Whyddy-CUIT"/><br/><sub><b>@Whyddy-CUIT</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3AWhyddy-CUIT">2 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/grade1984"><img src="https://avatars.githubusercontent.com/grade1984?s=128" width="52" height="52" alt="@grade1984"/><br/><sub><b>@grade1984</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Agrade1984">3 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/minhthongdoan"><img src="https://avatars.githubusercontent.com/minhthongdoan?s=128" width="52" height="52" alt="@minhthongdoan"/><br/><sub><b>@minhthongdoan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aminhthongdoan">2 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CN-fyl"><img src="https://avatars.githubusercontent.com/CN-fyl?s=128" width="52" height="52" alt="@CN-fyl"/><br/><sub><b>@CN-fyl</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ACN-fyl">2 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/bili8255"><img src="https://avatars.githubusercontent.com/bili8255?s=128" width="52" height="52" alt="@bili8255"/><br/><sub><b>@bili8255</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Abili8255">4 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/biqiufeng"><img src="https://avatars.githubusercontent.com/biqiufeng?s=128" width="52" height="52" alt="@biqiufeng"/><br/><sub><b>@biqiufeng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/62">1 个 Issue (#62)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/TatsuyaGit"><img src="https://avatars.githubusercontent.com/TatsuyaGit?s=128" width="52" height="52" alt="@TatsuyaGit"/><br/><sub><b>@TatsuyaGit</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ATatsuyaGit">3 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/msynannan"><img src="https://avatars.githubusercontent.com/msynannan?s=128" width="52" height="52" alt="@msynannan"/><br/><sub><b>@msynannan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/48">1 个 Issue (#48)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/DOXX-A"><img src="https://avatars.githubusercontent.com/DOXX-A?s=128" width="52" height="52" alt="@DOXX-A"/><br/><sub><b>@DOXX-A</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/43">1 个 Issue (#43)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CleoCheng"><img src="https://avatars.githubusercontent.com/CleoCheng?s=128" width="52" height="52" alt="@CleoCheng"/><br/><sub><b>@CleoCheng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/35">1 个 Issue (#35)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zhaiiker"><img src="https://avatars.githubusercontent.com/zhaiiker?s=128" width="52" height="52" alt="@zhaiiker"/><br/><sub><b>@zhaiiker</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azhaiiker">2 个 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/cowcfj"><img src="https://avatars.githubusercontent.com/cowcfj?s=128" width="52" height="52" alt="@cowcfj"/><br/><sub><b>@cowcfj</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/97">1 个 Issue (#97)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/baichuan335"><img src="https://avatars.githubusercontent.com/baichuan335?s=128" width="52" height="52" alt="@baichuan335"/><br/><sub><b>@baichuan335</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/41">1 个 Issue (#41)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/fiyangtahvn"><img src="https://avatars.githubusercontent.com/fiyangtahvn?s=128" width="52" height="52" alt="@fiyangtahvn"/><br/><sub><b>@fiyangtahvn</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/28">1 个 Issue (#28)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/wuqianxing"><img src="https://avatars.githubusercontent.com/wuqianxing?s=128" width="52" height="52" alt="@wuqianxing"/><br/><sub><b>@wuqianxing</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/46">1 个 Issue (#46)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/vulcanford"><img src="https://avatars.githubusercontent.com/vulcanford?s=128" width="52" height="52" alt="@vulcanford"/><br/><sub><b>@vulcanford</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/45">1 个 Issue (#45)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/ctmgz123-commits"><img src="https://avatars.githubusercontent.com/ctmgz123-commits?s=128" width="52" height="52" alt="@ctmgz123-commits"/><br/><sub><b>@ctmgz123-commits</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/26">1 个 Issue (#26)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/xmsz-stu"><img src="https://avatars.githubusercontent.com/xmsz-stu?s=128" width="52" height="52" alt="@xmsz-stu"/><br/><sub><b>@xmsz-stu</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/5">1 个 Issue (#5)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/gzqjy"><img src="https://avatars.githubusercontent.com/gzqjy?s=128" width="52" height="52" alt="@gzqjy"/><br/><sub><b>@gzqjy</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/14">1 个 Issue (#14)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/mrfingerblack-eng"><img src="https://avatars.githubusercontent.com/mrfingerblack-eng?s=128" width="52" height="52" alt="@mrfingerblack-eng"/><br/><sub><b>@mrfingerblack-eng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/31">1 个 Issue (#31)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/1371030"><img src="https://avatars.githubusercontent.com/1371030?s=128" width="52" height="52" alt="@1371030"/><br/><sub><b>@1371030</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/8">1 个 Issue (#8)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/houko"><img src="https://avatars.githubusercontent.com/houko?s=128" width="52" height="52" alt="@houko"/><br/><sub><b>@houko</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/66">1 个 Issue (#66)</a></sub></td>
  </tr>
</table>
<!-- AUTO:CONTRIBUTORS:END -->

## 支持

觉得顺手，欢迎点个 Star。

- **主题广场与投稿**：浏览 [在线主题广场](https://yuzhiqiang1993.github.io/antigravity-themes/)，或去 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) 提 PR 发布你的日夜双模式主题和零 JS 像素精灵——合并后自动上架 Studio 广场并进入创作者榜。
- **问题反馈与建议**：直接提 [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues)，附上应用版本、系统版本、复现步骤和脱敏后的报错信息，切勿上传 Token、API Key 或私人对话。
- **问答与讨论**：日常技巧与交流见 [GitHub Discussions](https://github.com/yuzhiqiang1993/antigravity-studio/discussions)。
- **中文交流群**：QQ 群 `613214996`（日常答疑与发版通知）。

<a href="https://star-history.com/#yuzhiqiang1993/antigravity-studio&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date&theme=dark">
    <img alt="Star History" src="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date" width="640">
  </picture>
</a>

## 许可证与免责声明

- **许可证**：[MIT License](LICENSE)。
- **免责声明**：独立第三方工具，与 Google 或 Antigravity 官方无关联。请遵守各服务商的使用条款；多账号调度与独立出站代理无法绕过服务商的权限、配额与风控，不承诺防封号、持续可用或请求不中断。重要账号和数据请自行做好备份。
