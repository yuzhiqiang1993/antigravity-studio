<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="84">

# Antigravity Studio

**Native Desktop Companion &amp; Local BYOK Gateway for Google Antigravity — App, IDE, CLI, and VS Code.**

Plug DeepSeek, Claude, or local Ollama straight into native Antigravity without losing context · Live Composer HUD, dual-mode themes &amp; interactive pixel sprites · Works out of the box with a single account, multi-account pool optional · 100% local, zero relay server.

[简体中文](../README.md) · **English** · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md)<br>
[Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Bahasa Indonesia](README.id.md) · [Tiếng Việt](README.vi.md) · [Русский](README.ru.md)

[![Release](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![License](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-555?style=flat-square)](#download)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[Highlights](#features) · [Install](#download) · [AI Setup](#ai-setup) · [Themes &amp; Sprites](https://yuzhiqiang1993.github.io/antigravity-themes/) · [User Guide](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [Quick Start](#usage) · [Demo](#demo-video) · [FAQ](#faq) · [Changelog](../CHANGELOG.md)

</div>

<table>
  <tr>
    <td align="center" width="50%">
      <img src="../img/demo-hud-pet.webp" alt="Live Composer HUD and reactive pixel sprite above the native Antigravity input bar" width="100%"><br/>
      <sub><b>Live Composer HUD &amp; Pixel Sprites</b> · reacts live to thinking, tools, and output speed alongside quota, cache hit rate, TTFT/TPS, and context fill</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/demo-hud-subagent.webp" alt="1:1 mini pixel sprite squad patrolling during subagent execution" width="100%"><br/>
      <sub><b>1:1 Subagent Sprite Squad</b> · spawns mini clones for active subagents; build your own skin with zero JavaScript</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="../img/en/provider_presets.png" alt="34 built-in model provider presets (BYOK)" width="100%"><br/>
      <sub><b>34+ Model Presets in Native Picker (BYOK)</b> · switch between DeepSeek, Claude, Vertex AI &amp; Ollama mid-chat with full context intact</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/customize_themes.png" alt="Community dual-mode theme store and interactive sprites" width="100%"><br/>
      <sub><b>Dual-Mode Themes &amp; Color Workshop</b> · 21+ curated Light/Dark themes &amp; <a href="https://yuzhiqiang1993.github.io/antigravity-themes/">live web showcase</a></sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="../img/en/overview-dark.png">
        <img src="../img/en/overview.png" alt="Antigravity Studio native Gateway Hub" width="100%">
      </picture><br/>
      <sub><b>Unified Native Desktop Hub</b> · pure Go + MyGo (no WebView2), connecting App, IDE, CLI &amp; VS Code in one place</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/usage_statistics.png" alt="Local usage statistics, cache savings and spend tracking" width="100%"><br/>
      <sub><b>Local Usage &amp; Cost Analytics</b> · token breakdown, cache hit rate, estimated spend &amp; per-client split</sub>
    </td>
  </tr>
</table>

<a name="features"></a>

## Highlights

- **Bring your own models straight into native Antigravity (BYOK)** — Plug OpenAI, Anthropic, Gemini, Vertex AI (service account JSON), DeepSeek, OpenRouter, SiliconFlow, DashScope, Kimi, Zhipu, or local Ollama, LM Studio, and vLLM (34 presets + Custom) right into the native model picker. Switch models mid-chat without losing context or tools, and offload subagents or PolicyGuardian checks to cheaper or local models.
- **Live Composer HUD, community themes &amp; interactive pixel sprites** — Attach a lightweight bar above the client composer showing active route, 5h/weekly quota, TTFT/TPS speed, cache hits, and context window breakdown, with one-click prompt polish and next-prompt prediction (App). Install dual-mode themes and zero-JS pixel sprites from [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes), or toggle curated App experiments.
- **Zero friction for a single account, optional multi-account power** — Using one Google account? Leave pool scheduling off and use BYOK, HUD, themes, sessions, and analytics right away. When managing multiple accounts, keep passwords, live 2FA codes, and isolated per-account browsers (proxy, region, fingerprint) locally—with optional Failover, Reset First, Sticky Session, and Load Balancing strategies.
- **All four clients, encrypted sync &amp; local AI control plane** — Pure Go + MyGo native app (low idle RAM/CPU, no WebView2, 10 UI languages) covering Antigravity App, IDE, CLI, and VS Code. Search and hand off chats across clients, sync settings with optional Argon2id + XChaCha20-Poly1305 E2EE, or install `studioctl` + `SKILL.md` / MCP in one click so your AI assistant handles setup and debugging.

<details>
<summary><b>Full capability overview</b> (clients, BYOK routing, themes, vault, E2EE sync, AI control plane)</summary>

| Area | What's included |
| :--- | :--- |
| **Clients** | Auto-detects Antigravity App, IDE, CLI, and VS Code extension; one-click connect/disconnect, pre-launch catalog checks, proxy pass-through, and local Gemini API Key conflict cleanup. |
| **BYOK &amp; Routing** | 34 provider presets + Custom, Vertex AI project credits, Fast tier probing, custom compaction thresholds, and per-role subagent / PolicyGuardian routing with official fallback. |
| **UI &amp; Themes** | Composer HUD (live metrics, prompt polish, next-prompt prediction, chat file menu), curated App experiment flags, [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) store, photo-to-theme workshop, auto contrast/width sync, and `.agtheme` export. |
| **Accounts &amp; Browsers** | Local Account Vault (passwords, live TOTP 2FA, recovery info, cooldown notes), per-account isolated browser profiles (proxy, region, fingerprint), 18 Google quick links, and optional multi-account pool scheduling. |
| **Sessions &amp; Logs** | Cross-client session search, preview, cleanup, desktop↔CLI handoff, `.code-workspace` import, AI titles, plan quota value estimates &amp; community quartile benchmarks, full routing timelines, Privacy Mode, and one-click "Ask AI" error inspection. |
| **Backup &amp; E2EE Sync** | Sync accounts, Vault, browser profiles, and BYOK rules via local folder (iCloud / OneDrive / Syncthing), GitHub / Gitee private repos, S3 (R2 / OSS / COS / MinIO), WebDAV, or offline `.agysync` archives with optional Argon2id + XChaCha20-Poly1305 encryption and pre-merge rollback copies. |
| **AI Control Plane** | One-click install of `studioctl` CLI + `SKILL.md` (Antigravity, Claude Code, Codex, Cursor) or local stdio MCP (with per-domain tool filtering)—loopback-only with `0600` token auth and zero secret leakage. |
| **Native Desktop App** | Pure Go + MyGo native UI (no WebView2), Lightweight tray mode, customizable sidebar, global hotkeys, Ed25519 + SHA-256 signed updates, and 10 UI languages. |

</details>

<a name="download"></a>

## Install

### Option 1: Package manager (recommended)

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

**Windows (WinGet)**

```powershell
winget install --id yuzhiqiang1993.AntigravityStudio -e
```

<a name="ai-setup"></a>

### Option 2: Let your AI assistant set it up

Paste this short prompt into any AI coding assistant with terminal access (Antigravity, Claude Code, Codex, Cursor, etc.). Full verified runbook: [docs/en/AI_INSTALL.md](../docs/en/AI_INSTALL.md).

```text
Help me install and set up Antigravity Studio on this machine (https://github.com/yuzhiqiang1993/antigravity-studio).
Read docs/en/AI_INSTALL.md first, prefer Homebrew / WinGet (or verify official Release SHA-256 on fallback), and explain each step in plain language.
Ask before sudo or OS security prompts, and never ask for passwords, tokens, or API keys in chat.
```

### Option 3: Manual download

Download the installer for your platform from [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) (replace `<version>` with the release tag):

| Platform | Installer | Notes |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | Open the DMG and drag into Applications |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | Open the DMG and drag into Applications |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | Standard installer; runs without WebView2 |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | `.deb` for Debian/Ubuntu, `.tar.gz` elsewhere |

<details>
<summary><b>Manual install notes (macOS Gatekeeper, Windows security prompts, Linux tray, upgrading)</b></summary>

Personal free builds are unsigned; prefer Homebrew / WinGet above, or verify the SHA-256 digest from the Release page before allowing first launch:

- **macOS ("damaged" or "cannot be opened")**: after verifying SHA-256 and moving the app to Applications, clear quarantine for this app only (never disable Gatekeeper globally):
  ```bash
  sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
  ```
- **Windows SmartScreen / Defender**: verify the hash first, then choose **More info → Run anyway** on SmartScreen; if Defender quarantines it, exclude only `%LOCALAPPDATA%\Programs\Antigravity Studio`:
  ```powershell
  Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
  ```
- **Linux tray**: on GNOME, install an AppIndicator / StatusNotifier extension so the tray icon shows up.
- **Quit before manual overwrite**: when the tray is active, closing the window keeps Studio in the background—quit from the tray menu before reinstalling manually. In-app updates verify Ed25519 signatures and SHA-256 automatically.

</details>

<a name="usage"></a>

## Quick Start

> Full walkthrough: [English User Guide](https://yuzhiqiang1993.github.io/antigravity-studio/en/) (or read [docs/en/README.md](../docs/en/README.md) locally).

1. **Pick what you need**: add a model preset under **Models**, browse themes &amp; pixel sprites under **Customize**, or leave pool scheduling off to stay on your current Google account (add extra accounts under **Accounts** only if you want rotation).
2. **Connect your clients**: click **Connect** for your clients in **Gateway Hub**. For Antigravity CLI, copy the launch command and run `agy-studio` in your terminal.
3. **Chat as usual**: select a model inside your native Antigravity client and watch live metrics in the Composer HUD, Gateway Hub, or Activity Log.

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
 Optional Pool / Single Pass   OpenAI / Anthropic / Gemini /
 (Failover/Reset/Sticky/LB)    DeepSeek / Vertex AI / Ollama ...
          │
          ▼  Optional per-account HTTP / SOCKS5 proxy
    Google Official API
```

<a name="demo-video"></a>

## Demo Video

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

> 27-second silent English walkthrough: Composer HUD &amp; live pixel sprites, community themes, 34+ BYOK presets, Gateway Hub, and local usage analytics.

<details>
<summary>Full 02:18 walkthrough (Chinese narration)</summary>

https://github.com/user-attachments/assets/56421265-6e84-4f2f-b978-e81ce126fbb6

</details>

<a name="screenshots"></a>

## More Screenshots

<details>
<summary>Composer HUD details, model management, subagent routing, and system tray</summary>

![Composer HUD context breakdown](../img/en/composer_hud.png)
![Model management](../img/en/model_management.png)
![Per-role subagent routing](../img/en/settings_subagent.png)

<p align="center">
  <img src="../img/en/tray_popover.png" alt="System tray popover and Lightweight Mode" width="388">
</p>

</details>

<details>
<summary>Accounts, optional pool settings, Account Vault, and isolated browsers</summary>

![Account quotas and scheduling](../img/en/account_quota.png)
![Account pool settings](../img/en/account_pool_relay.png)
![Switch client login account](../img/en/account_switch.png)
![Account Vault with live 2FA codes](../img/en/account_vault.png)
![Isolated per-account browser profiles](../img/en/browser_profiles.png)

</details>

<details>
<summary>Cross-client sessions, AI titles, activity logs, network check, E2EE sync, and settings</summary>

![Cross-client session management](../img/en/session_management.png)
![AI title generation](../img/en/session_rename_ai.png)
![Activity logs](../img/en/activity_logs.png)
![Network check](../img/en/health_doctor.png)
![Backup and encrypted sync](../img/en/backup_sync.png)
![General settings](../img/en/settings_general.png)

</details>

<a name="faq"></a>

## FAQ

<details>
<summary>How do I use DeepSeek, Ollama, OpenRouter, or Claude inside native Google Antigravity without losing context?</summary>

Open **Models**, pick one of the 34 built-in provider presets (or Custom OpenAI/Anthropic/Gemini/Vertex AI), paste your API key or local Ollama / LM Studio / vLLM URL, enable the models you want, and connect your client in **Gateway Hub**. Those models appear directly inside native Antigravity's model picker so you can switch mid-conversation with your full context and native tools intact.

</details>

<details>
<summary>Can I use Antigravity Studio with only one Google account (for BYOK, HUD, or themes)?</summary>

Yes. Multi-account pool scheduling is optional—leave it off and your client keeps using its signed-in Google account directly while BYOK models, subagent offloading, Composer HUD, community themes &amp; pixel sprites, cross-client sessions, and local usage analytics all work normally.

</details>

<details>
<summary>What if port 8321 is already in use?</summary>

Studio won't silently hop ports and break existing configs. Pick a free port under **Settings → Network**, then follow the prompt to sync it to your clients.

</details>

<details>
<summary>How is pool scheduling different from switching a client's login account?</summary>

- **Pool scheduling**: chooses which account handles each outgoing request without changing what the client is signed into, retrying another eligible account on rate limits or errors.
- **Switching client login account**: updates local client credentials (hot-switch by default without restarting; optionally restart running App, IDE, or VS Code if needed, and restart the CLI manually).

</details>

<details>
<summary>Why are models missing or requests failing after enabling the proxy?</summary>

Check these four items in order:

1. The target model is enabled in **Models**.
2. The local proxy is running and the client is connected to the active port in **Gateway Hub**.
3. The account has access and remaining quota for that model, and provider connectivity passes.
4. Inspect **Network Check** and **Activity Log** for the exact error, then save your work and restart the client if needed.

</details>

<details>
<summary>Where is my data stored, and what leaves my computer?</summary>

Credentials, Vault entries, settings, usage history, and logs stay on your machine with no relay server. Outbound traffic consists only of model requests to Google or your configured providers, text sent when you trigger AI titles or prompt polish, and lightweight checks for updates, announcements, theme stats, and anonymous active-install counts (never credentials or chat content).

In Antigravity App, Composer HUD enables next-message predictions by default and sends excerpts from the last three exchanges after a reply to the selected model. Turn predictions off or pick a local model in HUD preferences.

</details>

## Contributors

Thanks to everyone who has helped shape Antigravity Studio with bug reports, source-level diagnostics, feature ideas, and community support (ordered by contribution volume and depth). Theme creators are featured on [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators).

<!-- AUTO:CONTRIBUTORS:START -->
<table>
  <tr>
    <td align="center" width="150"><a href="https://github.com/guilingzhouyi-creator"><img src="https://avatars.githubusercontent.com/guilingzhouyi-creator?s=128" width="52" height="52" alt="@guilingzhouyi-creator"/><br/><sub><b>@guilingzhouyi-creator</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aguilingzhouyi-creator">31 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/q969468098"><img src="https://avatars.githubusercontent.com/q969468098?s=128" width="52" height="52" alt="@q969468098"/><br/><sub><b>@q969468098</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aq969468098">17 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zpvel"><img src="https://avatars.githubusercontent.com/zpvel?s=128" width="52" height="52" alt="@zpvel"/><br/><sub><b>@zpvel</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azpvel">5 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/shiyangh76-max"><img src="https://avatars.githubusercontent.com/shiyangh76-max?s=128" width="52" height="52" alt="@shiyangh76-max"/><br/><sub><b>@shiyangh76-max</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Ashiyangh76-max">3 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/asdfgh1445"><img src="https://avatars.githubusercontent.com/asdfgh1445?s=128" width="52" height="52" alt="@asdfgh1445"/><br/><sub><b>@asdfgh1445</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aasdfgh1445">3 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/dev-xdyang"><img src="https://avatars.githubusercontent.com/dev-xdyang?s=128" width="52" height="52" alt="@dev-xdyang"/><br/><sub><b>@dev-xdyang</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Adev-xdyang">2 issues</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/Whyddy-CUIT"><img src="https://avatars.githubusercontent.com/Whyddy-CUIT?s=128" width="52" height="52" alt="@Whyddy-CUIT"/><br/><sub><b>@Whyddy-CUIT</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3AWhyddy-CUIT">2 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/grade1984"><img src="https://avatars.githubusercontent.com/grade1984?s=128" width="52" height="52" alt="@grade1984"/><br/><sub><b>@grade1984</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Agrade1984">3 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/minhthongdoan"><img src="https://avatars.githubusercontent.com/minhthongdoan?s=128" width="52" height="52" alt="@minhthongdoan"/><br/><sub><b>@minhthongdoan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aminhthongdoan">2 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CN-fyl"><img src="https://avatars.githubusercontent.com/CN-fyl?s=128" width="52" height="52" alt="@CN-fyl"/><br/><sub><b>@CN-fyl</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ACN-fyl">2 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/bili8255"><img src="https://avatars.githubusercontent.com/bili8255?s=128" width="52" height="52" alt="@bili8255"/><br/><sub><b>@bili8255</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Abili8255">4 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/biqiufeng"><img src="https://avatars.githubusercontent.com/biqiufeng?s=128" width="52" height="52" alt="@biqiufeng"/><br/><sub><b>@biqiufeng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/62">1 issue (#62)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/TatsuyaGit"><img src="https://avatars.githubusercontent.com/TatsuyaGit?s=128" width="52" height="52" alt="@TatsuyaGit"/><br/><sub><b>@TatsuyaGit</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ATatsuyaGit">3 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/msynannan"><img src="https://avatars.githubusercontent.com/msynannan?s=128" width="52" height="52" alt="@msynannan"/><br/><sub><b>@msynannan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/48">1 issue (#48)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/DOXX-A"><img src="https://avatars.githubusercontent.com/DOXX-A?s=128" width="52" height="52" alt="@DOXX-A"/><br/><sub><b>@DOXX-A</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/43">1 issue (#43)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CleoCheng"><img src="https://avatars.githubusercontent.com/CleoCheng?s=128" width="52" height="52" alt="@CleoCheng"/><br/><sub><b>@CleoCheng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/35">1 issue (#35)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zhaiiker"><img src="https://avatars.githubusercontent.com/zhaiiker?s=128" width="52" height="52" alt="@zhaiiker"/><br/><sub><b>@zhaiiker</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azhaiiker">2 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/cowcfj"><img src="https://avatars.githubusercontent.com/cowcfj?s=128" width="52" height="52" alt="@cowcfj"/><br/><sub><b>@cowcfj</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/97">1 issue (#97)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/baichuan335"><img src="https://avatars.githubusercontent.com/baichuan335?s=128" width="52" height="52" alt="@baichuan335"/><br/><sub><b>@baichuan335</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/41">1 issue (#41)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/fiyangtahvn"><img src="https://avatars.githubusercontent.com/fiyangtahvn?s=128" width="52" height="52" alt="@fiyangtahvn"/><br/><sub><b>@fiyangtahvn</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/28">1 issue (#28)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/wuqianxing"><img src="https://avatars.githubusercontent.com/wuqianxing?s=128" width="52" height="52" alt="@wuqianxing"/><br/><sub><b>@wuqianxing</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/46">1 issue (#46)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/vulcanford"><img src="https://avatars.githubusercontent.com/vulcanford?s=128" width="52" height="52" alt="@vulcanford"/><br/><sub><b>@vulcanford</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/45">1 issue (#45)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/ctmgz123-commits"><img src="https://avatars.githubusercontent.com/ctmgz123-commits?s=128" width="52" height="52" alt="@ctmgz123-commits"/><br/><sub><b>@ctmgz123-commits</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/26">1 issue (#26)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/xmsz-stu"><img src="https://avatars.githubusercontent.com/xmsz-stu?s=128" width="52" height="52" alt="@xmsz-stu"/><br/><sub><b>@xmsz-stu</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/5">1 issue (#5)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/gzqjy"><img src="https://avatars.githubusercontent.com/gzqjy?s=128" width="52" height="52" alt="@gzqjy"/><br/><sub><b>@gzqjy</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/14">1 issue (#14)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/mrfingerblack-eng"><img src="https://avatars.githubusercontent.com/mrfingerblack-eng?s=128" width="52" height="52" alt="@mrfingerblack-eng"/><br/><sub><b>@mrfingerblack-eng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/31">1 issue (#31)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/1371030"><img src="https://avatars.githubusercontent.com/1371030?s=128" width="52" height="52" alt="@1371030"/><br/><sub><b>@1371030</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/8">1 issue (#8)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/houko"><img src="https://avatars.githubusercontent.com/houko?s=128" width="52" height="52" alt="@houko"/><br/><sub><b>@houko</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/66">1 issue (#66)</a></sub></td>
  </tr>
</table>
<!-- AUTO:CONTRIBUTORS:END -->

## Support

If this saves you time, a Star helps.

- **Community themes**: Browse the [interactive Theme Showcase](https://yuzhiqiang1993.github.io/antigravity-themes/) or open a PR on [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) to publish your own dual-mode theme and zero-JS pixel sprite—merged themes sync straight into Studio's Discover tab and creator leaderboard.
- **Bugs &amp; ideas**: Open an issue on [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues) with your app version, OS version, repro steps, and redacted errors. Never post tokens, API keys, or private chats.
- **Q&amp;A &amp; discussions**: Ask setup questions or share workflows in [GitHub Discussions](https://github.com/yuzhiqiang1993/antigravity-studio/discussions).

<a href="https://star-history.com/#yuzhiqiang1993/antigravity-studio&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date&theme=dark">
    <img alt="Star History" src="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date" width="640">
  </picture>
</a>

## License &amp; Disclaimer

- **License**: [MIT License](../LICENSE).
- **Disclaimer**: Independent third-party tool, unaffiliated with Google or Antigravity. Follow each provider's terms of service; account pooling and per-account proxies cannot bypass provider access rules, quotas, or risk controls, and carry no guarantee against bans or downtime. Back up important accounts and data.
