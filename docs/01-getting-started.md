[按需求速查](README.md) · [下一篇：接入四个客户端与中枢看板 →](02-overview-and-hosts.md)

# 它能帮你干什么 & 3 分钟上手

如果你平时在用 Antigravity（App、IDE、VS Code 插件或 CLI），但总觉得账号杂事太多、额度不透明、模型受限或者报错没处查，Antigravity Studio 就是把这些事全收拢在一台本机工具里的。

先别管“网关”“代理”“BYOK”这些名词，直接看它平时能帮你解决哪五件事：

1. **当账号密码本用，还能一号配一个独立浏览器**：在「账号管理」里统一存邮箱、登录密码、2FA 动态验证码、辅助邮箱、冷静期、备注和备选代理；每个号可以绑一个隔离的浏览器环境和专属代理，平时登录、过验证、去申诉一键拉起对应窗口，不怕串号。
2. **把其他模型接进原生 Antigravity，切模型不丢上下文**：不管你手里有 DeepSeek、Claude、GPT、Vertex 赠金，还是电脑本地跑着 Ollama / LM Studio，都能直接接进原生 Antigravity 的模型下拉列表里用。官方额度紧了，原地换个模型接着聊，聊天上下文和原生工具能力全都在，不用换客户端重来。
3. **管多个账号的额度，需要时自动切号（完全可选）**：手里只有一个号也能安心用，直接把调度关掉就行；号多的时候，一个面板看清所有号的 Gemini 和 Claude 剩余额度，撞限流或见底时自动切下一个号，干活不断档。
4. **看调用日志、算用量账单、管聊天记录**：四个端的聊天记录收在一张表里搜、清理、跨端接力或让 AI 起标题；每天烧了多少 Token、大概花多少钱、哪次请求为什么慢了或报错了，全都能在本机查清楚。
5. **不想自己研究配置，直接丢给 AI 帮你搞定**：不用自己查端口、看进程、翻文档，复制一段话发给电脑里的 AI 助手（Antigravity、Claude Code、Codex、Cursor 等），装软件、接客户端、配代理和查报错都能让 AI 带着你弄好。

账号、密码本、配置和日志全留在你自己的电脑上，没有中转服务器。它只监听本机回环地址 `127.0.0.1`，浏览器和其他软件的日常流量不会经过这里。

## 让 AI 帮你接入

不想自己动手点菜单，直接丢给 AI 最省事。分两种情况：

### 情况一：电脑里还没装 Studio

把下面这段话直接发给本机任意能执行命令的 AI 助手（Antigravity、Claude Code、Codex、Cursor 都可以），它会自己看你的系统和芯片架构，优先走 Homebrew / WinGet（或核对官方 SHA-256 直装），帮你装好并接通：

```text
请帮我从零下载、安装并配置本机的 Antigravity Studio（仓库：https://github.com/yuzhiqiang1993/antigravity-studio），每一步用大白话告诉我你在做什么：
1. 检查我的系统和 CPU 架构，如有旧版正在运行先提醒我从托盘退出；
2. 优先用包管理器安装（macOS 有 `brew` 时用 `brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio`；Windows 有 `winget` 且源已收录时用 `winget install --id yuzhiqiang1993.AntigravityStudio -e`）；否则从官方最新 Release 读取对应安装包并核对 SHA-256 后安装（涉及 sudo、信任 Tap 或系统弹窗先问我，不全局关闭安全防护）；
3. 引导我在 Studio 侧栏「AI 助手与指南」点「一键安装」（如已安装但未开启则点「一键启用」），确认 `studioctl status --json` 通了之后，问我接下来想先接客户端、配账号密码本/浏览器，还是接第三方模型。
全程不要在聊天里向我要账号密码、Token 或 API Key。
```

### 情况二：已经装好 Studio 了

全新安装第一次打开 Studio 时，会自动弹出欢迎指南；平时也可以随时点左侧栏底部的「**AI 助手与指南**」：

