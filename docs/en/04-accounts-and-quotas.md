[← Previous: A password book, and a browser per account](12-vault-and-browsers.md) · [Find a chapter](README.md) · [Next: Automatic switching, if you want it →](05-account-pool-scheduling.md)

# What is left on each account

**Accounts** does two useful things. It keeps your Google accounts in one place and shows what is left, and it gives you a way in when a red label shows up (suspended, needs a check, wrong region). Automatic switching is the [next chapter](05-account-pool-scheduling.md).

![Accounts](../../img/en/account_quota.png)

The top bar adds, refreshes, searches, sorts, tags, and jumps to **Account management** (the password book and browser profiles). The middle is the account-pool switch and the total remaining bar. Click the `5h / week` pill on the right to expand the breakdown inside the pool. Under that, one card per account.

## Adding accounts

**Add account**, top right. Two ways in: a browser sign-in, and a batch import of tokens or JSON.

### Google sign-in in a browser, one at a time

1. Under **Auth Browser**, pick the environment. That can be the system browser, or an isolated profile you already set up.
2. Click **Open in Browser**. A new account defaults to binding itself to that environment after authorization finishes, so Studio remembers which browser belongs to this account. If you copy the authorization link and open it yourself, Studio does not bind it. That is so it does not remember the wrong environment.
3. If a proxy or a remote desktop blocks the callback and the dialog sits on **Waiting for browser authorization...**, paste the whole `http://localhost:.../auth/callback?code=...` from the address bar (or just the part after `code=`) into the box below.

When an existing account needs to sign in again, use the same Google account shown above the sign-in dialog in the browser. Signing in again in a different browser, just for that once, does not overwrite the old binding.

### Import and export, when you have a pile

You can select several files, scan a whole folder for `.json` / `.txt`, drag files into the dialog, or paste the clipboard. Four formats are recognized, and so are line-separated forms such as `email:token`:

| Format | What it is |
| :--- | :--- |
| Studio JSON | The backup Studio itself exports. Email and Refresh Token |
| CPA / CLIProxyAPI JSON | One account per file |
| Sub2API JSON | Sub2API's batch export |
| Refresh Tokens, one per line | Each line a `1//0g...` |

After it parses, you get a checklist. **Confirm import (N)** saves the ones you leave checked. If it says it could not recognize the file, a quote or a line break was usually broken while copying.

To export, open the account-export group under **More** in the top bar:

- **Copy Account Credentials...** Those 4 formats. CPA through the clipboard is limited to one account.
- **Export Account Credentials...** 3 JSON formats, saved to disk. Not the plain-text Refresh Token. For several accounts, CPA can write one file per account into a folder you pick.

What you export can sign in as that account. Do not post it in a chat, put it on a public drive, or commit it. To move it to another computer, [Backup & Sync](11-backup-and-sync.md) is the better path.

## The cards

Each card shows **Gemini** and **Claude** separately. Some accounts only return a weekly number. If both the 5-hour window and the weekly window exist, the group is unusable as soon as either one is empty. Weekly gone, and 80% still left on the 5-hour window, still means you wait for the weekly reset. To see roughly how many 5-hour slices a week works out to, open the plan-quota stats. How that multiple is worked out is in [Usage](09-usage-and-activity-logs.md).

A few things that are easy to miss:

