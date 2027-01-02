[Find a chapter](README.md) · [Next: Connect the four clients →](02-overview-and-hosts.md)

# What it does, in about 3 minutes

If you already use Antigravity — the App, the IDE, the VS Code extension, or the CLI — the annoying part is usually everything around the chat. Accounts, leftover quota, a model that just hit a limit, a request that failed and left no trace. Antigravity Studio is a local app that keeps those jobs in one place.

Ignore the words "gateway" and "BYOK" for a minute. Day to day it does five things:

1. **A password book, plus a separate browser for each account.** Under Account management you keep the email, password, live 2FA code, recovery email, a cooldown, a note, and spare proxies. Each account can open its own browser profile and proxy, so signing in, passing a check, or filing an appeal does not land you in the wrong account.
2. **Other models, inside the Antigravity client you already use.** DeepSeek, Claude, GPT, Vertex credit, or a local Ollama / LM Studio model can show up in the native model list. When the official quota runs out, switch models in the same chat. The conversation and the native tools stay put. You do not start over in another app.
3. **Quota for several accounts, and automatic switching if you want it.** One account is enough. Turn the pool off and Studio still does the rest. With several accounts, one page shows what is left of Gemini and Claude. When a limit or a 429 hits, the next eligible account can take the request.
4. **Request logs, a cost estimate, and the chats themselves.** Chats from all four clients sit in one list you can search, clean up, hand off, or rename. Token use, a rough cost, and why a request was slow or failed are on this machine.
5. **You can hand the setup to an assistant.** You do not have to hunt for ports or processes. Paste a prompt into Antigravity, Claude Code, Codex, or Cursor. It can install Studio, connect a client, set up a browser profile, and read a failed request. Passwords, 2FA secrets, and API keys stay in the Studio window. Do not paste them into the chat.

Accounts, the password book, settings, and logs stay on your computer. There is no relay server. Studio only listens on `127.0.0.1`. Normal browser traffic does not pass through it.

## Let an assistant set it up

### Studio is not installed yet

Paste this to any assistant on this machine that can run commands. It checks your OS and CPU, installs via Homebrew / WinGet (or verifies the published SHA-256 from GitHub Releases), and stops before asking you for a secret.

```text
Help me download, install, and configure Antigravity Studio on this machine (https://github.com/yuzhiqiang1993/antigravity-studio). Tell me in plain language what you are doing at each step:
1. Check the OS and CPU architecture; if an older copy is running, remind me to quit it from the tray first.
2. Prefer package managers when available (macOS with `brew`: `brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio`; Windows with `winget` once listed: `winget install --id yuzhiqiang1993.AntigravityStudio -e`). Otherwise read the latest GitHub Release, verify the SHA-256, and install. Ask me before sudo, trusting a tap, or any system prompt. Do not turn off security protection for the whole machine.
3. Point me at AI Setup & Guide in the sidebar and the One-Click Install button (One-Click Enable if it is installed but off). After `studioctl status --json` succeeds, ask whether I want to connect a client, set up the password book and browsers, or add another model.
Never ask me for an account password, token, or API key in the chat.
```

### Studio is already installed

The first launch opens a short welcome. Later, use **AI Setup & Guide** at the bottom of the sidebar.

1. Click **One-Click Install**. If Studio is installed but local control is off, the button says **One-Click Enable**. If the managed files are missing or stale, it says **One-Click Repair**. That installs the `studioctl` command and the assistant guide `SKILL.md` into Antigravity / Gemini, `~/.agents`, Claude Code, Codex, and Cursor. You can uncheck any of those. If you only want MCP, open the status pill and copy the MCP JSON.
2. Copy the prompt on that page, or pick one of the 22 scenario prompts (connect a client, read an error, set a proxy, see what changed in a release). Or just say what you want:
   - "Only connect Antigravity App. Wait until I have saved my work before any restart."
   - "Leave multi-account switching off. Show me how to add DeepSeek inside the native client."
   - "This account still has Claude quota. Find out why it cannot be used. Do not switch accounts."
   - "See which browsers and proxies are installed, and propose an isolated profile for each of these accounts."
   - "Slow the pet above the composer down, and show me how to turn off the next-prompt suggestion."

On later upgrades, Studio quietly refreshes a managed `studioctl` and `SKILL.md` when they are stale. Files you edited yourself, or dropped in yourself, are left alone. `studioctl` can also start Studio in the background, so the assistant does not need you to open the main window first.

Run `studioctl system install-status --json` to check whether the CLI and each assistant's guide are installed and up to date. Windows installers include a standalone `studioctl.exe`. If an older MCP setup receives no output, copy the configuration again from **AI Setup & Guide** and reconnect so the assistant starts the console executable directly.

> Sign-in happens on Google's own page. Type passwords, 2FA secrets, and API keys in Studio. Do not paste them into the chat.

## Install it yourself

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

**Windows (WinGet)**

```powershell
winget install --id yuzhiqiang1993.AntigravityStudio -e
```

Or grab the build for your machine from [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest). Replace `<version>` with the version you downloaded.