1. 点一下「**一键安装**」（若之前已装但未开启会显示「一键启用」，过期或缺失时显示「一键修复」），自动装好 `studioctl` 命令行工具和本机 AI 助手的技能指南 `SKILL.md`（覆盖 Antigravity / Gemini、`~/.agents`、Claude Code、Codex、Cursor 五个目录，支持按需勾选；如果只走 MCP，点状态胶囊展开也能直接复制 MCP JSON 配置）。
2. 复制页面里的通用提示词发给你的 AI 助手（顶部下拉还能按场景切 22 套专用提示词，比如接客户端、查报错、配代理、看新版更新等），或者直接开口说你想干什么：
   - “只帮我接入 Antigravity App，需要重启时先等我保存工作。”
   - “我不想开多账号调度，只想把 DeepSeek 接进原生客户端里用，教我怎么加。”
   - “这个号明明还有额度，怎么用不了 Claude？先帮我查原因，别切号。”
   - “帮我看看本机装了哪些浏览器和代理，给这几个号出一个隔离绑定方案。”
   - “把输入框里那个小精灵游慢一点，顺便看看怎么关掉下一句预测。”

后续升级 Studio 时，过期的托管 `studioctl` 和 `SKILL.md` 会自动静默更新，但你手动改过或自己放的文件绝不会被覆盖。另外 `studioctl` 支持自动在后台拉起 Studio，平时不用先手动点开主窗口也能直接让 AI 干活。

用 `studioctl system install-status --json` 可以检查命令行和各助手指南是否已安装、是否过期。Windows 安装包附带独立的 `studioctl.exe`。如果旧版 MCP 配置收不到输出，从「AI 助手与指南」重新复制配置并重连，让助手直接启动这个控制台程序。

> 账号登录在官方页面完成；密码、2FA 密钥和 API Key 直接在 Studio 界面里填，别粘贴到聊天框里。

## 自己下载安装

**macOS（Homebrew 一行安装）**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

**Windows（WinGet 一行安装）**

```powershell
winget install --id yuzhiqiang1993.AntigravityStudio -e
```

如果你习惯手动下载，去 [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) 下对应系统的包（把 `<version>` 换成实际版本号）：

| 平台 | 安装包 | 怎么装 |
| :--- | :--- | :--- |
| macOS（Apple 芯片） | `Antigravity-Studio-<version>-macos-arm64.dmg` | 打开 DMG，拖进「应用程序」 |
| macOS（Intel 芯片） | `Antigravity-Studio-<version>-macos-x64.dmg` | 同上 |
| Windows（x64） | `Antigravity-Studio-<version>-windows-x64.exe` | 双击安装，原生版无需 WebView2 |
| Linux（x64 / ARM64） | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Debian / Ubuntu 用 `.deb`，其他发行版解压 `.tar.gz` |

Mac 需要 macOS 13 或更高版本；M 系列芯片优先选 `arm64` 原生包，省电也更流畅。Linux 原生版需要 GTK 4.14+（Ubuntu 24.04 / Debian 13 软件源自带），用 GNOME 桌面记得装 AppIndicator 扩展才能看到系统托盘图标。

### 第一次打开被系统拦了怎么办

个人开源免费工具没买苹果公证和 Windows 商业签名，第一次打开被拦很常见。放行前先核对一下 Release 页上的 SHA-256，确认文件没下坏：

**macOS**（双击提示“已损坏”或“无法打开”是 Gatekeeper 给下载文件加了隔离标记）：

```bash
shasum -a 256 Antigravity-Studio-<version>-macos-arm64.dmg
sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
```

只给这一个应用去隔离就行，千万别跑 `spctl --master-disable` 把整台机器的安全拦截关了。

**Windows**：

```powershell
Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
```

SmartScreen 蓝框点「更多信息」→「仍要运行」。被 Defender 误报隔离的话，把安装目录 `%LOCALAPPDATA%\Programs\Antigravity Studio` 加进排除项就行，不要按威胁类型全局放行。

### 手动覆盖升级前先退出旧版

