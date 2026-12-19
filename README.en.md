<div align="center">

<img src="img/icon.png" alt="Antigravity Studio" width="88">

# Antigravity Studio

Desktop multi-account scheduler and local model proxy for Antigravity. Purely local gateway, zero telemetry, no third-party relay server.

[简体中文](README.md) · **English**

[![Release](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![License](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](LICENSE)
[![QQ Group](https://img.shields.io/badge/QQ%20Group-613214996-12B7F5?style=flat-square)](#feedback--community)

[Features](#features) · [Download](#download) · [Usage](#usage) · [使用指南 / User Guide (ZH)](https://yuzhiqiang1993.github.io/antigravity-studio/) · [Screenshots](#screenshots) · [Build from Source](#tech-stack--building-from-source) · [FAQ](#faq) · [Changelog](CHANGELOG.md)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="img/zh/overview-dark.png">
    <img alt="Antigravity Studio Overview Preview" src="img/zh/overview.png" width="92%">
  </picture>
</p>

## Features

- **Covers all four clients**: Detects Antigravity App, Antigravity IDE, Antigravity CLI, and the VS Code extension automatically so you can switch local proxying on or restore direct access in one click. Desktop clients accept custom launch arguments and run a quick node/catalog check before launch.
- **Multi-account pool when you hit rate limits**: Manage your Google accounts in one place and track 5-hour and weekly quotas for both the Gemini and Claude pools. Pick from four scheduling strategies—Failover (primary first), Reset First (spend whichever resets sooner), Sticky Session (keep prompt cache warm), or Load Balancing. Threshold checks cover both 5h and weekly windows, each account can use its own HTTP/SOCKS5 proxy, and you get batch wake-up plus 18 handy Google links built in.
- **Bring your own API key (BYOK)**: Over 30 built-in presets covering OpenAI, Anthropic, Gemini, Vertex AI (drop in a service account JSON to use project credits), DeepSeek, OpenRouter, SiliconFlow, DashScope, Volcengine Ark, Kimi, Zhipu, plus local Ollama, LM Studio, and vLLM. Test latency, adapt model capabilities, and tune context compaction thresholds (controls when the client compacts prompts, without raising the model's real limit).
- **Live topology & Composer HUD**: See which client routed to which account, why it was picked, and what upstream model actually replied—plus a privacy toggle in the header for clean screenshots. Supported clients also get a compact bar above the chat input showing active account, remaining quota, speed, context usage, and one-click prompt polish.
- **Subagent routing to save main quota**: Research, browsing, and review subagents don't all need your top-tier model. Set a global fallback or override specific roles and exact agent types to use official defaults, follow the main session, or pin another model.
- **Cross-client sessions & AI titles**: Pull conversations from all four clients into one searchable list, filter by project, source, context usage, or cleanup rules, and expand parent-child subagent trees to compare cost. When default titles say nothing useful, click once to let a model you pick draft a few short options.
- **Local usage, logs, encrypted sync & AI control plane**: Break down input, cache read, output, and thinking tokens, cache hit rate, estimated spend, and model speed comparisons with custom pricing rules. Optional end-to-end encrypted backup sync supports local/iCloud folders, WebDAV, S3, and GitHub, alongside a loopback-authenticated `studioctl` CLI & MCP control surface. When a request acts up, inspect full payloads and routing decisions in Activity, or run Network Check to isolate DNS, direct TLS, or local gateway issues.
- **Light in the background, signed updates**: Tray menus on macOS, Windows, and Linux; turn on Lightweight Mode to free frontend memory on window close (and hide the macOS Dock icon) while routing keeps running. In-app updates verify both Ed25519 signatures and SHA-256 digests without falling back to unsigned binaries.

## Download

Grab the installer for your OS from [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) (replace `<version>` with the release tag).

| Platform | Installer | Notes |
| :--- | :--- | :--- |
| macOS (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | Open the DMG and drag into Applications |
| macOS (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | Open the DMG and drag into Applications |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | Standard installer; requires Microsoft Edge WebView2 Runtime |
| Linux (x64 / ARM64) | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | `.deb` for Debian/Ubuntu (e.g. `linux-x64.deb`), `.tar.gz` elsewhere |

**macOS First Launch**

Builds aren't notarized with a commercial Apple Developer certificate, so macOS will warn that the app is "damaged" or "cannot be opened" on first launch. Verify the SHA-256 digest shown beside the asset on GitHub Releases, move the app into Applications, then clear quarantine for this app only (don't turn off Gatekeeper globally):

```bash
sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
```

**Windows Security Warnings**

Because this is a free personal project without a paid code-signing certificate, Windows can flag it in two ways:

- **SmartScreen ("Windows protected your PC")**: Once the Release checksum matches, click **More info** → **Run anyway**.
- **Windows Defender quarantine**: Verify the SHA-256 hash in PowerShell first, then add `%LOCALAPPDATA%\Programs\Antigravity Studio` (and the dedicated folder holding the installer) under **Windows Security → Virus & threat protection → Manage settings → Exclusions**. Don't whitelist a generic ThreatID globally.

```powershell
Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
```

**Linux Installation & Tray**

Both `x64` and `arm64` ship as `.deb` and `.tar.gz`. The tray uses native desktop menus; on GNOME, make sure an AppIndicator / StatusNotifier extension is active so the tray icon shows up.

**Quit Before Upgrading**

Closing the window hides Studio to the tray rather than quitting it. Exit from the tray menu before installing an update over an older build, and back up local data if needed.

## Usage

> Looking for the full walkthrough on pool scheduling, BYOK setup, subagent routing, and troubleshooting? See the online [使用指南 / User Guide (ZH)](https://yuzhiqiang1993.github.io/antigravity-studio/) (or read [docs/README.md](docs/README.md) directly in the repo).

**Up and Running in 3 Steps**

1. **Add accounts or models**: Sign in or import Google accounts under **Accounts** and enable the pool if you want auto-switching; or pick a preset under **Models**, paste an API key, and enable the models you need.
2. **Connect your clients**: Toggle proxy routing for your clients in **Overview**. For Antigravity CLI, copy the launch command and run `agy-studio` in your terminal.
3. **Send a test message**: Pick a model in your client and confirm the route in **Overview** or **Activity**. Save open files before restarting a client if prompted.

**How It Works**

```text
Antigravity Clients (App / IDE / CLI / VS Code Extension)
                       │
                       ▼  Local requests to 127.0.0.1:8321 (loopback-only, configurable)
            Antigravity Studio Local Gateway
                       │
          ┌────────────┴────────────┐
          ▼                         ▼
  Official Model Calls        Custom Model Calls (BYOK)
          │                         │
          ▼                         ▼  Local protocol translation & streaming
 Account Pool Scheduling       OpenAI / Anthropic / Gemini /
 (Failover/Reset/Sticky/LB)    DeepSeek / Vertex AI / Ollama ...
          │
          ▼  Optional per-account HTTP / SOCKS5 proxy
    Google Official API
```

## Screenshots

> All accounts, sessions, and usage metrics shown in the screenshots are synthetic demo data.

<details>
<summary>Overview, Composer HUD, and system tray popover</summary>

![Client Composer HUD](img/zh/composer_hud.png)

<p align="center">
  <img src="img/zh/tray_popover.png" alt="System tray popover and Lightweight Mode" width="388">
</p>

</details>

<details>
<summary>Account quotas, pool settings, and client account switching</summary>

![Account quotas and scheduling](img/zh/account_quota.png)
![Account pool settings](img/zh/account_pool_relay.png)
![Switch client login account](img/zh/account_switch.png)

</details>

<details>
<summary>Model management, provider presets, and subagent routing</summary>

![Model management](img/zh/model_management.png)
![Provider presets](img/zh/provider_presets.png)
![Per-role subagent routing](img/zh/settings_subagent.png)

</details>

<details>
<summary>Cross-client sessions and AI title generation</summary>

![Cross-client session management](img/zh/session_management.png)
![AI title generation](img/zh/session_rename_ai.png)

</details>

<details>
<summary>Usage statistics, activity logs, network check, and settings</summary>

![Usage statistics](img/zh/usage_statistics.png)
![Activity logs](img/zh/activity_logs.png)
![Network check](img/zh/health_doctor.png)
![General settings](img/zh/settings_general.png)

</details>

## Tech Stack & Building from Source

Antigravity Studio runs as a single-process local desktop application:

- **Backend & Gateway**: Go `1.27.3` + pure-Go SQLite (`modernc.org/sqlite`), zero CGO required
- **Desktop Runtime**: MyGo `0.7.4`
- **Frontend UI**: React 19 + TypeScript + Tailwind CSS v4 + Zustand + Vite 8 (managed with Bun)

To reproduce CI builds, install **Go 1.27.3, Bun 1.3.14**, and **Node.js 22.13+ LTS** (building the Windows installer also requires NSIS `makensis`). From the repository root:

```bash
# Install root and frontend dependencies
bun install --frozen-lockfile
bun install --cwd frontend --frozen-lockfile

# Run desktop app in live-reload dev mode
bunx --no-install mygo dev

# Build installer for the current OS/arch (or pass -platform, e.g. darwin/arm64, windows/amd64)
bunx --no-install mygo build
```

With [Task](https://taskfile.dev/) installed, you can use `task setup`, `task dev`, and `task build`. To produce verified public-named installers on macOS or Linux, run `task release PLATFORM=darwin/arm64` (or `sh scripts/release-build.sh darwin/arm64` without Task; local builds do not require the update signing private key and never upload artifacts).

> MyGo 0.7.4 embeds packaging timestamps inside Linux `.deb` and `.tar.gz` archives, so rebuilding identical source can yield a different archive SHA-256; always verify downloaded binaries against the official release checksums.

Run development checks against isolated directories and synthetic fixtures. See [AGENTS.md](AGENTS.md) for package boundaries and development rules, and read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request.

## FAQ

<details>
<summary>What if port 8321 is already in use?</summary>

If `8321` is occupied, Studio automatically tries consecutive ports from `8322` through `8341` and binds the first free one (up to +20 ports for custom port settings as well, capped at `65535`).

- Copy the active listen address from **Overview** and reconnect any client still pointing at the old port (restart CLI sessions with the updated launch command).
- If the entire range is busy, pick another free port under **Settings → Network → Local Proxy Service** and click **Apply**.

</details>

<details>
<summary>How is pool scheduling different from switching a client's login account?</summary>

- **Pool scheduling**: Chooses which account handles each outgoing request without changing what the client is signed into. On rate limits or errors it tries another eligible account, though retries aren't guaranteed to avoid interruption.
- **Switching client login account**: Updates local client credentials and, if checked, restarts Antigravity App, the IDE, or the entire VS Code window (restart the CLI manually). Save your work first.

</details>

<details>
<summary>Why are models missing or requests failing after enabling the proxy?</summary>

Walk through these four checks in order:

1. Make sure the target model is enabled in **Models**.
2. Make sure the local proxy is running and the client is connected to the active port in **Overview**.
3. Check the account's actual model access, remaining quota, and provider connectivity test results.
4. Check **Network Check** and **Activity** logs for the concrete error, then save your work and restart the client completely if needed.

</details>

<details>
<summary>Where is my data stored, and what leaves my computer?</summary>

Credentials, settings, usage history, and logs stay on disk (session views also read existing local client session databases/files), with zero telemetry. **Local storage does not mean offline operation**:

| Feature | Outbound Destination & Payload |
| :--- | :--- |
| Sign-in, token refresh, quota & official catalog sync | Contacts Google endpoints using OAuth codes, refresh tokens, or access tokens (runs periodically in the background if auto-refresh is enabled). |
| Chat, AI titles & prompt optimization | Official requests go to Google; BYOK requests go to your configured provider (or local server). Triggering AI titles or prompt polish sends the relevant snippet/prompt to your selected model. |
| Sidebar region status, connectivity tests & network check | Anonymously queries Cloudflare (retaining only region code) and Google's terms page via your global outbound settings; diagnostics probe the target endpoints (AI diagnosis sends probe results to your chosen model). |
| Encrypted backup sync (optional) | Only when configured by you, reads/writes end-to-end encrypted ciphertext to your chosen local/iCloud folder, WebDAV, S3 bucket, or private GitHub repo. |
| Update check & download | Queries this project's GitHub Releases for version metadata, signed manifests, and platform installers without sending credentials or session data. |

Privacy Mode only masks values in the UI without erasing local files. Always redact emails, paths, tokens, and API keys before sharing screenshots or logs, and never upload exported account files.

</details>

## Feedback & Community

If this saves you time, a Star helps.

- **Security vulnerabilities**: Please report privately following [SECURITY.md](SECURITY.md) rather than posting details in public issues or group chats.
- **Bugs & ideas**: Open an issue on [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues) with your app version, OS version, repro steps, and redacted errors. Never post tokens, API keys, or private chats.
- **QQ Group**: `613214996` (setup help and release notes).

<a href="https://star-history.com/#yuzhiqiang1993/antigravity-studio&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date&theme=dark">
    <img alt="Star History" src="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date" width="640">
  </picture>
</a>

## License & Disclaimer

- **License**: Project source code is licensed under the [MIT License](LICENSE). Third-party dependencies and assets remain under their respective licenses, including [Inter Font (SIL OFL 1.1)](frontend/public/Inter%20Font%20License.txt) and [Lucide Icons (ISC / MIT)](frontend/public/lucide-react-LICENSE.txt). No third-party trademark rights are granted.
- **Disclaimer**: Independent third-party tool, unaffiliated with Google or Antigravity. Follow each provider's terms of service; account pooling and per-account proxies cannot bypass provider access rules, quotas, or risk controls, and carry no guarantee against bans or downtime. Back up important accounts and data.
