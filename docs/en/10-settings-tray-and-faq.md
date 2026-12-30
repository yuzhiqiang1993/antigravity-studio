[← Previous: What it cost, and why a request failed](09-usage-and-activity-logs.md) · [Find a chapter](README.md) · [Next: Moving to another machine →](11-backup-and-sync.md)

# Settings, shortcuts, the network, and fixes

Most of Settings can stay as it shipped. The pieces you actually touch are the **proxy, the global shortcuts, how long logs are kept, and Lightweight Mode**. If you already have a specific failure, skip to [Look up the symptom](#look-up-the-symptom).

## The six sections

The top has a search box, an **All / Modified** switch, and **AI View** (it packs the settings that are in effect, or the diff, so you can hand them to an assistant). Six sections stay on the left:

| Section | What it covers |
| :--- | :--- |
| Overview | A summary of the whole config, and three **Quick Presets**. Preview the changes, then apply. |
| General | Lightweight Mode, the menu-bar status, **global shortcuts**, 10 UI languages, a custom sidebar, how often the session list refreshes, reduce motion, **graphics rendering**, desktop notifications |
| AI Policy | The subagent model (the global fallback), the PolicyGuardian model for tool safety review, and overrides by role or by an exact type. See [Send background work to a cheaper model](07-subagent-routing.md). |
| Network | The layered checkup, screening nodes, the local listen port, the outbound proxy, and forwarding a proxy when a client is launched |
| Data & Logs | Saving the activity log locally, how many days to keep it, logging non-chat endpoints, the custom rate-file path, and opening the config folder and the log database folder |
| About | Version, check for updates, the manual, the repo and feedback, and a way into the config folder |

> **Studio's own colors, client options (including the model that names chats), and experiment flags** now live under [Customize](13-customize-and-themes.md) in the sidebar. **A single model's price** is under **Usage → Models → N rules**. **Clearing old logs** is **Clear Logs** on the pager at the bottom of Activity Log. **Auto-check and pre-download of updates** are in the update dialog.

### Do not want to set each one

Open **Settings → Overview**. Preview the diff, then apply one of three presets:

- **Low-Memory Standby.** Lightweight Mode on, so closing the window frees memory. Compact menu-bar text (**icon only** off). Session list refresh at 60 seconds.
- **Unified Session & Light.** Subagents and the safety review both follow the main chat, and Lightweight Mode is on. Use it when you have switched to another provider, or you want to spend less official quota.
- **Factory Defaults.** Puts Lightweight Mode, reduce motion, session refresh, desktop notifications, subagents and the safety review (including clearing the role rules), and log saving / 7-day retention back to how they shipped. It does not touch your language, shortcuts, menu-bar metrics, or the custom rate-file path.

## General, global shortcuts, and the sidebar

![General](../../img/en/settings_general.png)

- **10 UI languages.** Simplified Chinese, Traditional Chinese, English, Japanese, Korean, Spanish, Brazilian Portuguese, Indonesian, Vietnamese, and Russian. The main window, the tray, and the composer status bar switch together. The language the model replies in does not change.
- **Menu-bar status** (live, on the macOS menu bar). **Icon only**, or any mix of **active sessions, today's average time, output rate (TPS), and the latest model** (Privacy Mode hides the model name). Two styles, compact and **with labels (session / time)**, with a live preview.
- **Custom sidebar.** Under **General → more**, click **Customize sidebar**. Drag the left nav into the order you want, and hide pages you do not use. Hidden pages go into **More**. You can also pin [Account management](12-vault-and-browsers.md) to the sidebar. **Gateway Hub** stays first and cannot be hidden. The number shortcuts (`⌘/Ctrl+1` through `9`, and `⌘/Ctrl+,`) stay in the default order.

### Global shortcuts (call Studio from any app)

Off by default. Under **General → Global Shortcuts**, click to record two:

- **Toggle Main Window.** If the window is in the background, hidden, or not focused, one press brings it to the front. Press again while it is in front and it hides.
- **Toggle Tray Panel.** Open or close the menu-bar panel. If the system tray is not available, this one disables itself and says so.

While you record, shortcuts that are already registered pause, and the new combo is checked for conflicts (system reserved keys, and Studio's own shortcuts). There is a 250ms debounce. On macOS, **Option** plus a letter or digit alone is not accepted. Pair it with `⌘`, Ctrl, or Shift. Function keys go up to `F20`. On Linux Wayland this needs the GlobalShortcuts portal: the `.desktop` entry has to be installed, and you approve it in the system dialog. A desktop without that portal can bind a system shortcut that runs `antigravity-studio` to wake the window. The row shows **Active / Failed / Unavailable**. If something else grabbed it for a moment, click once to register again.

## Network, the checkup, and picking a node

![Network](../../img/en/health_doctor.png)

Official models will not connect, or a node feels wrong. Click the **network status** at the bottom left of the sidebar and it checks again right away. You see the Antigravity service, the local gateway, the outbound route, the public IP's region, and the region in Google's terms. No account credentials go with that check. If the public IP region and the Google terms region disagree, you get a separate note. A lot of the time that is just the proxy splitting traffic. It does not mean the path is down.

### The layered checkup, and where each account exits

**Run checkup** walks five layers: **system DNS → DNS servers reached directly → the official service reached directly → the outbound proxy → the local gateway**. If a direct connection is blocked but the outbound proxy works, a green light says the proxy has taken over. A failure comes with a reason, a command to try (flushing DNS on macOS, for example), and a redacted suggestion you can hand to an assistant. You can also jump straight to screening nodes. A user icon on the checkup card probes the exit region of every account that has **its own proxy**, in one pass.

### Screen the nodes you already have

This reads the proxy app already on this machine and finds nodes that can reach Antigravity and stay stable. **It only tests. It does not edit** the proxy app's config, and it does not send any Google account.

1. Click **Start**. Three modes at the top: **nodes from a local subscription** (it scans the proxy config already on this machine), **the current network (direct)**, and **a local proxy port**. Under advanced options you can add a config file by hand, or point at a local Mihomo binary. The default is **auto (recommended)**.
2. Two passes. The first pass checks up or down, and whether the region is officially supported, at high concurrency. At most 512 nodes in one run. Plaintext VLESS that is not safe is skipped on purpose. The second pass takes the top 8 candidates and retests them with repeated requests and a download. If fewer than 3 pass, it tests 4 more, up to 12, and about 48 MiB of traffic. If you are in a chat with the AI halfway through, the download stage pauses so it does not take the bandwidth. You then get a recommended primary, backups that prefer a different exit, and the full ranking. The saved result is redacted.
3. Switch to that node yourself in the proxy app. A system TUN or a transparent proxy can throw the measured path off.

### The local port, and the outbound proxy

- **Local listen port (default `8321`, range `1024–65535`).** It only listens on `127.0.0.1`. Do not change it unless something else has the port. Copy the listen address from the top of the card. **Apply** restarts the gateway right away. Then on Gateway Hub click the amber **Update**, or restart the client.
- **Outbound proxy.** Four modes: **auto (use the system proxy if one is detected, otherwise direct)**, **always direct**, **system proxy**, and **manual proxy**.
  - On **system proxy** or **manual proxy** you can turn off **Allow direct connection when no proxy is available**. The status then says proxy only, so a dead proxy does not fall through to a direct connection and show your exit IP.
  - **Forward Proxy on Host Launch** is on. When Studio starts or restarts a client, it writes an available HTTP proxy that has no username or password into `HTTP_PROXY` / `HTTPS_PROXY` (on macOS and Linux it also writes the lowercase names). `localhost`, `127.0.0.1`, `::1`, and `*.local` are excluded in `NO_PROXY`, so the client can use the proxy without blocking the sign-in callback or the local gateway. SOCKS5, a proxy with a username and password, and **always direct** are skipped. **Check** tests three things: loopback is allowed, the proxy tunnel works, and Google OAuth is reachable.
  - A proxy set on one account, from the menu on that card under Accounts, overrides this global setting.

## Data and logs

![Data and logs](../../img/en/guide/settings_data.png)

Config and the history log live in two different folders. Before a manual backup or a reinstall, quit Studio all the way from the tray, then copy both folders:

| Folder | What is in it |
| :--- | :--- |
| Config folder | Account list, providers, strategies, and the other config files (**Open folder** goes straight there) |
| Log database folder | The SQLite activity log and usage history. By default this is `~/.gemini/antigravity` |

The same page is where you point at a custom rate-table JSON file in LiteLLM format, and where you change how logs are kept:

| Item | Default | Notes |
| :--- | :--- | :--- |
| Save the activity log locally | On | Off keeps the log in memory only. Quit and it is gone. |
| Maximum log retention days | 7 days | Presets are 3, 7, 14, and 30 days. The config file or `studioctl` accepts 1–30 days. For a monthly bill, use 30. Shortening the window asks you to confirm. Rows already deleted because they were past the window cannot be brought back. |
| Log non-chat endpoints | Off | On also records model-catalog fetches and quota sync. Turn it on only while you are debugging. |

## News, updates, the tray, and Lightweight Mode

- **News and announcements.** The entry at the bottom of the sidebar. In the UI language, you get official quota-reset news (a predicted reset, the average interval, and a button to refresh quota), normal and important announcements, release highlights, and posts from X. You can select the body and the code blocks and copy them.
- **In-app updates and developer mode.** The update dialog has **check for updates automatically** and **pre-download updates automatically**. Both are on. You can ignore a version. On About, the ignored badge brings it back. Every update package is checked for an Ed25519 signature and a SHA-256 digest. If either fails, it is not installed. If a chat is still streaming, Studio asks whether to wait for it before restarting. On **Settings → About**, click the app logo **8 times** in a row to turn on **developer mode**. That turns on a live view of CPU, physical memory, and the Go heap, a manual memory trim, and in Activity Log the raw request and response plus **Copy cURL**.

### The tray and Lightweight Mode

<p align="center"><img src="../../img/en/tray_popover.png" alt="The tray panel and Lightweight Mode" width="388"></p>

- **macOS and Windows.** Left-click the tray icon for the panel (scheduling, both quota pools, recent requests, and usage for today, 7 days, and 30 days). **Right-click** for the menu: turn the account pool on or off, switch the four strategies (Failover, Reset First, Sticky Session, Round Robin), open the main window, toggle Lightweight Mode, or quit.
- **Linux.** The native tray menu has **Open Tray Panel**, show or hide the main window, Lightweight Mode, and quit.
- **Close, or actually quit.** With a working tray, the main window's close button only sends Studio to the background. The gateway keeps running. To stop it, use **Quit Antigravity Studio** in the tray menu, or **Quit** at the bottom of the panel. If the tray failed to start, closing the main window quits the app.
- **Lightweight Mode.** Turn it on from the tray or from **Settings → General**. Closing the main window then destroys the window and frees the memory (on macOS the Dock icon hides too, and the tray panel gives memory back once it has been idle). The gateway and scheduling keep running. Opening the main window from the tray, or with the shortcut, does **not** turn the preference off. The next time you close the window, the memory is freed again.

## Look up the symptom

| What you hit | Look here first | What to do |
| :--- | :--- | :--- |
| Every request from the client fails to reach Studio | Gateway Hub / the local gateway row of the checkup | The gateway has to be running, and the port has to be free. After a port change, click **Update**. An old process needs **Restart**. |
| Antigravity App skips the account pool, or does not list models you added | The Gateway Hub card / Models | Look for a local Gemini API key conflict (clear it, then restart), and check that the switch on the model card is on. |
| A proxy app is running and official models still will not connect | Settings → the Network status line | If the proxy app is not set as the system proxy, switch to **manual proxy**, fill in the port, and test the connection. |
| The moment the proxy drops, nothing can be sent | The direct-connection switch under system proxy or manual proxy | **Allow direct connection when no proxy is available** is off, so direct is blocked. If you are fine with direct, turn it back on. |
| The connection test passes, but it says the session is not verified | Accounts | The network is fine. The sign-in is expired or limited. Sign in again, or switch accounts. |
| A node keeps returning 429, or says the region is not supported | Network status at the bottom left of the sidebar | Open it and read the exit region, or use **Find Nodes** and switch to a stable one. |
| The reply stutters, or the first token takes forever | The Activity Log detail | A streaming-stall note is usually a shaky network. A high TTFT with fast generation after that is usually a queue upstream, or a model that is thinking. |
| 429, quota used up, or the permission check failed | Activity Log detail → the account pick | See whether any account in the pool is over the threshold. Turn scheduling on, lower the threshold, or switch to a model you added and keep going. |
| Usage says prices are missing | Usage → Models | Set a price for the unpriced relay or local model. Manage them all under **N rules**. |
| Logs and usage from a few days ago are gone | Settings → Data & Logs | They passed the default 7-day window and were removed. Set it to 30 days if you want to look up a month later. |
| Prompt rewrite or AI titles says the model is unavailable | Customize → Clients | The model you pinned was turned off or deleted. Pick one that is on. |
| Launch arguments or the forwarded proxy never took effect | How the client was opened | Extra arguments and the forwarded proxy are applied only when Studio opens or restarts the client. |
| On Windows, the UI flickers, grays wash out to white, or borders shift cyan | Background game overlay / filter apps | Exclude `Antigravity Studio.exe` in GamePP, RTSS, or similar overlay tools. See [Windows UI flickering or washed-out colors](#windows-ui-flickering-or-washed-out-colors). |
| You want to use less memory | The tray / General | Turn on **Lightweight Mode**. After you close the window, the gateway in the background keeps working. |
| You want Studio fully stopped, or you are about to overwrite the install | The tray | **Quit Antigravity Studio** in the tray menu, or **Quit** at the bottom of the panel. |

### Windows UI flickering or washed-out colors

On Windows, Studio tries to use Direct3D 11 by default (frames are presented consistently through `Present1` to avoid dual-hook flicker with most overlays). If GamePP, RTSS, ReShade, or graphics drivers still interfere with partial redraws, you may see flickering on hover, patches of uneven color, or washed-out borders.

Try these steps first:

1. **Switch graphics rendering in Settings**: Open **Settings → General → More → Graphics rendering**. Try **No partial redraw** first (keeps hardware acceleration while redrawing full frames), or switch to **Software** (CPU rasterization) if the issue persists. Quit Studio completely from the tray and reopen it to apply.
2. **Exclude Studio in your overlay tool**: A [user testing GamePP V5.6.141.1016](https://github.com/yuzhiqiang1993/antigravity-studio/issues/76) found that `Antigravity Studio.exe` must be set to **Disable** in **Process injection management**, with its entry kept in the list, followed by quitting and reopening Studio. Deleting the entry can let GamePP detect it again and enable injection on the next launch. In the reported environment, turning off **In-game monitoring** and **Game filters** still left injection active and did not resolve the flicker. Check the actual exclusion settings for other versions or tools.

If you cannot reach Settings or want a one-off comparison, you can still launch via PowerShell environment variables (explicit external environment variables take precedence over the saved setting). Quit Studio completely from the tray before each test. The examples use the default install path. Replace it with your actual `Antigravity Studio.exe` path if you installed elsewhere.

Temporarily use CPU rasterization.

```powershell
$savedGPU = $env:MYGO_GPU
try {
    $env:MYGO_GPU = "0"
    & "$env:LOCALAPPDATA\Programs\Antigravity Studio\Antigravity Studio.exe"
} finally {
    $env:MYGO_GPU = $savedGPU
}
```

Temporarily disable partial dirty-rect redraws while keeping the default renderer selection.

```powershell
$savedPartial = $env:MYGO_PARTIAL
try {
    $env:MYGO_PARTIAL = "0"
    & "$env:LOCALAPPDATA\Programs\Antigravity Studio\Antigravity Studio.exe"
} finally {
    $env:MYGO_PARTIAL = $savedPartial
}
```

These commands restore the current PowerShell environment variables. The Studio process keeps the values it inherited at launch. Quit from the tray and launch normally to return to your usual launch environment. An external filter that is still active may tint the entire window even with partial redraws disabled.

If CPU rendering resolves the issue, it points to the GPU rendering path. Overlay injection and graphics drivers are possible causes. Compare the result after excluding Studio in the overlay tool to narrow it down.

When you file a GitHub issue, bring the **checkup result, the error source and the message from the failed log, and the Studio version**. You can also click **Help me investigate this** on the failed row and let the assistant draft a redacted issue from the id. Before a screenshot, turn on Privacy Mode in the Gateway Hub header.

---

[← Previous: What it cost, and why a request failed](09-usage-and-activity-logs.md) · [Find a chapter](README.md) · [Next: Moving to another machine →](11-backup-and-sync.md)