系统托盘可用时，点主窗口关闭按钮只是退到后台，网关还在跑。手动重装或覆盖安装包之前，先在托盘右键菜单点「退出 Antigravity Studio」（或托盘面板底部点「退出」）彻底关掉旧版；顺手备一份配置目录和日志库更稳妥（路径见[数据和日志](10-settings-tray-and-faq.md#数据和日志)）。

如果是通过应用内检查更新升级，Studio 会自动校验 Ed25519 签名和 SHA-256，发现还有对话正在输出时会先问你要不要等它回完，不用操心这些。

## 手动跑通只要三步

1. **按你的实际需求准备一项**：
   - **就用当前登录号**：不用加别的号，去「账号额度」把账号池调度关掉就行。
   - **想把其他模型接进原生用**：去「模型服务」点「添加服务商」，挑一个预设（比如 DeepSeek、OpenRouter、Ollama），填好 API Key 并把要用的模型右上角开关打开。
   - **想多个号自动轮换**：去「账号额度」登录或导入至少两个可用账号，再打开账号池调度。
2. **把客户端接进来**：去「调度中枢」找到你在用的客户端（App / IDE / VS Code / CLI），点「接入」。如果卡片显示橙色「待重启生效」，先保存代码，再点卡片上的「重启生效」；用 CLI 的话，接入后在终端运行 `agy-studio`。
3. **发一句测试消息确认**：切回客户端发条短消息，收到回复后回 Studio 的「调用日志」看一眼时间、模型和账号对不对。如果报错，点开那条记录看报错来源，或者直接点里面的「帮我查这次」丢给 AI。

## 三个新人最容易搞混的概念

花 30 秒分清这三对词，后面看界面基本不会晕：

### 1. 本地端口（8321） vs 出站代理

- **本地端口（默认 `127.0.0.1:8321`）**：是你电脑上的 Antigravity 客户端连向 Studio 的门牌号。配错了，请求根本进不了 Studio。
- **出站代理**：是 Studio 帮你的请求连向 Google 或第三方模型时走的网络通道（比如本机 Clash / Mihomo 代理，也能给单个账号配专属代理）。配错了，请求进了 Studio 却发不出去，常见表现是超时、断流或地区不支持。

```text
Antigravity 客户端 (App / IDE / CLI / VS Code)
        │
        ▼  走本机端口 127.0.0.1:8321
  Antigravity Studio ──记录──► 本地用量统计 & 调用日志
        │
        ├── 官方模型 ──► 按需选号（或直用当前号）──► 出站代理 ──► Google
        │
        └── 第三方 / 本地模型 ──► 本地转协议 ──► 出站代理 ──► 对应服务商或本机 Ollama
```

### 2. 自动调度切号 vs 手动切换登录账号

- **自动调度（账号池）**：只决定“这一条消息拿哪个号的凭据发出去”，**不动客户端里当前登录的账号，也不用重启**。随时可以在账号页关掉。
- **手动切换登录账号**：直接改写客户端本机保存的登录状态；就算以后不开 Studio，客户端也会保持登在这个新号上。

### 3. 官方模型 vs 自定义第三方 / 本地模型（BYOK）

- **官方模型**：走 Google 官方通道，消耗账号的 Gemini / Claude 5 小时和周额度。
- **自定义模型（界面和配置里常简称 BYOK）**：走你自己填的第三方服务商（DeepSeek、OpenAI、Anthropic、OpenRouter、Vertex 等）或本机模型（Ollama / LM Studio / vLLM），**不扣 Google 账号额度，也不走账号池选号**，直接出现在原生 Antigravity 的模型下拉框里和官方模型混着用。

## 第一次没跑通？先查这张表

| 遇到的情况 | 先看哪里 | 最常见原因 |
| :--- | :--- | :--- |
| 模型列表里看不到刚加的第三方模型 | 模型服务页 | 模型卡片右上角的启用开关没打开，或者客户端接入后还没重启 |
| 明明接入了，Antigravity App 却一直走自己的 Gemini Key | 调度中枢卡片 / 启动预检 | App 本机凭据里以前存过 Gemini API Key，按提示点「清除本地 Key」再重启（Linux 需去宿主手动清除） |
| 发了消息，中枢和日志里一条记录都没有 | 调度中枢卡片 | 卡片还是「官方直连」（没接入），或停在橙色「待重启生效」（老进程没重开） |
| 顶栏模型胶囊变橙色，或连不上官方 | 侧栏左下角网络状态 | 出口节点地区不支持或代理不通，点开跑「网络体检」或「筛可用节点」 |
| 报 429 或额度耗尽 | 账号额度页 | 单号确实用光了，或者账号池没开 / 阈值设太高把可用号全挡住了 |
| 终端提示找不到 `agy-studio` | 终端 `PATH` | macOS / Linux 脚本在 `~/.local/bin`，Windows 在 `%LOCALAPPDATA%\agy\bin`，把对应目录加进 `PATH` 即可 |

---

[按需求速查](README.md) · [下一篇：接入四个客户端与中枢看板 →](02-overview-and-hosts.md)
