[← Previous: What it does, in about 3 minutes](01-getting-started.md) · [Find a chapter](README.md) · [Next: A password book, and a browser per account →](12-vault-and-browsers.md)

# Connect the four clients

The first page is **Gateway Hub**. Whether a client is connected, whether the last message went out on a Google account or on a model you added, and whether the network is up, are all on this page.

![Gateway Hub (light)](../../img/en/overview.png)

<details>
<summary>Dark theme</summary>

![Gateway Hub (dark)](../../img/en/overview-dark.png)

</details>

Left to right is where a request goes. On the left, the Antigravity clients on this computer. In the middle, the Studio gateway on this machine. On the right, the Google account or the other model provider that actually takes the call. While a chat is running, the lines between them light up. Hover a line and the whole path highlights.

## Which four clients

Studio only talks to these four. It does not touch the other editors on the machine.

| Client | Whose login | How it takes effect |
| :--- | :--- | :--- |
| Antigravity App | Shared with the CLI | **Open** or **Restart** from Studio |
| Antigravity IDE | Its own login | **Open** or **Restart** from Studio |
| VS Code extension | Counted with the App / CLI login | **Open** or **Restart** from Studio |
| Antigravity CLI | Shared with the App | Run `agy-studio` in a terminal |

Anything not connected yet sits in a dashed box. If nothing is connected, the title is **Connect local tools**. After at least one is connected, it folds to **Connect more tools**. A tool that is not installed is marked **Not installed**, with **Path** if you want to point at it yourself, and **Download ↗** / **Install**. Studio keeps watching whether they are running and connected (every 5 seconds while the main window is visible, paused while it is hidden, and checked again the moment you come back). When a client has a newer official build, the card shows an `↑ vX.Y.Z` badge. On the CLI, open that badge to copy the upgrade command for your platform.

> App, CLI, and the VS Code extension share one login. The IDE signs in on its own.

## Why Connect still needs a restart

This is where a first try usually sticks. You clicked **Connect**, and none of the chats showed up in Studio. What matters is whether **the process that is running now was started by Studio**.

- **You opened it from the Dock, the desktop, or the Start menu.** It did not launch with Studio's takeover config. **Connect** only saved that config. The card stays on the amber **Restart required**. Save what you are working on, then click **Restart** on the card so Studio starts it again. If you open the desktop icon yourself, you get an ordinary process that talks to Google directly.
- **Studio already started it.** It launched with the takeover arguments, so connecting or disconnecting later applies right away. The dialog still suggests one restart, mostly to drop the old model list cached inside the client.
- **The client is not running.** **Connect** saves the config. When you want it, click **Open** on the card.
- **You changed the local port.** A connected card that still points at the old port turns amber **Update**. Click it to point the card at the new port.

After you disconnect a process Studio started, the card says **Running · Restart suggested**. It has already left account-pool scheduling. Requests only pass through the local gateway, unchanged, to Google. Restart once if you want it fully off the gateway.

## The model list is checked before launch

Every **Open**, **Restart**, or **Restart** (the one that applies a saved connect) from Studio fetches the official model catalog first. The client starts only after the node answers and the list is complete, so you do not open the app and find an empty model menu. A healthy catalog fetched in the last 15 seconds is reused. It does not wait again.

If it stops here, the dialog says which check failed:

| What the dialog says | What to do |
| :--- | :--- |
| Cannot reach the official model service | Check the proxy, or switch to a node that works, then **Retry & Launch** |
| Incomplete model list | Usually a half-dead node, or a region that is blocked. Switch nodes, then **Retry & Launch** |
| Account credentials could not be checked | Not a network problem. Open **Accounts** and sign that account in again |

If you are in a hurry, **Launch Anyway (Use Cache)** starts with the last healthy catalog stored on this machine. If there is no cache at all, the button is **Launch Anyway (Missing Models)**. There is also a guard against a bad overwrite: an empty list, or a list that shrank by more than half compared with the last healthy one (and is at least 3 models shorter), does not replace the old cache.

## The CLI

Studio does not open a terminal window for you. **Connect** on the CLI card drops a wrapper script and leaves the original command alone. If a script with the same name is already there and Studio does not manage it, that file is backed up to `.bak` first.

- macOS / Linux: `~/.local/bin/agy-studio`
- Windows: `%LOCALAPPDATA%\agy\bin\agy-studio.cmd`

Then click **Launch Cmd**, paste it, and run:

