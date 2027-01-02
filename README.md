<div align="center">

<img src="img/icon.png" alt="Antigravity Studio" width="84">

# Antigravity Studio

**Local BYOK Gateway & Composer HUD for Google Antigravity — App, IDE, CLI, and VS Code.**

Plug external or local models into native Antigravity without losing context · Live Composer HUD, themes & pixel sprites · Local Account Vault & optional multi-account switching · 100% local, zero relay server.

**English** · [简体中文](readme/README.zh-CN.md) · [繁體中文](readme/README.zh-TW.md) · [日本語](readme/README.ja.md) · [한국어](readme/README.ko.md)<br>
[Español](readme/README.es.md) · [Português (Brasil)](readme/README.pt-BR.md) · [Bahasa Indonesia](readme/README.id.md) · [Tiếng Việt](readme/README.vi.md) · [Русский](readme/README.ru.md)

[![Release](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![License](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](LICENSE)
[![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-555?style=flat-square)](#download)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[Highlights](#features) · [Install](#download) · [AI Setup](#ai-setup) · [Themes & Sprites](https://yuzhiqiang1993.github.io/antigravity-themes/) · [User Guide](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [Usage](#usage) · [Screenshots](#screenshots) · [FAQ](#faq) · [Changelog](CHANGELOG.md)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="img/en/overview-dark.png">
    <img alt="Antigravity Studio Gateway Hub" src="img/en/overview.png" width="96%">
  </picture>
</p>

<a name="features"></a>

## Highlights

- **Bring your own models into native Antigravity (BYOK)** — Plug OpenAI, Anthropic, Gemini, Vertex AI (service account JSON), DeepSeek, OpenRouter, SiliconFlow, DashScope, Kimi, Zhipu, or local Ollama, LM Studio, and vLLM (34 presets + Custom) straight into the native model picker. Switch models mid-chat without losing context or tools, and offload subagents or PolicyGuardian checks to cheaper/local models.
- **Composer HUD, themes & interactive pixel sprites** — Attach a lightweight bar above the client composer showing active route, quota, TTFT/TPS speed, context window breakdown, one-click prompt polish, and next-prompt prediction (App). Install dual-mode community themes and reactive pixel sprites from [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes), or toggle curated Antigravity App experiments.
- **Local Account Vault, isolated browsers & optional multi-account pool** — Single account? Leave pool scheduling off and use everything else normally. Store login passwords, live 2FA codes, and per-account isolated browser profiles (proxy, region, fingerprint) locally—or enable auto-switching (Failover, Reset First, Sticky Session, Load Balancing) across Gemini and Claude 5-hour/weekly quotas.
- **All four clients, cross-client analytics & AI self-setup** — Auto-detects Antigravity App, IDE, CLI, and the VS Code extension in one native Go app (MyGo UI, low idle RAM/CPU, 10 UI languages). Search sessions, track spend and cache hit rates, inspect routing traces—or install `studioctl` + `SKILL.md` / MCP in one click so your AI assistant handles setup and debugging for you.

<table>
  <tr>
    <td align="center" width="50%">
      <img src="img/en/composer_hud.png" alt="Composer HUD and context window breakdown"><br/>
      <sub><b>Composer HUD</b> · live quota, speed, subagents &amp; context breakdown</sub>
    </td>
    <td align="center" width="50%">
      <img src="img/en/customize_themes.png" alt="Community theme store and interactive pixel sprites"><br/>
      <sub><b>Themes &amp; Sprites</b> · dual-mode gallery, photo-to-theme &amp; reactive pets</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="img/en/provider_presets.png" alt="34 built-in model provider presets"><br/>
      <sub><b>34+ Model Presets (BYOK)</b> · native model picker with context intact</sub>
    </td>
    <td align="center" width="50%">
      <img src="img/en/usage_statistics.png" alt="Usage statistics, cache savings and spend tracking"><br/>
      <sub><b>Usage &amp; Cost Analytics</b> · token breakdown, cache hit rate &amp; client split</sub>
    </td>
  </tr>
</table>

<details>
<summary><b>Full capability overview</b> (clients, routing, vault, backup &amp; sync, AI control plane)</summary>

| Area | What's included |
| :--- | :--- |
| **Clients** | Auto-detects Antigravity App, IDE, CLI, and VS Code extension; one-click connect/disconnect, pre-launch catalog checks, proxy pass-through, and local Gemini API Key conflict cleanup. |
| **BYOK & Routing** | 34 provider presets + Custom, Vertex AI project credits, Fast tier probing, custom compaction thresholds, and per-role subagent / PolicyGuardian routing with official fallback. |
| **Accounts & Browsers** | Local Account Vault (passwords, live TOTP 2FA, recovery info, cooldown notes), per-account isolated browser profiles (proxy, region, fingerprint), 18 Google quick links, and optional multi-account pool scheduling. |
| **UI & Themes** | Composer HUD (speed, context breakdown, prompt polish, next-prompt prediction, chat file menu), curated App experiment flags, [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) store, photo-to-theme workshop, auto contrast/width sync, and `.agtheme` export. |
| **Sessions & Logs** | Cross-client session search, preview, cleanup, desktop↔CLI handoff, `.code-workspace` import, AI titles, plan quota value estimates, full routing decision traces, Privacy Mode, and one-click "Ask AI" error inspection. |
| **Backup & E2EE Sync** | Sync accounts, Vault, browser profiles, and BYOK rules via local folder (iCloud / OneDrive / Syncthing), GitHub / Gitee private repos, S3 (R2 / OSS / COS / MinIO), WebDAV, or offline `.agysync` archives with optional Argon2id + XChaCha20-Poly1305 encryption and pre-merge rollback copies. |
| **AI Control Plane** | One-click install of `studioctl` CLI + `SKILL.md` (Antigravity, Claude Code, Codex, Cursor) or local stdio MCP—loopback-only with `0600` token auth and zero secret leakage. |
| **Native Desktop App** | Pure Go + MyGo native UI (no WebView2), Lightweight tray mode, customizable sidebar, global hotkeys, Ed25519 + SHA-256 signed updates, and 10 UI languages. |

</details>

<a name="download"></a>

## Install

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

Or download the latest release for your platform from [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) (replace `<version>` with the release tag):

| Platform | Installer | Notes |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | Open the DMG and drag into Applications |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | Open the DMG and drag into Applications |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | Standard installer; native app runs without WebView2 |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | `.deb` for Debian/Ubuntu, `.tar.gz` elsewhere |

> Unsigned personal builds: verify the SHA-256 digest from the Release page. See first-launch notes below for macOS Gatekeeper, Windows SmartScreen/Defender, Linux tray, and upgrading.

<details>
<summary><b>First-launch &amp; upgrade notes (macOS / Windows / Linux)</b></summary>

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

</details>

<a name="ai-setup"></a>

### Prefer letting your AI set it up?

Paste the prompt below into any AI coding assistant with terminal access (Antigravity, Claude Code, Codex, Cursor, etc.). It detects your OS/arch, installs via Homebrew / WinGet (or verified GitHub Release + SHA-256 fallback), wires up `studioctl` / `SKILL.md` / MCP, and guides you through the next steps.

<details>
<summary><b>Copy AI installation &amp; setup prompt</b></summary>

```text
Please help me download, install, and set up Antigravity Studio on this machine from scratch (repo: https://github.com/yuzhiqiang1993/antigravity-studio). Explain each step in plain language so I don't have to hunt through GitHub Releases myself:

1. Detect my OS and CPU architecture (macOS Apple Silicon/Intel, Windows x64, Linux x64/ARM64), and check whether an older Antigravity Studio instance is already running—if so, remind me to quit it from the tray first.
2. Install and launch the latest official Antigravity Studio (ask for my approval before running sudo, trusting a tap, or changing security prompts, and never skip checksum verification or disable Gatekeeper/Defender globally):
   - macOS: if Homebrew (`brew`) is installed, prefer `brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio` (or `brew upgrade --cask --no-quarantine antigravity-studio` if already installed via Homebrew; if brew asks to trust the tap, ask my approval first). If Homebrew isn't available or fails, fall back to step 3;
   - Windows: if `winget` is available and finds `yuzhiqiang1993.AntigravityStudio`, prefer `winget install --id yuzhiqiang1993.AntigravityStudio -e` (WinGet verifies the package hash automatically). If not available yet or not found, fall back to step 3;
   - Linux (or fallback on macOS/Windows): follow step 3.
3. Direct official Release fallback (when not using Homebrew / WinGet): read https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest/download/latest.json (or https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) to find the matching installer URL and official SHA-256 digest (in the base64 manifest inside latest.json or on the Release page). Download the installer, verify its local SHA-256—abort immediately on mismatch—then install:
   - macOS: mount the DMG, copy `Antigravity Studio.app` to `/Applications`, and after checksum verification and my approval clear quarantine for this app only with `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`;
   - Windows: run the `.exe` installer, and if SmartScreen or Defender flags it, guide me to verify SHA-256 and allow it safely;
   - Linux: install the `.deb` on Debian/Ubuntu, or extract the `.tar.gz` cleanly on other distros.
4. Install and connect Studio's AI control module resources:
   - Guide me to click "One-Click Install" (or "Enable" if already installed) on Studio's welcome guide—or in the sidebar under "AI Setup & Guide"—to install `studioctl` and the `SKILL.md` guide for detected local assistants (Antigravity / ~/.agents / Claude Code / Codex / Cursor); if you use MCP, tell me how to copy the MCP JSON from the same screen and wire it up;
   - Once ready, run `studioctl status --json` (or `<installed-app-binary> ctl status --json` if `studioctl` is not on PATH yet) to confirm the local control plane works, and run `studioctl update changelog --json` to briefly share the highlights of the installed version.
5. Finally, summarize what is still unconfigured and ask what I want to do next (connect my Antigravity clients, set up the local Account Vault & isolated per-account browsers, add external or local models such as DeepSeek / Claude / Ollama to native Antigravity, optionally turn on multi-account switching, or browse community themes & Composer Sprites) and guide me through it. Never ask for passwords, tokens, API keys, or backup passphrases in chat. Once everything is working smoothly, feel free to share links to the main repo and the community themes repo https://github.com/yuzhiqiang1993/antigravity-themes so I can bookmark or star them.
```

</details>

<a name="usage"></a>

## Usage

> Full walkthrough covering BYOK, Composer HUD, Account Vault, pool scheduling, subagent routing, and troubleshooting: see the [English User Guide](https://yuzhiqiang1993.github.io/antigravity-studio/en/) (or read [docs/en/README.md](docs/en/README.md) in the repo).

**Up and Running in 3 Steps**

1. **Add models or accounts**: Pick a preset under **Models**, paste an API key, and enable the models you want—or sign in/import Google accounts under **Accounts** (multi-account pool is optional).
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

<a name="screenshots"></a>

## More Screenshots

<details>
<summary>Accounts, quotas, pool settings, and client switching</summary>

![Account quotas and scheduling](img/en/account_quota.png)
![Account pool settings](img/en/account_pool_relay.png)
![Switch client login account](img/en/account_switch.png)

</details>

<details>
<summary>Account Vault and isolated per-account browser profiles</summary>

![Account Vault with live 2FA codes](img/en/account_vault.png)
![Isolated per-account browser profiles](img/en/browser_profiles.png)

</details>

<details>
<summary>Model management, subagent routing, and system tray</summary>

![Model management](img/en/model_management.png)
![Per-role subagent routing](img/en/settings_subagent.png)

<p align="center">
  <img src="img/en/tray_popover.png" alt="System tray popover and Lightweight Mode" width="388">
</p>

</details>

<details>
<summary>Cross-client sessions and AI title generation</summary>

![Cross-client session management](img/en/session_management.png)
![AI title generation](img/en/session_rename_ai.png)

</details>

<details>
<summary>Activity logs, network check, backup &amp; sync, and settings</summary>

![Activity logs](img/en/activity_logs.png)
![Network check](img/en/health_doctor.png)
![Backup and encrypted sync](img/en/backup_sync.png)
![General settings](img/en/settings_general.png)

</details>

<a name="demo-video"></a>

## Demo Video

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

> 27-second silent English walkthrough: Composer HUD & live pixel sprites, community themes, 34+ BYOK presets, Gateway Hub, and local usage analytics.

<details>
<summary>Full 02:18 walkthrough (Chinese narration)</summary>

https://github.com/user-attachments/assets/56421265-6e84-4f2f-b978-e81ce126fbb6

</details>

## FAQ

<details>
<summary>How do I use DeepSeek, Ollama, OpenRouter, or Claude inside native Google Antigravity (<code>agy</code>) without losing context?</summary>

Open **Models** in Antigravity Studio, pick one of the 34 built-in provider presets (or Custom OpenAI/Anthropic/Gemini/Vertex AI), paste your API key (or local Ollama / LM Studio / vLLM URL), enable the models you want, and connect your client in **Gateway Hub**. Those models appear directly inside native Antigravity's model picker so you can switch mid-conversation with your full context and native tools intact.

</details>

<details>
<summary>Can I use Antigravity Studio with only one Google account (for Composer HUD, themes, or BYOK)?</summary>

Yes. Multi-account pool scheduling is completely optional—leave it turned off and your client keeps using its signed-in Google account directly, while you still get BYOK models, subagent offloading, Composer HUD, community themes & pixel sprites, cross-client session management, and local usage analytics.

</details>

<details>
<summary>How is Antigravity Studio different from a plain account switcher or API proxy?</summary>

A plain switcher only rotates credentials, and a generic proxy sits outside the client without native integration. Antigravity Studio is a single loopback-only Go desktop app covering all four Google Antigravity (`agy`) clients (App, IDE, CLI, VS Code) with native model-picker BYOK injection, per-role subagent/PolicyGuardian routing, an in-client Composer HUD with themes & zero-JS pixel sprites, a local Account Vault with isolated per-account browsers, and a local `studioctl` CLI / stdio MCP control plane.

</details>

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
    <td align="center" width="150"><a href="https://github.com/cowcfj"><img src="https://avatars.githubusercontent.com/cowcfj?s=128" width="52" height="52" alt="@cowcfj"/><br/><sub><b>@cowcfj</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/97">1 issue (#97)</a></sub></td>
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
- **Q&A & discussions**: Ask setup questions or share workflows in [GitHub Discussions](https://github.com/yuzhiqiang1993/antigravity-studio/discussions).

<a href="https://star-history.com/#yuzhiqiang1993/antigravity-studio&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date&theme=dark">
    <img alt="Star History" src="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date" width="640">
  </picture>
</a>

## License & Disclaimer

- **License**: [MIT License](LICENSE).
- **Disclaimer**: Independent third-party tool, unaffiliated with Google or Antigravity. Follow each provider's terms of service; account pooling and per-account proxies cannot bypass provider access rules, quotas, or risk controls, and carry no guarantee against bans or downtime. Back up important accounts and data.
