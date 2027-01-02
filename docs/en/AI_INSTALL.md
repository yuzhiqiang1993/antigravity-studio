# AI Assistant Installation & Setup Guide

This runbook is for AI coding assistants with terminal access (Antigravity, Claude Code, Codex, Cursor, etc.) to download, verify, install, and connect **Antigravity Studio** (`https://github.com/yuzhiqiang1993/antigravity-studio`) safely.

## Safety Rules

- Ask for user approval before running `sudo`, trusting a Homebrew tap, clearing quarantine, or approving OS security prompts.
- **Never** skip SHA-256 verification and **never** disable macOS Gatekeeper (`spctl --master-disable`) or Windows Defender globally.
- **Never** ask for Google account passwords, Refresh Tokens, API keys, or backup passphrases in chat; users enter secrets directly in Studio or Google's official sign-in page.

## Steps

1. **Detect OS, CPU & Existing Instance**
   - Check OS (macOS / Windows / Linux) and CPU architecture (`arm64` / `x64`).
   - If an older Antigravity Studio instance is running, remind the user to quit it from the system tray first (closing the window only hides it when the tray is active).

2. **Prefer Package Managers**
   - **macOS (Homebrew)**: if `brew` is available, run:
     - Fresh install: `brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio`
     - Upgrade existing Homebrew install: `brew upgrade --cask --no-quarantine antigravity-studio`
     - Ask approval if `brew` prompts to trust the tap. Fall back to step 3 if unavailable or failing.
   - **Windows (WinGet)**: if `winget` is available and finds `yuzhiqiang1993.AntigravityStudio`, run:
     - `winget install --id yuzhiqiang1993.AntigravityStudio -e` (WinGet verifies the package hash automatically).
     - Fall back to step 3 if unavailable or not listed yet.
   - **Linux (or fallback)**: proceed to step 3.

3. **Direct Official Release Fallback (Mandatory SHA-256 Check)**
   - Fetch `https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest/download/latest.json` (or inspect `https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest`) to find the matching installer URL and official SHA-256 digest (in the base64 manifest inside `latest.json` or on the Release page).
   - Download the installer and verify its local SHA-256 digest. **Abort immediately on mismatch.**
   - Install after verification:
     - **macOS**: mount the DMG, copy `Antigravity Studio.app` to `/Applications`, and after user approval clear quarantine for this app only: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`.
     - **Windows**: run the `.exe` installer; on SmartScreen, click **More info → Run anyway** after verifying SHA-256; if Defender quarantines it, exclude only `%LOCALAPPDATA%\Programs\Antigravity Studio`.
     - **Linux**: install `.deb` on Debian/Ubuntu (requires GTK 4.14+), or extract `.tar.gz` elsewhere.

4. **Connect the Local AI Control Plane (`studioctl` / `SKILL.md` / MCP)**
   - Launch Studio and guide the user to click **One-Click Install** (or **One-Click Enable** if already installed) on the welcome screen or **AI Setup & Guide** in the sidebar; for MCP clients, copy the MCP JSON from the same screen.
   - Run `studioctl status --json` (or `<installed-binary> ctl status --json` if `studioctl` is not on `PATH` yet) to confirm connectivity, and run `studioctl update changelog --json` to briefly share highlights of the installed version.

5. **Next-Step Handoff**
   - Summarize what is ready and ask what the user wants to configure first:
     - Connect Antigravity clients (App / IDE / CLI / VS Code)
     - Add external or local BYOK models (DeepSeek / Claude / Ollama / Vertex AI) to the native picker
     - Browse and install community themes & interactive pixel sprites ([antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes))
     - Set up the local Account Vault, isolated per-account browsers, or optional multi-account pool scheduling