```bash
agy-studio
```

If you changed Studio's local port away from the default `127.0.0.1:8321`, the copied command includes the port:

- macOS / Linux: `CLOUD_CODE_URL=http://127.0.0.1:<port> agy-studio`
- Windows PowerShell: `$env:CLOUD_CODE_URL='http://127.0.0.1:<port>'; agy-studio`

> If the terminal cannot find `agy-studio`, add that directory to `PATH`. The original `agy` command is untouched and still talks to Google directly. After you disconnect the CLI in Studio, running `agy-studio` warns and exits. It does not quietly send the request somewhere else.

## A custom path, or extra launch args

On a desktop card: **More → Path & Launch Args**. On the CLI card: **More → Configure Path**. The same place is **Customize → Clients**.

- **Custom path.** The absolute path of the executable, or of a macOS `.app`. Leave it empty to go back to auto-detect. If a default location was found, **Use This Path** fills it in.
- **Extra launch arguments.** Separated by spaces. Quote a value that contains spaces. No line breaks. This only applies to desktop apps Studio launches. The CLI does not have it.
- **What gets injected, and a check.** The dialog shows the arguments and environment variables added at launch (the local gateway, the interface extras, and the outbound proxy pass-through). Optional ones can be turned off, or put back, one by one. **Check** validates the install path, the local loopback, the proxy tunnel, and Google sign-in in one pass.

## The yellow banner and a local Gemini key

- **A yellow banner at the bottom about an environment variable or an enterprise policy.** Usually `CLOUD_CODE_URL` is pinned in the system environment, or `AGY_LLM_GATEWAY_URL` is set, or `gateway.url` is still in `admin_settings.json` or `~/.antigravity/settings.json`. While any of those remain, a client you open yourself still sends to the old address, even after **Disconnect** in Studio. Use **Clean Up Legacy Shared Integration** on the banner, then reopen the client and the terminal.
- **The Antigravity App card, or the launch check, says Local Gemini API Key Conflict.** A private Gemini API key was saved in the App before. With that key present, requests skip the account pool and any model you added. On macOS and Windows, **Clear Local Key** on the card, or **Clear Key & Launch** in the launch check, removes it. **Keep Key & Launch** leaves it in place if you really want that. On Linux, clear it yourself under Manage API Key in the Antigravity App.

## Pills, the gateway card, and the last 20 rows

Three controls sit at the top right of the hub:

- **The model catalog pill** (it looks like `● App · email [Pro] | 6+3 models`). A green dot means the online fetch worked. A gray dot with a **Cached** prefix means the local cache. An amber or orange dot means the node is off, the model list is incomplete, or the source account you picked was removed. Open it for the source client, the source account, and the **All / Official / Custom** list. **Refresh** at the top right clears the cache and syncs online again. The bottom jumps to the network check, **Accounts**, and **Manage Models**. To change the source, use Models or Accounts. For the exit region, click the network status at the bottom left of the sidebar.
- **HUD.** The status bar on the input, prompt rewrite, and the next-prompt suggestion. See [The status bar, rewrite, and the next prompt](03-composer-hud.md).
- **Privacy Mode.** Once it is on, the control reads **Privacy On**, and emails, project names, paths, and session titles on screen are masked. Turn it on before a screenshot for a chat or an issue.

The gateway card in the middle shows the local listen address. Click it to copy. Under that, four numbers you can click through: **Active Sessions**, **Pool Strategy**, **Today's Requests**, and **Avg Latency**. The average only counts requests that finished successfully today. A 429, an error, a cancel you started, and a background helper task do not pull it down. If the gateway is stopped, the card offers **Retry** and a jump to the network check. The card on the right groups whoever is taking calls right now by account or provider, plus model. The colors match the lines.

At the bottom, a dispatch strip and the **latest 20 records**. Tool safety reviews are filtered out so they do not flood the list. The same **Sessions / Timeline** switch as the Activity Log is here. In the session view, a session with more than 5 rows folds itself. The filter bar builds tags from the strategies and the third-party providers that actually showed up, plus **Errors & 429**. The action column marks multimodal image generation and Tab completion. A stop the client started (499) is neutral gray. Click a row for the account-pick decision and the error.

---

[← Previous: What it does, in about 3 minutes](01-getting-started.md) · [Find a chapter](README.md) · [Next: A password book, and a browser per account →](12-vault-and-browsers.md)