- **Tier badge, and how the pool is weighted.** The badge separates Free, Pro, Enterprise, and Ultra `5×` / `20×`. A Pro that is Gemini-only is gray-silver, and the hover says `Pro (Gemini Only)`. A Pro that can use the newer high-tier models is gold. Click the Ultra badge to set `5×` / `20×` yourself, or go back to auto. The total remaining bar at the top weights the pool as **Free 0.25× (25%), Pro 1× (100%), Ultra 5× (500%), Ultra 20× (2000%)**.
- **Card Display.** If the card is too full, **Card Display** in the top bar changes density (**Compact / Standard**), the quota style (**Ring / Bar**), the reset time, feature models, and the account note. You can also turn modules on or off: the tier badge, scheduling and runtime, custom tags, proxy and exit, banked reset vouchers, sync time, and more. Developer mode adds **Scores**. Alerts and the core actions always stay.
- **Shortcuts on the card.** Click the email to copy it. The globe on the bottom bar opens or closes the bound browser. Right-click the card, or the `…` menu, then **Browser and proxy → Passwords**. If details are saved, or a master password is set, the password and the 2FA code open in place. Copying a password or a 2FA code clears the clipboard after 30 seconds. If nothing is saved, it jumps to the password book.
- **Tags, notes, pin, and sort.** **Manage Tags** groups them. Rename or delete, and every account updates. The note on the bottom bar is shared with the password book. After you clear it, the hint at the bottom can undo that in one click. Pin is only a mark on the page. It does not take more requests, and it is not refreshed more often. The account currently signed in, and an account that just handled a request (held at the top for 10 seconds), float up on their own. Hovering the card area freezes that reorder, so you do not click the wrong card. Sorting the list only changes the page. It does not decide which account gets the next request.

## Red labels

Open the label for the raw error and the shortcut. If the account has its own browser, appeal or verify opens that browser, not someone else's.

| Label | What happened | What to do |
| :--- | :--- | :--- |
| Service suspended | Antigravity on this account was stopped. Gmail and Drive are usually still fine | Already removed from scheduling. **Submit appeal** and follow the official flow. Do not keep refreshing or signing in again before there is a result |
| Verification required | Google wants one security check | Open the official verification link. The dialog starts **Auto-watch unlock**, rechecking every 6 seconds, up to 20 times. **Check now** any time |
| No active license | No free quota, or the subscription lapsed | Sign this account into the official client once, to confirm. An age-verification error puts **Verify age** in the dialog. Anything else needs a subscription or an admin. Signing in again does nothing |
| Region not supported | The exit node, or the region tied to the account, is not on the supported list | Switch to a node that works, then refresh. The dialog has **Check Terms country** and **Check Payments country**. If those are wrong, **Change region** |
| Sign in again | The credentials expired or were revoked | The red **Sign in again** button on the card. The bottom of the details dialog and the top of the menu have it too |
| Sync failed | The network died while fetching quota | Check the outbound proxy, then refresh once |

In `studioctl account list --json` and the MCP tool `studio_accounts_list`, `pool_member` tells you whether an account counts toward the relay pool. A region restriction or a pending verification can leave `status` at `ACTIVE` with `quota_error: "account_forbidden"` and `pool_member: false`. Check the red label before removing the account. The `excluded_from_pool` flag only indicates a manual exclusion.

## Keeping accounts in shape

### Disable an account, and Reset RT

- **Disable account.** You do not want it in the pool, and you do not want a batch or an automatic refresh to touch it, but you do not want to delete the record. Card menu, **Disable account**. It leaves scheduling and the timed refresh on this machine. You can still refresh that one card by hand. If the pool then has no usable account, or only the current client's own account is left, scheduling turns itself off. After that, the client passes through the account it is signed in as. **Enable account** any time.
- **Reset RT.** You suspect the old token leaked, or you want every past grant revoked. Card menu, **Reset RT**, then confirm. Studio first asks Google OAuth to revoke all historical Refresh Tokens for that account. It clears the local credentials only after the remote revoke is confirmed, or the token was already dead. If the network is down, it does not delete the local data by mistake.

### A proxy for one account

If you do not want a pile of accounts on one exit IP, or a few accounts have to stay in a fixed region, open **Dedicated Network Proxy** on the card menu.

![Per-account proxy](../../img/en/guide/account_proxy.png)

The default is **Inherit Global Proxy**. Switch to a dedicated proxy, pick HTTP or SOCKS5, and put only a hostname or an IP in the host. No `http://`. **Test Proxy Connectivity** first, then save. After that, token renewal, quota fetches, and chat requests for this account use only its own proxy.

