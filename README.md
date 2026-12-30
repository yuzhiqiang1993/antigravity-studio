<div align="center">

<img src="img/icon.png" alt="Antigravity Studio" width="88">

# Antigravity Studio

A local desktop companion for Antigravity: manage account credentials & isolated browsers, plug external or local models into native Antigravity without losing context, track usage and logs, add optional multi-account switching—or just hand setup off to your AI assistant. Runs locally with no relay server.

**English** · [简体中文](readme/README.zh-CN.md) · [繁體中文](readme/README.zh-TW.md) · [日本語](readme/README.ja.md) · [한국어](readme/README.ko.md)<br>
[Español](readme/README.es.md) · [Português (Brasil)](readme/README.pt-BR.md) · [Bahasa Indonesia](readme/README.id.md) · [Tiếng Việt](readme/README.vi.md) · [Русский](readme/README.ru.md)

[![Release](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![License](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](LICENSE)
[![QQ Group](https://img.shields.io/badge/QQ%20Group-613214996-12B7F5?style=flat-square)](#support)

[AI Quick Setup](#ai-setup) · [Demo Video](#demo-video) · [Features](#features) · [Themes](https://yuzhiqiang1993.github.io/antigravity-themes/) · [Download](#download) · [Usage](#usage) · [使用指南 / User Guide (ZH)](https://yuzhiqiang1993.github.io/antigravity-studio/) · [Screenshots](#screenshots) · [FAQ](#faq) · [Changelog](CHANGELOG.md)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="img/zh/overview-dark.png">
    <img alt="Antigravity Studio Overview Preview" src="img/zh/overview.png" width="92%">
  </picture>
</p>

<a name="ai-setup"></a>

## New to Installing? Copy This Prompt and Send It to Your AI

Paste the prompt below into any AI coding assistant with terminal or desktop access (Antigravity, Claude Code, Codex, Cursor, etc.). It will detect your OS and CPU architecture, download and verify the latest Antigravity Studio installer, set up the AI control module (`studioctl`, `SKILL.md` / MCP), and walk you through the next steps:

```text
Please help me download, install, and set up Antigravity Studio on this machine from scratch (repo: https://github.com/yuzhiqiang1993/antigravity-studio). Explain each step in plain language so I don't have to hunt through GitHub Releases myself:

1. Detect my OS and CPU architecture (macOS Apple Silicon/Intel, Windows x64, Linux x64/ARM64). Read the official latest metadata at https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest/download/latest.json (or fall back to https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) to find the matching official installer URL and SHA-256 digest (in the base64 manifest inside latest.json or on the Release page).
2. If an older version is already running, remind me to quit it from the tray first. Download the installer and verify its local SHA-256 against the official digest—abort immediately on mismatch and never skip verification.
3. Install and launch Antigravity Studio for my OS (ask for my approval before running sudo or changing security prompts):
   - macOS: mount the DMG and copy `Antigravity Studio.app` to `/Applications`, then after checksum verification and my approval clear quarantine for this app only with `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"` (never disable Gatekeeper globally);
   - Windows: run the `.exe` installer, and if SmartScreen or Defender flags it, guide me to verify SHA-256 and allow it safely;
   - Linux: install the `.deb` on Debian/Ubuntu, or extract the `.tar.gz` cleanly on other distros.
4. Install and connect Studio's AI control module resources:
   - Guide me to click "One-Click Install" (or "Enable" if already installed) on Studio's welcome guide—or in the sidebar under "AI Setup & Guide"—to install `studioctl` and the `SKILL.md` guide for detected local assistants (Antigravity / ~/.agents / Claude Code / Codex / Cursor); if you use MCP, tell me how to copy the MCP JSON from the same screen and wire it up;
   - Once ready, run `studioctl status --json` (or `<installed-app-binary> ctl status --json` if `studioctl` is not on PATH yet) to confirm the local control plane works, and run `studioctl update changelog --json` to briefly share the highlights of the installed version.
5. Finally, summarize what is still unconfigured and ask what I want to do next (connect my Antigravity clients, set up the local Account Vault & isolated per-account browsers, add external or local models such as DeepSeek / Claude / Ollama to native Antigravity, optionally turn on multi-account switching, or browse community themes & Composer Sprites) and guide me through it. Never ask for passwords, tokens, API keys, or backup passphrases in chat. Once everything is working smoothly, feel free to share links to the main repo and the community themes repo https://github.com/yuzhiqiang1993/antigravity-themes so I can bookmark or star them.
```

## Demo Video

https://github.com/user-attachments/assets/56421265-6e84-4f2f-b978-e81ce126fbb6

> Walkthrough (`02:18` · Chinese narration): 4-client integration, multi-account failover, per-account proxy & Google quick links, BYOK DeepSeek / Ollama, Composer HUD, cross-client sessions, and local usage.

## Features

- **Hand setup and troubleshooting off to AI**: Don't want to touch ports, proxies, or settings yourself? Install the built-in `studioctl` CLI and `SKILL.md` guide (or MCP) in one click, then let Antigravity, Claude Code, Codex, or Cursor inspect status, connect clients, configure browsers, and diagnose failed requests for you.
- **Local Account Vault & isolated per-account browsers**: Store login passwords, live 2FA codes, recovery contacts, cooldown reminders, notes, and fallback proxies locally. Bind each account to its own isolated browser profile, proxy, region, and fingerprint so logins, verifications, and appeals open in the right browser without cross-account mix-ups.
- **Plug other models into native Antigravity—without losing context**: Add OpenAI, Anthropic, Gemini, Vertex AI (drop in or paste a service account JSON for project credits), DeepSeek, OpenRouter, SiliconFlow, DashScope, Volcengine Ark, Kimi, Zhipu, or local Ollama, LM Studio, and vLLM (34 built-in provider presets + Custom). They show up right in native Antigravity's model picker so you can switch models mid-conversation with your full context intact, plus test Fast tiers and tune compaction thresholds.
- **Multi-account quota tracking & optional auto-switching**: Have only one account? Leave pool scheduling off and use everything else normally. With multiple accounts, see Gemini and Claude 5-hour and weekly quotas in one place and optionally auto-switch on rate limits or low quota with Failover, Reset First, Sticky Session, or Load Balancing, per-account proxies, batch wake-up, and 18 built-in Google quick links.
- **Covers all four clients**: Detects Antigravity App, Antigravity IDE, Antigravity CLI, and the VS Code extension automatically, with one-click connect/disconnect, pre-launch catalog checks, proxy pass-through, and local Gemini API Key conflict cleanup for Antigravity App.
- **Live hub, Composer HUD, next-prompt prediction & host experiments**: Watch live routes in Gateway Hub (with Privacy Mode for clean screenshots), and attach a lightweight bar above the chat input showing active account, quota, speed, context breakdown, one-click prompt polish, next-prompt prediction (App), and a chat file quick menu. Also toggle curated Antigravity App experiment flags like native i18n, cross-chat memory, and Computer Use.
- **Host theme store & interactive Composer Sprites**: Browse dual-mode themes from [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) with one-click install, photo-to-theme workshop, auto contrast/width sync, `.agtheme` export, and interactive pixel sprites that react to thinking, tool calls, subagents, and output speed ([live showcase](https://yuzhiqiang1993.github.io/antigravity-themes/) · [submit via PR](https://github.com/yuzhiqiang1993/antigravity-themes/blob/main/CONTRIBUTING.en.md)).
- **Subagent & PolicyGuardian routing**: Offload background research, review, and tool safety checks (PolicyGuardian) to cheaper or local models by global fallback, role, or exact agent type, with automatic fallback to official models when needed.
- **Cross-client sessions, handoff, usage & logs**: Search, clean up, inspect messages, hand off between desktop clients and CLI, import `.code-workspace`, or draft AI titles across all four clients. Track token breakdowns, estimated spend, plan quota value estimates, model speeds, and full routing decisions—with one-click "Ask AI" failure inspection.
- **Cross-device backup & optional E2EE sync**: Sync Google accounts, Account Vault, full isolated browser settings, and BYOK routing policies across machines via a local sync folder (iCloud / OneDrive / Syncthing), GitHub or Gitee private repositories, S3-compatible storage (R2 / OSS / COS / MinIO), WebDAV, or offline `.agysync` archives—with optional Argon2id + XChaCha20-Poly1305 encryption, opt-out switches for secrets, and automatic pre-merge rollback copies.
- **Native Go desktop app, global shortcuts & 10 languages**: Built on MyGo native UI with low idle CPU/memory, Lightweight Mode in the system tray, customizable sidebar, global hotkeys for main window and tray panel, signed Ed25519 + SHA-256 updates, and 10 UI languages (English, Simplified/Traditional Chinese, Japanese, Korean, Spanish, Brazilian Portuguese, Indonesian, Vietnamese, and Russian).

## Download

Grab the installer for your OS from [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) (replace `<version>` with the release tag).

| Platform | Installer | Notes |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | Open the DMG and drag into Applications |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | Open the DMG and drag into Applications |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | Standard installer. The native app runs without WebView2. |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | `.deb` for Debian/Ubuntu (e.g. `linux-x64.deb`), `.tar.gz` elsewhere |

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

If the system tray is available, Studio keeps running when you close the main window. Before a manual update, quit from the tray menu and back up important data. If Studio cannot create a tray icon, closing the main window quits the app.

## Usage

> Looking for the full walkthrough on pool scheduling, BYOK setup, subagent routing, and troubleshooting? See the online [使用指南 / User Guide (ZH)](https://yuzhiqiang1993.github.io/antigravity-studio/) (or read [docs/README.md](docs/README.md) directly in the repo).

**Up and Running in 3 Steps**

1. **Add accounts or models**: Sign in or import Google accounts under **Accounts** and enable the pool if you want auto-switching; or pick a preset under **Models**, paste an API key, and enable the models you need.
2. **Connect your clients**: Toggle proxy routing for your clients in **Gateway Hub**. For Antigravity CLI, copy the launch command and run `agy-studio` in your terminal.
3. **Send a test message**: Pick a model in your client and confirm the route in **Gateway Hub** or **Activity Log**. Save open files before restarting a client if prompted.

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

## FAQ

<details>
<summary>What if port 8321 is already in use?</summary>

Studio won't silently hop ports in the background and break existing client configs. Pick a free port under **Settings → Network**, then follow the prompt to sync it to your clients—anything still pointed at the old port won't connect.

</details>

<details>
<summary>How is pool scheduling different from switching a client's login account?</summary>

- **Pool scheduling**: Chooses which account handles each outgoing request without changing what the client is signed into. On rate limits or errors it tries another eligible account, though retries aren't guaranteed to avoid interruption.
- **Switching client login account**: Updates local client credentials (hot-switch by default without restarting; optionally check running Antigravity App, IDE, or the entire VS Code window to restart if needed, and restart the CLI manually). Save your work before restarting.

</details>

<details>
<summary>Why are models missing or requests failing after enabling the proxy?</summary>

Walk through these four checks in order:

1. Make sure the target model is enabled in **Models**.
2. Make sure the local proxy is running and the client is connected to the active port in **Gateway Hub**.
3. Check the account's actual model access, remaining quota, and provider connectivity test results.
4. Check **Network Check** and **Activity Log** for the concrete error, then save your work and restart the client completely if needed.

</details>

<details>
<summary>Where is my data stored, and what leaves my computer?</summary>

Credentials, settings, usage history, and logs stay on your machine with no relay server. Outbound traffic consists of model requests from your clients (sent straight to Google or your configured provider through your chosen outbound proxy), text sent when you manually trigger AI titles or prompt optimization, and lightweight requests for update checks, announcements, theme stats, and anonymous active-install counts (never including credentials or chat content). Strip tokens, API keys, and private details before sharing logs or screenshots (or toggle Privacy Mode from the **Gateway Hub** header).

In Antigravity App, Composer HUD enables next-message predictions by default. After a reply, it may automatically send excerpts from the last three exchanges in the current conversation to the selected model, which can use quota. Turn predictions off or select a local model in the HUD preferences.

</details>

## Contributors

Thanks to everyone who has helped shape Antigravity Studio with bug reports, source-level diagnostics, feature ideas, and community support (ordered by contribution volume and depth). Theme creators are featured on [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators).

<!-- AUTO:CONTRIBUTORS:START -->
<table>
  <tr>
    <td align="center" width="150"><a href="https://github.com/guilingzhouyi-creator"><img src="https://avatars.githubusercontent.com/guilingzhouyi-creator?s=128" width="52" height="52" alt="@guilingzhouyi-creator"/><br/><sub><b>@guilingzhouyi-creator</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aguilingzhouyi-creator">28 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/q969468098"><img src="https://avatars.githubusercontent.com/q969468098?s=128" width="52" height="52" alt="@q969468098"/><br/><sub><b>@q969468098</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aq969468098">15 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zpvel"><img src="https://avatars.githubusercontent.com/zpvel?s=128" width="52" height="52" alt="@zpvel"/><br/><sub><b>@zpvel</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azpvel">5 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/shiyangh76-max"><img src="https://avatars.githubusercontent.com/shiyangh76-max?s=128" width="52" height="52" alt="@shiyangh76-max"/><br/><sub><b>@shiyangh76-max</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Ashiyangh76-max">3 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/asdfgh1445"><img src="https://avatars.githubusercontent.com/asdfgh1445?s=128" width="52" height="52" alt="@asdfgh1445"/><br/><sub><b>@asdfgh1445</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aasdfgh1445">3 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/dev-xdyang"><img src="https://avatars.githubusercontent.com/dev-xdyang?s=128" width="52" height="52" alt="@dev-xdyang"/><br/><sub><b>@dev-xdyang</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Adev-xdyang">2 issues</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/Whyddy-CUIT"><img src="https://avatars.githubusercontent.com/Whyddy-CUIT?s=128" width="52" height="52" alt="@Whyddy-CUIT"/><br/><sub><b>@Whyddy-CUIT</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3AWhyddy-CUIT">2 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/grade1984"><img src="https://avatars.githubusercontent.com/grade1984?s=128" width="52" height="52" alt="@grade1984"/><br/><sub><b>@grade1984</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Agrade1984">3 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/minhthongdoan"><img src="https://avatars.githubusercontent.com/minhthongdoan?s=128" width="52" height="52" alt="@minhthongdoan"/><br/><sub><b>@minhthongdoan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aminhthongdoan">2 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/bili8255"><img src="https://avatars.githubusercontent.com/bili8255?s=128" width="52" height="52" alt="@bili8255"/><br/><sub><b>@bili8255</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Abili8255">4 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/biqiufeng"><img src="https://avatars.githubusercontent.com/biqiufeng?s=128" width="52" height="52" alt="@biqiufeng"/><br/><sub><b>@biqiufeng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/62">1 issue (#62)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/TatsuyaGit"><img src="https://avatars.githubusercontent.com/TatsuyaGit?s=128" width="52" height="52" alt="@TatsuyaGit"/><br/><sub><b>@TatsuyaGit</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ATatsuyaGit">3 issues</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/msynannan"><img src="https://avatars.githubusercontent.com/msynannan?s=128" width="52" height="52" alt="@msynannan"/><br/><sub><b>@msynannan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/48">1 issue (#48)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/DOXX-A"><img src="https://avatars.githubusercontent.com/DOXX-A?s=128" width="52" height="52" alt="@DOXX-A"/><br/><sub><b>@DOXX-A</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/43">1 issue (#43)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CN-fyl"><img src="https://avatars.githubusercontent.com/CN-fyl?s=128" width="52" height="52" alt="@CN-fyl"/><br/><sub><b>@CN-fyl</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/61">1 issue (#61)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CleoCheng"><img src="https://avatars.githubusercontent.com/CleoCheng?s=128" width="52" height="52" alt="@CleoCheng"/><br/><sub><b>@CleoCheng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/35">1 issue (#35)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zhaiiker"><img src="https://avatars.githubusercontent.com/zhaiiker?s=128" width="52" height="52" alt="@zhaiiker"/><br/><sub><b>@zhaiiker</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azhaiiker">2 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/baichuan335"><img src="https://avatars.githubusercontent.com/baichuan335?s=128" width="52" height="52" alt="@baichuan335"/><br/><sub><b>@baichuan335</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/41">1 issue (#41)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/fiyangtahvn"><img src="https://avatars.githubusercontent.com/fiyangtahvn?s=128" width="52" height="52" alt="@fiyangtahvn"/><br/><sub><b>@fiyangtahvn</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/28">1 issue (#28)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/wuqianxing"><img src="https://avatars.githubusercontent.com/wuqianxing?s=128" width="52" height="52" alt="@wuqianxing"/><br/><sub><b>@wuqianxing</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/46">1 issue (#46)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/vulcanford"><img src="https://avatars.githubusercontent.com/vulcanford?s=128" width="52" height="52" alt="@vulcanford"/><br/><sub><b>@vulcanford</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/45">1 issue (#45)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/ctmgz123-commits"><img src="https://avatars.githubusercontent.com/ctmgz123-commits?s=128" width="52" height="52" alt="@ctmgz123-commits"/><br/><sub><b>@ctmgz123-commits</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/26">1 issue (#26)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/xmsz-stu"><img src="https://avatars.githubusercontent.com/xmsz-stu?s=128" width="52" height="52" alt="@xmsz-stu"/><br/><sub><b>@xmsz-stu</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/5">1 issue (#5)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/gzqjy"><img src="https://avatars.githubusercontent.com/gzqjy?s=128" width="52" height="52" alt="@gzqjy"/><br/><sub><b>@gzqjy</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/14">1 issue (#14)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/mrfingerblack-eng"><img src="https://avatars.githubusercontent.com/mrfingerblack-eng?s=128" width="52" height="52" alt="@mrfingerblack-eng"/><br/><sub><b>@mrfingerblack-eng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/31">1 issue (#31)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/1371030"><img src="https://avatars.githubusercontent.com/1371030?s=128" width="52" height="52" alt="@1371030"/><br/><sub><b>@1371030</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/8">1 issue (#8)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/houko"><img src="https://avatars.githubusercontent.com/houko?s=128" width="52" height="52" alt="@houko"/><br/><sub><b>@houko</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/66">1 issue (#66)</a></sub></td>
  </tr>
</table>
<!-- AUTO:CONTRIBUTORS:END -->

## Support

If this saves you time, a Star helps.

- **Community themes**: Browse the [interactive Theme Showcase](https://yuzhiqiang1993.github.io/antigravity-themes/) or open a PR on [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) to publish your own dual-mode theme and interactive sprite—merged themes sync straight into Studio's Discover tab and creator leaderboard.
- **Bugs & ideas**: Open an issue on [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues) with your app version, OS version, repro steps, and redacted errors. Never post tokens, API keys, or private chats.
- **QQ Group**: `613214996` (setup help and release notes).

<a href="https://star-history.com/#yuzhiqiang1993/antigravity-studio&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date&theme=dark">
    <img alt="Star History" src="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date" width="640">
  </picture>
</a>

## License & Disclaimer

- **License**: [MIT License](LICENSE).
- **Disclaimer**: Independent third-party tool, unaffiliated with Google or Antigravity. Follow each provider's terms of service; account pooling and per-account proxies cannot bypass provider access rules, quotas, or risk controls, and carry no guarantee against bans or downtime. Back up important accounts and data.
