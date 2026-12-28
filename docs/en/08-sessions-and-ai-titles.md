[← Previous: Themes, a pet, and experiment flags](13-customize-and-themes.md) · [Find a chapter](README.md) · [Next: What it cost, and why a request failed →](09-usage-and-activity-logs.md)

# Chats from all four clients, and AI titles

Use the App, the IDE, VS Code, and the CLI long enough and the chats end up in four different places. The titles are the defaults, so you cannot tell them apart, and old test chats slowly fill the disk.

**Sessions** puts chats from all four clients in one table. It does not keep a private copy. It reads each client's own folders and databases. Create or delete a chat in the client, refresh, and it shows up here. Rename, move the project, or delete here, and that write goes back to the client.

![Sessions](../../img/en/session_management.png)

A subagent does not get its own row. It hangs under the main chat. If more than one client shares a chat, the card lists every source. Delete it and it disappears from all of those clients.

> If the top of the page says host reference detection is incomplete, refresh and make sure the list is whole before you delete in bulk.

## Find a chat, and see what is in the context

- **Search and filters.** The box matches the title, the session id, the project name, and the path. Case does not matter. A search expands the groups. The top bar can filter by all projects or by a client pill, and you can switch between a flat list and grouping by folder.
- **Five sorts.** Recently updated, most back-and-forth, most context, largest on disk, or by title. Pinned chats always stay on top. To free disk space, sort by largest.
- **Auto refresh.** Default is 60 seconds. You can turn it off, or use 10, 30, 60, or 300 seconds. The timer starts again after the last refresh finishes. With a lot of chats, 300 seconds or off is lighter.
- **A context ring on the row, and a preview of the chat.** Every row shows how full the context is. At 75% or more it warns. At 90% or more it goes red. A file of 50MB or more is highlighted. Open the ring for five parts: the system prompt, tools and subagents, the messages, connectors and MCP, and skills. **Conversation Messages** in the menu opens the text in a dialog. You can page, search, and copy it without opening the client. Credentials in that view are redacted.

## Clean out old chats without guessing

**Quick Filter** in the top bar picks chats by a mix of rules:

| Rule | Default | Range |
| :--- | :--- | :--- |
| Inactive Sessions | More than 30 days | 7–180 days |
| Shallow Test Sessions | 3 model calls or fewer | 1–20 calls |
| Broken chats, or chats that will not open | Checked | On / off |
| Empty chats (no conversation) | Checked | On / off |
| Skip pinned chats and chats that are running | Checked | On / off (the right side shows how many are protected) |

On the right of the summary strip, switch **Any (OR)** or **All (AND)**. OR hits a chat that matches any rule, which is what you want for a monthly sweep. AND hits only chats that match every rule, such as "untouched for 90 days and only one round of chat".

### Short chats that still matter

Shallow compares the larger of "how many rounds you talked" and "how many times a model was called". A chat of only 1 to 3 rounds is still kept out of Shallow Test Sessions if any of these is true:

- It spawned a subagent
- It reached 50K tokens in total, or 30K tokens in the current context
- The file is 1MB or larger
- It is not empty, but the stats are missing. Better to spare it than to delete it by mistake.

To keep an important chat out of the inactive sweep, **pin** it. The bottom of the filter dialog has two buttons. **Apply** only filters, so you can look at the list. Then use **Select All & Batch Clean** on the blue bar at the top of the list. **Select Matched (N)** filters and selects in one step. The batch bar sits at the top of the list. Delete cannot be undone. While it runs you get a live progress by stage. It also removes the local files, the shared record on every client, and the related subagents.

## See what the subagents actually spent

A chat with subagents shows the count, and a running mark while they are still going. Open the detail. The top row lines up **Main Session:**, **Subagents:**, and **Combined Total** on the right (total tokens and total cost; hover for the total call count). Under that, a bar shows the share.

If the subagents cost more than the main chat, open the tree and see which kind is eating the quota. A node whose model was changed by a routing rule strikes through the original model and shows the model that actually ran, plus the rule that matched. Then go back to [Send background work to a cheaper model](07-subagent-routing.md) and point that kind at a cheaper model.

## Rename a chat you keep coming back to

Double-click the title, or use **Rename / AI Draft Title** in the menu.

![AI titles](../../img/en/session_rename_ai.png)

- Type your own title, or click one of the 4 short candidates and tweak it. **Save** is what writes it back to the client. **Try again** asks for 4 more and skips the ones you just saw. If no model is available, or the request fails, you get an error. It does not invent a title to fill the gap.
- The model you pick on the candidate card is saved to **Session Title Generation** at the bottom of **Customize → Clients**.

> [!IMPORTANT]
> **This leaves the machine.** Opening this rename dialog sends a summary of **this one chat** to the title model you picked. An official model goes through the account pool. A model from a provider you added goes to that provider. The log records an auxiliary model call for session title generation. Studio does not rename a pile of chats in the background on its own. If the chat is private and you do not want it sent out, do not open the AI title, or point the title model at Ollama on this machine.

## Hand a chat to another client, or move the workspace

Besides pin, rename, and delete, three things here are for chats that move between clients:

- **Handoff.** Right-click, or use **Handoff to CLI** or **Handoff to App / IDE / VS Code**. A desktop chat can be cloned, read-only, into a continue command that carries the context for the CLI. A CLI chat can be handed back to a desktop client, and you can put it under a native multi-folder project. The original stays read-only. It is not overwritten.
- **Move Workspace.** The chat landed in the wrong project. For one row, use **Move Workspace**. For several, select them and click **Move (N)** at the top of the list. Pick a project that is already there, or paste a new absolute path. If the client cache does not catch up, pick the same project and submit again. That second submit is the retry. The workspace name on the row, and the group header, have icons to copy the project path and to reveal the folder. The right-click menu has **Copy session ID** and **Open workspace folder**.
- **Import a `.code-workspace` file.** **Import Workspace** at the top right takes one `.code-workspace` file, or scans a whole directory. It can update an existing Antigravity App multi-folder project in place (history stays, and a backup is taken so you can roll back) or create a new project.

---

[← Previous: Themes, a pet, and experiment flags](13-customize-and-themes.md) · [Find a chapter](README.md) · [Next: What it cost, and why a request failed →](09-usage-and-activity-logs.md)
