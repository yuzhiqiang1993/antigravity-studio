[← Previous: What is left on each account](04-accounts-and-quotas.md) · [Find a chapter](README.md) · [Next: Other models in the client you already use →](06-models-and-byok.md)

# Automatic switching, if you want it

Automatic switching across accounts is optional.

One Google account, or you just want the account the client is signed in as, and nothing else: turn the scheduling switch **off** on **Accounts**. Studio still keeps the password book, the separate browsers, models you added, usage, and the logs. Official requests go out on the account the client is signed in as. There is no handoff to another account.

When you have two or more accounts, and you do not want a 429 or an empty window to stop you in the middle of the work, turn scheduling on.

![Scheduling](../../img/en/account_pool_relay.png)

## What "on" actually does

With scheduling on, each inference request aimed at an official model hits the local gateway, and Studio picks an eligible account from the pool. You do not have to care who the client appears to be signed in as. Queries that belong to the account control plane stay on the client's own identity. They never borrow someone else's account.

The quota shown on the Antigravity App input also follows the pool. It shows the **highest effective remaining** among available accounts in the pool that have permission for that model. Only when every known account in the pool is exhausted does it send 0 and the earliest recovery time. It does not lock the input because the one account the client appears signed in as is empty.

An account is picked only if all four of these are true:

1. **It has permission for this model.** That is the exact model list in the quota snapshot. The plan name is not a guess.
2. **Quota clears the bar.** Gemini and Claude are counted apart. The snapshot has at least one real window, and every 5-hour window and weekly window that exists is not exhausted and is strictly above the switch threshold. If only a weekly number came back, only the weekly number is checked.
3. **The account is healthy and not disabled.** Not suspended, not expired, not disabled by hand on this machine.
4. **It is not cooling down.** Not in a temporary 429 cooldown, and not being avoided after a run of errors.

> A full account sometimes comes back without a reset time, or the reset moment just passed and the snapshot has not refreshed yet. That alone does not reject it.

If you have fewer than 2 accounts in total, the pool has no available member, or the only account left in the pool is the current client's own, the switch is gray and the hover says why. If you have 2 or more accounts in total, checking only one backup that is not the host, and letting that one run in its place, can still be turned on.

## Picking a strategy

Open **Configure** in the account pool and choose the strategy that fits your work. Try **Sticky Session** for long conversations or **Round Robin** for concurrent tasks. Review the change and save to apply it. Choosing a strategy leaves the scheduling switch, both quota thresholds, cooldown, and exclusions unchanged.

You can also switch directly from the **Strategy** menu on the scheduling bar.

- **Failover (the default).** Keep preferring the account signed in on the client that sent the request. When that primary misses the bar, or is rate limited, a backup takes over, in reset order. When that backup misses the bar, the next one. As soon as the primary recovers, it switches back.
- **Reset First.** Spend the quota that is about to reset, so a weekly window does not expire unused. A valid weekly reset time is compared first. If that is missing, the 5-hour reset time is next. Both at 40% left: the one resetting tomorrow ranks ahead of one resetting in five days that still has 90%.
- **Sticky Session.** New conversations choose the highest-ranked eligible account based on remaining quota and reset times. Previous binding counts do not affect this choice. Later turns keep the same account when possible. That is the best shot at an upstream prompt-cache hit, and a faster first token. The gateway stores the sticky binding and the cooldown, and keeps them. A temporary reassignment because one model lacks permission does not break that same account's binding on its other models. When the bound account is rate limited or exhausted, the conversation moves to the next one.
- **Round Robin.** Requests are spread across the eligible accounts. One that has been steady lately, resets soon, and still has room gets a bit more. Useful when concurrency is high and a single account keeps getting a 429. The downside is that one conversation crosses accounts, so the cache hit is worse than Sticky Session.

### Not sure which one

| How you work | Use |
| :--- | :--- |
| One main account does the work, a few backups catch it | Failover |
| A lot of accounts, and you want weekly quota that is about to reset spent first | Reset First |
| Long chats, dozens of turns, and you care about cache hits and the first token | Sticky Session |
| High concurrency, and one account keeps getting a 429 | Round Robin |

### When every account is under the threshold

Say the threshold is 5%, and every account is down to 3%:

- **Failover / Reset First.** The line holds. The request errors. The remainder you set aside is not touched.
- **Sticky Session / Round Robin.** A floor kicks in, and whatever positive quota is left keeps being used. The backup with the most left is preferred, so the account the client is signed in as is not drained first. An account with no permission, one that is cooling down, or one already at 0% is still not picked.

Title generation, the safety review, context compression, prompt rewrite, and subagents that a conversation kicks off on the side prefer the account that conversation just used. If that one cannot take it, the current strategy picks again.

## Threshold, cooldown, and who is in the pool

- **Set separate thresholds.** On the accounts page, click **Threshold** or **Configure**. Choose the 5-hour and weekly thresholds from the two dropdowns, then click **Save Strategy**. Both default to 5%. The dropdowns also show any previously saved custom values. You can save while dispatch is off without turning it on.
- **Use one threshold for both windows.** Choose a percentage under **Set both to**, review the two values, and save. If you previously set a single threshold, both windows keep that value after the upgrade.
- **Example.** With 5-hour and weekly thresholds of 10% and 2%, balances of 12% and 8% qualify. A 5-hour balance of exactly 10% falls short. Studio checks the actual fractions returned by the provider. If the account only reports a weekly quota, only that window is checked.
- **429 cooldown, 60 seconds by default.** The choices are 15, 30, 60, 120, and 300 seconds. A 429 is a short rate limit, not an empty quota. There is also a shorter and a longer path. If the snapshot says that pool is still healthy (over 5%), a 429 cooldown is cut to at most 15 seconds. If that pool already has a window exhausted and a reset time, the cooldown runs until 5 seconds after the reset.
- **Only some accounts in the pool.** **Configure · N accounts**, then check the ones you want. An expired sign-in, a suspended service, or a disabled account is gray and cannot be checked. **Select All / Deselect All** only affect the current filter. To let only accounts tagged "company" into the pool: **Deselect All**, filter to that tag, **Select All**, save.

## This is not Switch Account

These two get mixed up. With scheduling on, you mostly do not switch the signed-in account by hand.

| | Account pool | Switch Account |
| :--- | :--- | :--- |
| What changes | Whose credentials this one request uses | The login saved on the client |
| Restart | No. Each request picks immediately | Hot switch by default, no restart. Restart only if you check it |
| After you quit Studio | Back to the original signed-in account, direct | The client stays on the new account |

![Switch the signed-in account](../../img/en/account_switch.png)

When you do want the client itself on a different account (scheduling is off and you want a fixed account, or you plan to use the client without Studio), open **Switch Account** on that card's menu, or the switch icon on the bottom bar of the card.

- **Hot switch is the default. The client is not restarted.** The dialog sees which clients are running. App, IDE, and VS Code leave restart unchecked. **Switch Account** rewrites the saved login.
- **Restart only if you need it.** If a running app did not pick up the new account, check that app and click **Switch & Restart**. A client that is not open is not launched. Checking VS Code quits and reopens the whole window, not just the extension. Save your work first. The CLI is not killed. After the credentials are written, quit the CLI in the terminal and open it again yourself.
- **An old grant is blocked.** If the target account is still on an older authorization that lacks the newer AI Code permission, the dialog stops and tells you to sign in again. That avoids a switch that immediately drops the login.

---

[← Previous: What is left on each account](04-accounts-and-quotas.md) · [Find a chapter](README.md) · [Next: Other models in the client you already use →](06-models-and-byok.md)
