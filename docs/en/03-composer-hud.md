[← Previous: Send background work to a cheaper model](07-subagent-routing.md) · [Find a chapter](README.md) · [Next: Themes, a pet, and experiment flags →](13-customize-and-themes.md)

# The status bar, rewrite, and the next prompt

You are in the middle of a chat and you want to know which account just took the request, how much quota is left, whether it is fast, and whether the context is about to fill up. Switching back to Studio for that breaks the thought.

Turn the status bar on and it sits on the client composer. The same switch also adds **one-click prompt rewrite**, **a guess at your next message**, and **a right-click menu for files in the chat**. Internally this is the Composer HUD. It only changes the composer. Turn it off and the proxy, other models, and account switching keep working.

![Status bar on the composer](../../img/en/composer_hud.png)

It works in **Antigravity App, the IDE, and VS Code**. The CLI has no composer, so it is out. Studio on this machine pushes the numbers. The bar only talks to the local debug port, and it checks the client path. Quit Studio and the numbers freeze.

## What the extra rows are showing

The bar sits above the input. The arrow at the right end of row 1 folds both top rows into a small tab in the corner. Hover the tab for a summary. Click it to open the rows again. The bottom strip is the average for this chat, the context ring, and the rewrite button.

- **Row 1, who is working, plus errors, plus this account's quota.** On the left: the current state, and tags when something is wrong (rate limit, quota used up, context over the limit, auth failed). Also the scheduling strategy, the account or upstream provider that actually did the work, and the model name. Open the popover from the top bar to see the three-part path `requested model → sent to the provider → model that answered`, so you can tell if it was swapped. On the right, lined up: that account's 5-hour and weekly quota, the privacy mask, and the collapse button.
- **Row 2, this turn and the running bill.** Input, output, and cache for this turn. Time to first token (TTFT), total time, and output rate. A `≈` on the rate means the number is an estimate that includes thinking, or a reply that arrived in chunks. Also the running usage and cost for the whole chat, the turn count, and how many subagents are working in the background. Open that count to see which model each one used and what it spent on its own.
- **Bottom strip, averages, the context ring, and rewrite.** On the left, this chat's average TTFT, time, and rate. On the right, the context ring (for example `29% · 151K/512K`). Newer Antigravity App builds have their own indicator, and the ring moves aside so the two do not sit on top of each other. Open the ring for the split: system prompt, tools, MCP, skills, the conversation itself, thinking, the summary, and attachments. The star is the rewrite button.

## Turning it on (the three clients differ)

Two places. On Gateway Hub, the control at the top right. Or the sidebar, **Customize → Clients**. Turn on **Automatically enable HUD**. A client that is ready will pick the bar up on its own.

![Where the status bar is turned on](../../img/en/guide/composer_hud_settings.png)

The first attach is not the same on all three:

- **Antigravity App.** Turn on **Automatically enable HUD**, quit the App all the way, then open it from Gateway Hub with **Open**. The debug port is injected only when Studio launches the App. If you open it from the Dock or a desktop icon, the card stays on **Debug Off**.
- **Antigravity IDE and VS Code.** On that card, click **Enable Debug** once, then restart the client. The flags are written into that app's own `argv.json`, so later launches attach no matter how you open it. If a big client update wipes the file, come back and click it again.

If you turn one client off by hand, it will not attach again during this run. Click **Enable** on the card when you want it back.

## The quota card on the left (Antigravity App)

Above **Settings** in the App sidebar you get a compact quota card. Next to **Settings** at the bottom there is a small **Quota** switch. Hide the card, and that switch pulls it back out.

- Collapsed, it is one row and does not eat the chat list. It shows a leftover summary for the pool you care about first. Expanded, it lists Gemini and Claude on their own rows, the account signed in on this client, and that account's own quota. Click a pool for the breakdown and the reset countdown.
- The card follows what you configured, whether the chat is on an official plan, another model, or a brand new conversation.
- One full Pro account counts as 100%. Several accounts adding up to more than 100% is normal. With the Account Pool on, the slice held back on each account for a switch is taken out. With the pool off, you just see the raw leftover.
- Click the settings icon on the card. Or in Studio, open **Customize → Clients → Sidebar Quota Card → Content**, change the checks, and click **Save Settings**. Both sides stay in step. You can show or hide the pool, the host account, the host quota, the model family, and the quota window.

