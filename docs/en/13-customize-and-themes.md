[← Previous: The status bar, rewrite, and the next prompt](03-composer-hud.md) · [Find a chapter](README.md) · [Next: Chats from all four clients, and AI titles →](08-sessions-and-ai-titles.md)

# Themes, a pet, and experiment flags

**Customize** in the left nav is where the look of things, and the extras on the client, all live. Three tabs: **Themes**, **Clients**, **Experiments**.

## Themes: the Antigravity clients, and Studio itself

![The theme gallery and Studio's own colors](../../img/en/customize_themes.png)

Two jobs on one page. Install a theme and a wallpaper on the Antigravity client, and set Studio's own light or dark mode and its accent.

### The community gallery

**Discover** is the tab that opens. The dual-mode themes come from the open repo [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes):

- Search by keyword, author, or tag. Filter to saved, liked, an update is available, a sprite is included, or not installed. Sort by **Popular**, **Newest**, **Most liked**, or **Most saved**. The `…` menu at the top right can also sort by name, import a local `.agtheme`, import a theme folder, or open the plugin folder.
- **Install** checks the SHA-256 and installs it locally. **Apply Now** turns it on. In Antigravity App, press `⌘R` / `Ctrl+R` to reload the window and see the new wallpaper. The **Installed** tab updates a theme that has a new version, uninstalls an old one, or manages several at once.
- **It follows the host layout.** When you change **contrast** (Default / Strong) or **conversation width** (default / wide) in Antigravity App, Studio updates the wallpaper opacity and the margins of a fluid wallpaper on the themes you have installed. You do not reinstall them.
- The **creator board** at the top ranks community contributors and the people who maintain the project, by community points. Click a creator and you only see their themes. If you made one, **Submit Theme** opens a PR to put it on the list.

### Your own picture, or a small color change

**New Theme** at the top right, or **preview and edit** on a theme you already have, opens the theme workshop:

- Adjust the background, text, accent, code colors, and wallpaper opacity on the stage. The stage switches among **home**, **chat and code**, and **day and night**, and it can preview high contrast. Contrast is checked against WCAG as you go. Undo goes back 30 steps (`⌘Z`). `⌘S` saves.
- **Use your own picture.** Drop in or pick a `PNG`, `JPG`, or `WebP` original, up to 25 MiB. It is cropped and compressed to under 4 MB. Adjust the crop, the scale, the soft focus, and the wash. **Extract Light Palette** or **Extract Dark Palette** builds a matching set of colors. **Apply Home + Soft-Blur Chat** sets both at once. A theme that only has one mode can generate the other mode. Ordinary wallpapers also accept `.svg`, `.webp`, `.png`, `.jpg`, and `.jpeg`.
- A new theme, or a derivative of a community theme, can add or replace a transparent PNG or WebP sprite, following the spec. An installed theme can be exported as `.agtheme` and handed to someone else. A theme pack is only declarative config and static images. It cannot carry a script.

### Studio's own look, and animated wallpaper previews

To the right of the **Discover / Installed** switch there is a pill with a two-tone dot and the palette name:

- Switch the main window and the tray among **System Default**, **Light Theme**, and **Dark Theme**, and among four palettes: **Pure White**, **Crimson Red**, **Emerald Green**, and **Ocean Blue**. The Studio appearance options that used to live in Settings are here now.
- **Autoplay previews** is at the bottom of that popover, off by default. With it off, move the pointer over a cover to preview that one SVG animation. Pixel-sprite animation plays in the workshop preview and in the client.

## A pet that moves with what you are doing

Install a theme that includes a `composerPet` on Antigravity App. The community sample is 小章爱划水. The **With Sprite** filter on Discover also has pixel cats, Shiba dogs, and humanoid characters. With the status bar on and expanded, a pet shows up on the top edge of the input and reacts to what you are doing:

- **Idle, and typing.** When you are idle it rests in place and blows a bubble. Start typing and it leans over to look.
- **Thinking, and working.** While the model thinks it slows down, and 1 to 3 dots light up over its head. After 15 seconds those become a "deep thinking" hint. While it calls a tool, edits a file, or runs a command, it speeds up and shows the current action. If the output rate goes over 100 tokens a second, it sprints.
- **Waiting for you, and a queue of subagents.** When it needs you to confirm, it stops and waves. If subagents are running in the background, that many tiny copies follow behind it, up to 20. An account retry or an error gets a short bubble.
- **Look, pace, and three stages.** Under **Customize → Clients → Composer Sprite → Appearance & Pace** you can watch a preview while you change **size (75%–150%)** and **walk speed (50%–200%)**. A theme that grows in stages (a calico cat, an azure dragon) lets you set the context-share thresholds for stage 1, stage 2, and stage 3. After the context is compacted, it drops back to a lower stage.

If you do not want the pet, turn **Composer Sprite** off under **Clients**. The status-bar numbers stay. If the system or Studio has **reduce motion** on, the pet stays at the edge and does not move. The pet only shows on the expanded status bar in Antigravity App. The IDE and VS Code do not have it yet.

## Clients: every add-on in one place

The second tab, **Clients**, opens with an interactive **example**. Click it to enlarge. The dialog can preview against recent real logs, and you can try a prompt rewrite there. Under that, every client extra is in one list:

- **Automatically enable HUD.** The master switch for the status bar.
- **Sidebar Quota Card.** **Content** lets you check the account pool, the host account, the host quota, the model family, and the quota window. **Save Settings** syncs that to Antigravity App.
- **Composer Sprite.** The on/off switch, and **Appearance & Pace** for size, walk speed, and the growth thresholds. Changes save on their own, after a short pause.
- **Prompt rewrite.** The model, which context is attached, a custom rewrite instruction, and the shortcut.
- **Next prompt prediction.** Its own switch, and the model that writes the suggestion.
- **Chat File Quick Menu.** The right-click that reveals, opens, or copies a file.
- **A card for each of the four clients, including the CLI.** Set a custom install path and launch arguments, preview each item that would be injected and turn them on or off one by one, and run **Check**.
- **Session Title Generation.** At the bottom of the page, the auxiliary model used when a chat gets an AI title.

## Experiments: hidden switches in the Antigravity App

The third tab, **Experiments**, is only for an **Antigravity App that is already pointed at Studio's local proxy**. Turn a switch on and Studio injects the flag when the App fetches the official experiment config. You do not edit the low-level files yourself. If the local gateway is not running, a note at the top says so and offers **Recheck**.

- **4 groups, 28 switches.** Search by name or flag. Computer Use, Native Memory, Remote Browser Stream, and External Agent Migration can affect background tasks or storage. Studio asks for confirmation before enabling everything or a group containing these options.
- **Pause overrides** keeps your selections and custom flags. Pause and reload the client, then try restoring smaller groups. Edits made while paused update your selection. Click **Resume overrides** to apply it. **Clear selections** removes the saved list.
- Open **Change details** and click **Recheck** to compare the saved flags with changes made to the latest gateway response. Matching values are excluded from the change count. Automatic routing protection stays active during a pause and is labeled separately. This history cannot establish which flags the client used or what caused a crash.
- **Update existing scripts.** Inspect `status.last_changes` with `studioctl experiments get --json`. Use `--disable` to pause and `--enable` to resume. `--disable-all` clears the list. After reviewing the impact, run `studioctl experiments set --enable-all --confirm` to enable everything. MCP clients must send both `enable_all=true` and `confirm=true` to `studio_experiments_set`. Without confirmation, Studio returns `CONFIRMATION_REQUIRED` and leaves settings unchanged.
- **4 pinned recommendations:**
  1. **Developer Panel** (opens `Settings → Developer` on the host)
  2. **Native Localization** (follows the system language and turns on built-in UI languages, including Chinese)
  3. **Native Cross-Chat Memory** (the host's own memory across chats)
  4. **Computer Use** (the only item in the whole list marked as needing a restart)
  - In the browser and migration group, **Import Chrome Cookies** is one people use a lot.
- **How they take effect.** **Computer Use** needs you to quit Antigravity App all the way and start it again. The operating system and the host still check the system permission. Almost every other switch takes effect when you go back to Antigravity App and press `⌘R` (`Ctrl+R` on Windows and Linux) to reload the window.

---

[← Previous: The status bar, rewrite, and the next prompt](03-composer-hud.md) · [Find a chapter](README.md) · [Next: Chats from all four clients, and AI titles →](08-sessions-and-ai-titles.md)
