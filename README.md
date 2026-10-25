# Antigravity Studio

简体中文 · [架构与扩展](docs/架构与扩展.md)

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[平台状态：macOS / Windows、Linux 适配中](#平台支持边界与运行前提)
[![Latest Release](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?color=green)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![QQ 群: 613214996](https://img.shields.io/badge/QQ%E7%BE%A4-613214996-12B7F5.svg?logo=tencentqq&logoColor=white)](#交流与反馈)

Antigravity Studio 是为 Antigravity（包括 IDE 编辑器、桌面端、终端 CLI 和 VS Code 插件）做的一款多账号管理与大模型代理工具。

平时用 Antigravity 写代码，账号多了换号麻烦，高频调用又容易撞上 429 限流，想用 DeepSeek、Claude 或本地模型也接不进来。这个工具就是为了解决这些日常痛点写的：把多个 Google 账号放到一个池子里自动调度，快清零的额度优先消耗，主号限流了备用号自动顶上；也可以把第三方的 API Key 放进来直接调用。所有操作都在本地完成，不经过任何第三方服务器。

QQ 交流群：`613214996`（配置交流、答疑与新版本通知）

<p align="center">
  <img src="img/zh/overview.png" alt="Antigravity Studio 运行概览" width="100%" />
</p>

---

## 它能解决什么问题？

日常用 Antigravity 编码，经常会碰到这些麻烦：

1. **配额用不完浪费，用得急又被限流**：Google 的免费配额每 5 小时滚动、每周重置，到期没用完就清零作废。写代码正投入时，单个号动不动就 429 限流，手头闲置的小号又用不上；换号得在几个工具里来回退出重登，很打断思路。
2. **多窗口并发抢号，响应变慢**：同时开几个项目写代码，请求全挤在一个号上容易被卡并发。如果切号切得随意，还会破坏服务端的上下文缓存（Prompt Cache），导致每次对话都要重新算一遍长上下文，首字回复特别慢。
3. **想在 Antigravity 里用其他大模型**：官方自带的模型种类有限，手里现成的 Claude、DeepSeek（带完整思考过程）、GPT 或本地 Ollama 没法直接用。
4. **聊几轮关键代码就被总结掉了**：官方默认的上下文压缩阈值偏低，多轮长对话聊着聊着，前面的关键实现和逻辑就被总结缩水了。
5. **历史对话到处分散，标题看不出内容**：在 IDE、独立端和终端 CLI 之间穿插干活，会话各存各的；默认生成的标题千篇一律，根本不知道之前聊的是哪个需求。
6. **本地端口被别的程序占用**：本地默认的 8321 端口偶尔会被其他程序占用，导致代理起不来。

---

## 核心功能

### 1. 多个账号自动轮换与接力
把多个 Google 账号加到池子里，工具会在本地代理层根据你选的策略自动分流：

- **故障转移（默认推荐）**：平时就用你登录的主号。一旦主号额度不足（默认低于 5%）或者被官方 429 限流，自动切到周额度最早清零的备用号接力；主号额度恢复或解除限流后，再自动切回来。要是池子里所有号都没额度了，会直接停下并提醒你，不会硬着头皮拿坏号报错。
- **重置优先**：主号和备用号一起排队。哪个号的周额度最先到期清零，就优先用哪个号，尽量在刷新前把快过期的免费额度榨干。
- **粘性会话**：每个对话窗口固定绑定一个账号。只要这个对话还在继续，就一直用同一个号，这样能充分利用服务端的上下文缓存，大幅减少等待时间；窗口里的子任务（Subagent）也会继承同一个号。遇到限流或额度用完时，才会帮你换到新号。
- **负载均衡**：把高频请求平均分发给各个健康账号，避免单号压力过大被限流。
- **额度警戒线与独立出网**：支持自己设置换号阈值（比如“额度低于 5% 换号”）；每个账号还可以单独挂不同的 HTTP / SOCKS5 代理，防止多个账号用同一个出口 IP 引起关联风控。

![账号配额管理](img/zh/account_quota.png)
![账号池调度设置](img/zh/account_pool_relay.png)
![一键切换账号](img/zh/account_switch.png)

---

### 2. 自带 Key 接入任意模型（BYOK）
手里的第三方模型可以无缝接入 Antigravity：

- **内置 34+ 平台预设**：OpenAI、Anthropic、Gemini、DeepSeek、Ollama、OpenRouter、Magpie、硅基流动、阿里云百炼、Kimi、智谱等，填上 API Key 就能用。
- **支持思考链与工具调用**：完整解析 DeepSeek 的思考过程（Thinking 流式输出），支持传图和调用代码工具（Tools）。
- **自定义上下文长度**：支持把模型的上下文窗口调大（比如 512K 或 1M），推迟官方过早总结的时机，长对话也不用担心丢代码。
- **纯本地直连**：填完 Key 可以一键测试连接。请求直接从你的电脑发给对应的服务商，中间没有任何第三方中转。

![模型管理与上下文定制](img/zh/model_management.png)
![服务商预设矩阵](img/zh/provider_presets.png)

---

### 3. 一目了然的调度状态与大盘
不用猜当前请求走的是哪个号、为什么选它：

- **全景动态路由拓扑**：首页以动态连线与呼吸流光呈现“客户端 ➔ 本地网关中枢 ➔ 真实服务账号与模型”的全景拓扑图，主会话与子任务（Subagent）专属标识清晰区分，在途请求进度与耗时一目了然。
- **直观调度情报与真实模型透出**：调度栏直接展示当前调度的具体原因与真实模型（如“来自 Antigravity App 的会话 · 使用 Gemini 3.8 Flash (High) 模型 · 分配至 dem***@lab.test · 保持粘性会话”），上游实际响应模型（如 `gemini-3.8-flash-n`）、耗时、输出 Token 和缓存命中率一清二楚；支持随手折叠收起进贴边手柄，为大盘留出更多视野。
- **服务状态边框与智能体活跃度感知**：正在回复的卡片与节点会有流光提示并按模型区分色彩，智能体在调用工具、运行命令与截屏期间持续保持活跃点亮，任务完成精准平滑淡出。
- **端口占用有明确处置**：如果 8321 被其他软件占用，工具会提示端口冲突而不是静默换端口，避免既有代理被中断或编辑器配置被写乱；需要换端口时可在「设置」里改，改完首页会引导你把各个编辑器的配置同步过去。

---

### 4. 一键接管编辑器与安全切号
- **自动识别多种客户端**：自动检测本机的 Antigravity App、Antigravity IDE、VS Code 插件和终端命令行 CLI。
- **一键开关代理**：在界面上点一下就能给对应的客户端开启代理，命令行还提供了一键启动命令；不想用的时候随时点一下恢复官方直连，完全不改动官方安装文件。
- **安全切号防冲突**：切换登录账号时，工具会在后台做好安全加锁与文件备份，防止编辑器配置文件被写坏。

---

### 5. 跨端会话整理与 AI 智能起名
- **统一找回历史对话**：集中浏览 IDE、独立端、CLI 和 VS Code 里的所有历史对话，支持按项目、客户端筛选和搜索。
- **AI 读完全文帮忙起名**：默认标题看不懂时，点一下就能让 AI 读完整场对话，总结出一个意思精准的短标题，还支持挑几个备选。
- **保护隐私**：会话内容完全由对应的编辑器本地打开查看，工具本身只做索引和管理。

![跨端会话统一管理](img/zh/session_management.png)
![AI 对话深度阅读与自动起名](img/zh/session_rename_ai.png)

---

### 6. 本地用量统计与调用日志
- **算清用量与花费**：按天、按周统计 Token 消耗、调用次数，还能看普通输入、模型输出、思考过程 Token 分布，以及估算的花费。
- **真实耗时与速度**：基于本地时钟记录每一次请求的首字延迟、生成速度和等待耗时，还能一键复制 cURL 命令去终端复现。
- **数据全在本地**：所有日志保存在本地数据库，支持自己设保留天数，也能随时一键清空。

![用量统计大盘](img/zh/usage_statistics.png)
![调用日志明细](img/zh/activity_logs.png)

---

## 工作方式

```text
Antigravity 各种客户端 (IDE / 桌面端 / CLI / VS Code)
                     │
                     ▼ (本地请求发往代理端口)
              本地代理服务 (默认 8321，可在设置中修改)
                     │
         ┌───────────┴───────────┐
         ▼                       ▼
   官方模型请求 (Gemini / Claude)   第三方模型请求 (BYOK)
         │                       │
         ▼                       ▼ (本地协议转换 / 思维链解析)
  智能账号池调度                  DeepSeek / OpenAI / Claude / Ollama
  (故障转移 / 重置优先 / 粘性会话)
         │
         ▼ (每个号可走独立代理)
   Google 官方服务器
```

---

## 桌面端与 IDE 插件怎么选？

| 工具 | 适合做什么 |
| :--- | :--- |
| **Antigravity Studio（桌面端）** | **多账号管理、自动调度、第三方模型接入、本地代理中枢**<br>适合管理多个 Google 账号配额、设置出网代理、接入 DeepSeek/Claude 等第三方模型，以及统一管理各个客户端的代理。 |
| **[Antigravity IDE Cockpit（IDE 插件）](https://open-vsx.org/extension/yuzhiqiang/antigravity-ide-cockpit)** | **编辑器内无感切号与实时上下文查看**<br>装在 Antigravity IDE 里面，适合在写代码时随时切号和查看当前会话的 Token 消耗。 |

> 建议：日常用 **Studio 桌面端** 在后台管账号池和模型代理，编辑器里装一个 **Cockpit 插件** 看用量和微调，两者配合省心顺手。

👉 [在 Open VSX 查看 Cockpit 插件](https://open-vsx.org/extension/yuzhiqiang/antigravity-ide-cockpit) · [官网 agycockpit.com](https://agycockpit.com)

---

## 安装与下载

### 1. 下载安装包

到 [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) 查看发布说明与实际资产。该渠道包含历史 CMP 版本，不能仅凭文件名中的 Windows/Linux 或版本号判断为当前 Go + MyGo 版；以下是当前打包格式，不表示对应平台已发布或已完成验收。

| 系统平台 | 当前打包格式 | 状态 |
| :--- | :--- | :--- |
| **macOS (Apple Silicon / Intel)** | `.dmg` | 当前开发与回归基线；按发布说明选择架构 |
| **Windows (x64)** | MyGo `Antigravity Studio Setup <版本> amd64.exe` 安装器 | 适配中，首批桌面验收目标为 Windows 11 x64 |
| **Linux (x64)** | `.deb` / `.tar.gz` | 适配中，首批桌面验收目标为 Ubuntu 24.04 x64；手动安装 |

#### 平台支持边界与运行前提

- **当前 Windows/Linux 状态为“编译验证 + 适配中”，不是“原生验收已通过”。** 本轮改动已完成 Windows/Linux 的 amd64、arm64 交叉编译及测试代码编译；测试代码编译不代表在目标平台执行了测试。新增的 [原生平台 CI](.github/workflows/native-platform.yml) 尚未取得运行结果，不能用 workflow 文件存在代替测试通过。
- CI 目标为 Windows Server 2022 x64 和 Ubuntu 24.04 x64，仅运行已审查的隔离安全测试及 Go 编译；Windows Server 不替代 Windows 11 桌面验收。arm64 暂只保留编译验证边界；其他 Windows 版本、Linux 发行版、Snap/Flatpak、WSL 和远程宿主不在本轮完整兼容承诺内。
- **Windows：**桌面运行需要 Microsoft Edge WebView2 Runtime。托盘显示、关闭窗口后恢复、多屏/DPI、真实宿主接管和安装升级仍需交互桌面验证；启动 EXE 安装器不代表升级完成，也不承诺无交互原位替换。
- **Ubuntu 24.04：**桌面运行需要 GTK 3（`libgtk-3-0t64`）和 WebKitGTK 4.1（`libwebkit2gtk-4.1-0`）。宿主动态端口探测需要 `lsof`；浏览器/文件夹打开通常需要 `xdg-open`，通知需要 `notify-send`。缺少工具时相应能力不可用，不能视为宿主未运行或操作成功。
- **Linux 托盘：**MyGo 使用 Ayatana AppIndicator（`libayatana-appindicator3.so.1`，兼容 `libappindicator3.so.1`），还需要桌面环境实际提供托盘支持；GNOME 可能需要相应扩展。无托盘时的关闭/恢复行为、GNOME Wayland，以及补充的 X11/KDE 场景均待实机验收。应用不自动安装这些系统依赖。
- **CMP → Go 单向迁移：**CMP 已退役，不支持切回或与 Go 共用数据并行运行。Go 保留历史收据读取，新增恢复信息直接写入现有收据，不为旧 CMP 增加双向兼容层。迁移前先退出 CMP，并备份应用数据；旧收据缺少恢复证据时保留记录并提示处理，不盲目覆盖宿主配置。迁移后不要再让旧 CMP 访问该数据目录，旧版可能删除不认识的收据。旧插件与 Go 并行切号的安全性也不能由 Go 自身测试推导。
- **Linux 切号与更新：**本轮不接入 Secret Service/Keyring；依赖系统凭据后端的切号受限，必须在写入前拒绝，不能将文件/数据库配置成功当作系统凭据切换成功。更新采用受信下载、定位文件和手动安装，不提供通用自更新替换器，也不把运行 AppImage 当作安装成功。缺少可信签名元数据时保留手动发布页入口，不自动关闭验签。

> **macOS 打开提示“已损坏”或“无法打开”？**
> 这是系统拦截了未签名的开源软件。打开系统自带的「终端」，复制执行这条命令即可：
> ```bash
> sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
> ```

---

### 2. 上手步骤

1. **添加账号或模型**：
   - 官方模型：在「账号」页登录或导入多个 Google 账号，打开调度开关，选好策略（推荐用“故障转移”）；
   - 第三方模型：在「模型」页点「添加服务商」，选好平台填入 API Key，勾选想用的模型。
2. **开启代理接管**：在「概览」页找到你的编辑器（比如 Antigravity IDE），把开关拨到开启；用终端 CLI 的话，复制命令启动即可。
3. **正常写代码**：打开编辑器，在模型列表里就能看到新加的模型了。调用官方模型时，后台会自动挑最合适的账号提供服务。

---

### 3. 从源码构建

环境要求：Go **1.27.1**、Bun 1.3+。桌面运行时使用 MyGo，不需要 JDK、Gradle 或 CGO；这不代表桌面运行无需 WebView2 / GTK / WebKit 等系统运行库。

```bash
# 安装根目录和前端依赖
bun install
bun install --cwd frontend

# MyGo 桌面开发与热重载
bunx mygo dev

# 校验前端纯逻辑及 Go/TypeScript RPC 绑定
bun run --cwd frontend verify
bun run --cwd frontend check:bindings

# 构建当前平台安装包；也可用 -platform 指定目标
bunx mygo build
bunx mygo build -platform darwin/universal
```

`go build ./...` 只验证 Go 编译，不构建前端、验证桌面运行或生成可发布安装包；交叉编译同样不能替代目标平台测试。Windows/Linux 的关键安全测试白名单及临时工作目录、HOME/USERPROFILE/XDG 隔离配置见 [原生平台 CI](.github/workflows/native-platform.yml)，不要在真实账号环境直接执行未审查的全量宿主测试。

混淆发布仅支持 **macOS/Linux POSIX 构建宿主**；不支持在原生 Windows 上运行当前 garble 编译器代理。对外发布请用 `task release PLATFORM=darwin/arm64`（或直接跑 `scripts/release-build.sh darwin/arm64`），目标平台仍须满足各自打包工具与验收门槛；Windows 安装器需要 NSIS，缺少真实 Setup 产物不能将裸 EXE 或构建退出码视为安装包成功。
它会在 MyGo 打包流程里用 garble `-literals` 混淆 Go 代码，并对前端自研 JS chunk 做标识符混淆和 Base64 字符串数组编码。
Go 的导出方法、反射或协议需要的名称仍可能保留；前端也保留属性名、模块导入及导出契约，混淆是增加分析成本，不是加密保密。
React、GSAP 等 `vendor-*` chunk 跳过混淆，不启用控制流平坦化、反调试或属性重命名。
普通 `bunx mygo build` 仍然是不混淆的快速本地构建，`task dev` / `build:dev` 不受影响。

单独构建混淆前端可运行 `STUDIO_OBFUSCATE=1 bun run --cwd frontend build`。
混淆在打包器计算最终文件哈希前执行，MyGo 嵌入的就是混淆后的 `frontend/dist`，不额外保留明文副本或 source map。

garble 需要重建 Go 链接器，因此发布构建的 GOROOT 不能在 `GOMODCACHE` 内。
优先用 `STUDIO_GO_ROOT` 指定，其次自动使用 `.mygo/tools/goroot`（可用 `go install golang.org/dl/go<版本>@latest` 后下载到该目录）。

可选安装 [Task](https://taskfile.dev/) 后，使用 `task dev`、`task test`、`task vet` 和 `task build PLATFORM=windows/amd64`。模块职责、启动关闭顺序和扩展协议见 [架构与扩展](docs/架构与扩展.md)。

---

## 常见问题

**Q: 自动换号会影响我正在写的代码吗？**
- 不会。如果用「粘性会话」，当前对话会一直锁定同一个账号，保住上下文缓存；如果用「故障转移」，主号正常时不会切号，只有主号额度不足或被限流时才由备用号接上。要是池子里所有号都没额度了，会直接停下提醒，不会拿坏号硬跑。

**Q: “重置优先”为什么能防浪费？**
- Google 的配额到期没用完就作废了。“重置优先”会看着每个号的倒计时，哪个号最早清零就先用哪个，帮你在额度刷新前多用一点。

**Q: 换号阈值是什么意思？**
- 就是“额度低于多少时换号”（默认 5%）。当某个号 5 小时内的剩余额度掉到 5% 以下时，系统就认为它不够用了，自动找合格的号顶上。

**Q: 每个账号可以挂不同的代理吗？**
- 可以。在账号卡片上可以给每个号单配 HTTP 或 SOCKS5 代理。连带着刷新 Token、查配额和发请求都走各自的代理通道，避免多个号挤在同一个出口 IP 上。

**Q: 默认的 8321 端口被其他软件占了怎么办？**
- 工具会明确提示端口被占用，不会偷偷换端口把既有代理搅乱。你可以到「设置」里换一个空闲端口（比如 8322），首页会引导你把各个编辑器的配置同步过去。

**Q: 开启代理后，编辑器里没看到新模型？**
- 先看「模型」页里有没有勾选这个模型；
- 看「概览」页里代理是不是绿色的运行中，编辑器卡片是不是显示“已接入”；
- 把编辑器彻底退掉重启一次，让它重新读一下配置。

**Q: 关掉代理或还原直连，我的配置会丢吗？**
- 不会。关掉代理只是把编辑器的网络指回官方，保存的账号、Key、模型和用量数据都在你的电脑里。

**Q: 我的 Key、账号和代码安全吗？**
- 安全。Antigravity Studio 是完全开源的本地软件，没有后门也没有云端中转服务器。所有凭据只存放在你本地，请求直接从本机发给 Google 或你配置的模型服务商。

---

## 交流与反馈

- **QQ 交流群**：`613214996`（日常答疑、配置交流与版本更新）
- **问题反馈**：欢迎到 [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues) 提建议或报 Bug

---

## 开源协议与免责声明

- **开源协议**：本项目基于 [MIT License](LICENSE) 开源。
- **免责声明**：
  - 本项目是第三方独立开源工具，与 Google 或 Antigravity 官方无任何关联，请在各服务商允许的规则内合理使用。
  - 官方的风控和配额策略随时可能调整，因使用本工具导致的限流、标记或账号异常需自行承担。如果你担心对个人或工作账号产生影响，请谨慎使用。