## Rewrite the prompt in one click

The idea is a mess and you do not feel like cleaning it up. Type the rough version, then click the **star** on the bottom strip, or use the shortcut. The default is `⌥P` / `Alt+P`. You can change it or turn it off in settings. It rewrites into the box: shorter, and it keeps what you meant. For 6.5 seconds after that, **Restore** on the hint bar puts the old draft back. If you keep typing during that wait, it will not overwrite the new words. If the write-back fails, the result is put on the clipboard.

- The small arrow next to the star, or a right-click on the star, opens **scene templates**. You can stack up to 6 presets for this one rewrite: `Ultra Brief / Scoped Dev / Root-Cause Fix / Read-Only Review / UI & UX / Plain Writing`.
- Under **Customize → Clients** you pick the rewrite model. The default is a lightweight official model that is actually available. You can pin any official model or any model from a provider you added. You also choose what context goes with the rewrite. **Workspace Overview** and **Recent Session Summary** are on. **Project Rules Excerpt** is off. A custom rewrite instruction can be up to 1500 characters.
- One shot is capped at 24,000 characters or 32KB, and it waits at most 60 seconds. Click the button again while it is running to cancel. Activity Log records the action as prompt optimization. The detail purpose is an auxiliary model call for prompt optimization.

## Next prompt prediction (Antigravity App)

On the App, this is on once the status bar is up. After a normal reply finishes, nothing is queued, and the box is empty, a light gray suggestion shows up in the input.

- **Tab** or the **right arrow `→`** drops it into the box. Edit it, then send it yourself.
- **Esc** dismisses this suggestion. Typing hides the gray text. Clear the box completely and the suggestion that was already generated comes back. Switch chats, or send a new message, and it is cleared.
- To turn it off or pin a model, use Gateway Hub's status-bar settings, or **Customize → Clients → Next prompt prediction**.

> **What gets sent.** After each reply, Studio sends the model you picked an excerpt of up to the last 3 turns of this chat. If the chat is longer than 3 turns, it also sends one line summarizing the original goal, plus a redacted summary of the tool calls from this turn (a todo title, a redacted file name, the first line of an allow-listed command). That is enough to tell "just ran the tests" from "just committed", and it can spend a little quota or money. Studio drops sensitive paths, sensitive commands, raw secrets, and control slash-commands. It does not read the draft you have not sent, file contents on disk, or image attachments. **The prediction text is never written to the activity log, even with developer mode on.** For a private chat, turn prediction off, or point it at Ollama on this machine.

## Chat file menu

On by default. In a client that has the status bar, **right-click a local file link or path inside a chat message** to:

- Reveal the file in Finder or File Explorer
- Open it, or pick an app with Open With. Dangerous executable types are blocked.
- Copy the file, copy every file in this message, copy the path, copy the file contents, or Save As

**Shift + right-click** brings back the client's own menu. If you do not want the extra menu, turn off **Chat File Quick Menu** under **Customize → Clients**.

## The pet on the composer

If the theme you installed on Antigravity App includes an interactive sprite, expanding the status bar puts a small pet on the top edge of the input. It reacts while you think, edit files, run commands, and as the output rate changes. The next chapter covers it: [Themes, a pet, and experiment flags](13-customize-and-themes.md).

## The bar never shows up

| What you see | What to do |
| :--- | :--- |
| The App stays on **Debug Off** | **Automatically enable HUD** has to be on. Quit the App all the way. Do not click the Dock icon. Open it from Gateway Hub with **Open**. |
| You clicked **Enable Debug** on the IDE or VS Code and nothing appeared | Quit the IDE or VS Code all the way and start it again. |
| The card says it is ready, but the composer is bare | Click **Enable** on the card, or turn **Automatically enable HUD** off and on again. |
| The numbers on the bar stopped moving | Studio has to still be running. On the status-bar page, click **Refresh status**. |

---

[← Previous: Send background work to a cheaper model](07-subagent-routing.md) · [Find a chapter](README.md) · [Next: Themes, a pet, and experiment flags →](13-customize-and-themes.md)