### Wake an account, and start the 5-hour window early

The 5-hour window starts at the first real call of that period. You sit down at 9, send the first message at 11, and it does not reset until 4pm. Send one very short greeting at 9 to open the window, and it is full again at 2pm.

One account: **Quick Wake...** on the card menu. A batch: **More → Quick Wake** in the top bar. The scheduling config page also has a three-step wake wizard.

![Wake an account](../../img/en/guide/account_wake.png)

When you pick accounts, **Inactive 5H Only**. Waking an account that is already counting down does nothing. Check Gemini or Claude as you need. The default prompt is short, but it is a real call. **Run in Background** if you do not want to wait. The result is written back onto the card when it finishes.

### A ToS check, and a real Claude check

- **ToS availability.** Some accounts still return a quota number, but a real inference request has already been stopped under Google's ToS. On **Refresh all quotas**, or on a single-card refresh, you can check **Also check Antigravity TOS service availability**. It remembers the last choice. A suspended account defaults to checked on a single refresh, so you can see whether it was unsuspended. The probes are light inference calls, sent one after another. A suspended account is labeled **Service suspended** and removed from scheduling.
- **A real Claude permission check.** In the Claude view, click the dot on the card, or use **More → Claude Batch Screening**. The scheduling config page has its own entry too. That tests whether the account can actually keep running Claude. Two or three rounds is a good idea. The dialog on Accounts defaults to concurrency 1. The backend hard-caps global concurrency at 2, so you do not 429 the account yourself. Afterward you can sort by Claude availability.

### Using a reset voucher

When an account has a voucher you can use, the card says **Resets N**. That count is vouchers that have not expired and that upstream will let you claim. The menu shows **Claim Quota Reset**. A second confirm appears before it claims. If more than 20% is still left, there is an extra warning so you do not waste it. After the claim, that quota fills back up immediately and the cooldown inside the pool lifts. It cannot be undone. Whether you can claim, and why the control is gray, both come from upstream.

### Google links, and cleaning dead accounts

**More → Google Quick Links** collects 18 common entries (benefits and region, subscription and payment, security and authorization). An account with its own browser opens the link in that environment. With several accounts and no binding, copy the link and paste it into the right browser.

![Quick links](../../img/en/guide/account_quick_links.png)

**Clean invalid & expired accounts** removes accounts whose sync failed, that need a sign-in, or whose both tokens are empty / that have no Refresh Token and whose Access Token is already expired. An account with a valid Access Token is not deleted by mistake. The account Studio currently treats as the active primary is protected. Refresh all quotas first, so a one-off network blip is not treated as a dead account. Deleting an account in Studio does not sign the client out.

## How often quota refreshes

The clock icon in the top bar:

- On by default. An **active account** is checked every 1 minute. An **idle account** every 30 minutes.
- Active means **right now handling an official request through the Studio gateway**. When the request ends, it is idle again. Pinning it, or being signed in on the client, does not keep it on the fast refresh.
- Turn off idle auto-refresh and only active accounts are checked. Turn off the master switch and it is fully manual.
- With account-pool scheduling on, and the active interval longer than 45 seconds, an active account whose 5-hour or weekly quota sits within 10 percentage points above the switch threshold has its refresh interval pulled in to 45 seconds.
- When the main window and the tray are both hidden, and there has been no traffic for 30 minutes straight, idle background checks drop to 4× the interval (once every 2–4 hours). Idle refresh and the catalog backfill share one serial queue, 3–8 seconds apart, with jitter so they do not line up. Accounts you disabled, suspended accounts, and accounts that need a sign-in are skipped. Changing pages, or saving settings, does not reset the countdown.

---

[← Previous: A password book, and a browser per account](12-vault-and-browsers.md) · [Find a chapter](README.md) · [Next: Automatic switching, if you want it →](05-account-pool-scheduling.md)
