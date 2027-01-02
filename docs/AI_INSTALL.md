# AI 助手安装与配置指南

本文件面向具备终端能力的 AI 助手（Antigravity、Claude Code、Codex、Cursor 等），用于安全、可验证地完成 **Antigravity Studio**（`https://github.com/yuzhiqiang1993/antigravity-studio`）的下载、安装与初始化引导。

## 安全红线

- 涉及 `sudo`、信任第三方 Homebrew Tap、解除隔离或放行安全提示前，**必须先征得用户同意**。
- **严禁**跳过 SHA-256 摘要校验，**严禁**全局关闭 macOS Gatekeeper（`spctl --master-disable`）或 Windows Defender 防护。
- 全程**不得**在对话中向用户索取 Google 账号密码、Refresh Token、API Key 或备份口令；凭据一律由用户在 Studio 图形界面或官方登录页完成。

## 执行步骤

1. **探测环境与旧实例**
   - 检查操作系统（macOS / Windows / Linux）与 CPU 架构（`arm64` / `x64`）。
   - 如果本机已运行旧版 Antigravity Studio，覆盖安装前先提醒用户从系统托盘退出旧版（托盘模式下关窗不会退出进程）。

2. **优先使用包管理器安装**
   - **macOS（Homebrew）**：若已安装 `brew`，优先运行：
     - 首次安装：`brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio`
     - 已通过 Homebrew 安装时升级：`brew upgrade --cask --no-quarantine antigravity-studio`
     - 如 `brew` 提示信任第三方 Tap，先征得用户同意。未安装 `brew` 或执行失败时转第 3 步。
   - **Windows（WinGet）**：若已安装 `winget` 且能检索到 `yuzhiqiang1993.AntigravityStudio`，优先运行：
     - `winget install --id yuzhiqiang1993.AntigravityStudio -e`（WinGet 自动校验包哈希）
     - 未收录或失败时转第 3 步。
   - **Linux（或上述回退）**：转第 3 步。

3. **官方 Release 直装回退（强制校验 SHA-256）**
   - 读取官方元数据 `https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest/download/latest.json`（无法访问时查 `https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest`），获取匹配系统和架构的安装包 URL 及官方 SHA-256（位于 `latest.json` 的 base64 manifest 或 Release 页面）。
   - 下载安装包并计算本地 SHA-256；**与官方摘要不一致时立即中止**。
   - 核验无误后按系统安装：
     - **macOS**：挂载 DMG 并复制到 `/Applications/Antigravity Studio.app`；经用户同意后仅对该应用清除隔离属性：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`。
     - **Windows**：运行 `.exe` 安装程序；如遇 SmartScreen 提示，核对哈希后点「更多信息 → 仍要运行」；如被 Defender 误隔离，仅将 `%LOCALAPPDATA%\Programs\Antigravity Studio` 加入排除项。
     - **Linux**：Debian/Ubuntu 安装 `.deb`（需 GTK 4.14+），其他发行版解压 `.tar.gz`。

4. **接通本机 AI 控制面（`studioctl` / `SKILL.md` / MCP）**
   - 启动 Studio，引导用户在欢迎页或侧栏「AI 助手与指南」点击「一键安装」（若已安装未开启则点「一键启用」），自动部署 `studioctl` 和托管 `SKILL.md`；如当前助手使用 MCP，引导从同页复制 MCP JSON 配置并重连。
   - 运行 `studioctl status --json`（如暂未进 `PATH`，用安装后的主程序执行 `ctl status --json`）确认控制面连通，并运行 `studioctl update changelog --json` 简述当前版本亮点。

5. **按需收尾引导**
   - 汇报安装结果与待配置项，询问用户想先做哪一步：
     - 接入 Antigravity 客户端（App / IDE / CLI / VS Code）
     - 为原生客户端添加第三方或本地模型（DeepSeek / Claude / Ollama 等 BYOK）
     - 浏览安装社区主题与互动像素精灵（[antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes)）
     - 配置本机账号密码本、独立浏览器或按需开启多账号池