| Platform | File | How to install |
| :--- | :--- | :--- |
| macOS (Apple silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | Open the DMG and drag the app to Applications |
| macOS (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | Same |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | Run the installer. The native build does not need WebView2 |
| Linux (x64 / ARM64) | `Antigravity-Studio-<version>-linux-<arch>.deb` or `.tar.gz` | `.deb` on Debian / Ubuntu. Extract the `.tar.gz` elsewhere |

macOS 13 or later. On Apple silicon, use the `arm64` build. The Linux native build needs GTK 4.14 or newer (Ubuntu 24.04 / Debian 13 already have it). On GNOME, install the AppIndicator extension if you want the tray icon.

### The OS blocks the first launch

A free, unsigned app often gets stopped once. Check the SHA-256 on the release page before you override that.

**macOS.** "Damaged" or "cannot be opened" is Gatekeeper's quarantine flag:

```bash
shasum -a 256 Antigravity-Studio-<version>-macos-arm64.dmg
sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
```

Clear the flag for this app only. Do not run `spctl --master-disable`.

**Windows:**

```powershell
Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
```

On the SmartScreen dialog, choose More info, then Run anyway. If Defender quarantines it, exclude `%LOCALAPPDATA%\Programs\Antigravity Studio`. Do not allow the detection type globally.

### Quit the old copy before you overwrite it

With a working tray, closing the main window only hides it. The local gateway keeps running. Before a manual reinstall, use **Quit Antigravity Studio** in the tray menu, or **Quit** at the bottom of the tray panel. Copy the config directory and the log database first if you want a safety copy. Paths are in [Data and logs](10-settings-tray-and-faq.md#data-and-logs).

An in-app update checks the Ed25519 signature and the SHA-256. If a chat is still streaming, Studio asks whether to wait for it.

## Three steps if you do it yourself

1. **Pick the one thing you actually need.**
   - **Keep the account already signed in.** Open Accounts and turn the account pool off.
   - **Use another model in the native client.** Open Models, choose Add Upstream Provider, pick a preset such as DeepSeek, OpenRouter, or Ollama, fill in the key, and turn the model on.
   - **Rotate several accounts.** Add at least two usable accounts on Accounts, then turn the pool on.
2. **Connect the client.** On Gateway Hub, find App, IDE, VS Code, or CLI and choose Connect. An amber **Restart to apply** means the process that is running now was not started by Studio. Save your work, then use Restart to apply on that card. For the CLI, run `agy-studio` in a terminal after connecting.
3. **Send one short message.** When the reply comes back, open Activity Log and check the time, model, and account. If it failed, open the row and use **Help me investigate this**, or read the error source yourself.

## Three things that get mixed up

### 1. The local port (8321) is not your outbound proxy

- **Local port, `127.0.0.1:8321` by default.** This is the address the Antigravity client uses to reach Studio. Wrong port, and the request never arrives.
- **Outbound proxy.** This is how Studio reaches Google or another model provider. It can follow a local Clash / Mihomo proxy, or a proxy set on one account. Wrong proxy, and the request enters Studio and then dies: timeout, a broken stream, or "region not supported".

```text
Antigravity client (App / IDE / CLI / VS Code)
        │
        ▼  local port 127.0.0.1:8321
  Antigravity Studio ──records──► usage and the activity log
        │
        ├── official model ──► pick an account, or keep the signed-in one ──► outbound proxy ──► Google
        │
        └── other / local model ──► translated locally ──► outbound proxy ──► that provider, or Ollama on this machine
```

### 2. Pool switching is not "sign this client in as someone else"

- **The account pool** only chooses whose credentials this one request uses. It does not change the account saved in the client, and it does not restart anything. You can turn it off on the Accounts page.
- **Switch Account** rewrites the login saved on the client. That new login remains even if you later quit Studio.

### 3. An official model is not a key you brought yourself

- **Official models** go to Google and spend that account's Gemini or Claude 5-hour and weekly quota.
- **A provider you added** (the UI also calls this BYOK) uses the key or local server you configured: DeepSeek, OpenAI, Anthropic, OpenRouter, Vertex, Ollama, LM Studio, vLLM. It does not spend Google quota and it does not go through the account pool. It shows up in the same model list as the official models.

## If the first try fails

| What you see | Where to look | Usual cause |
| :--- | :--- | :--- |
| The new model is missing from the list | Models | The switch on the model card is off, or the client was not restarted after the first connect |
| App is connected, but it still uses its own Gemini key | Gateway Hub card, or the launch check | An old Gemini API key is saved in the App. Use Clear local key, then restart. On Linux, clear it in the App itself |
| You sent a message and neither the hub nor the log shows it | Gateway Hub card | The card still says it is talking to Google directly, or it is stuck on amber Restart to apply |
| The model pill turns amber, or official models will not connect | Network status at the bottom of the sidebar | The exit region is unsupported, or the proxy is down. Run the network check, or screen nodes |
| 429, or quota exhausted | Accounts | That account really is empty, or the pool is off, or the threshold is so high that every account is excluded |
| The terminal cannot find `agy-studio` | `PATH` | macOS / Linux: `~/.local/bin`. Windows: `%LOCALAPPDATA%\agy\bin` |

---

[Find a chapter](README.md) · [Next: Connect the four clients →](02-overview-and-hosts.md)
