[← Previous: Chats from all four clients, and AI titles](08-sessions-and-ai-titles.md) · [Find a chapter](README.md) · [Next: Settings, shortcuts, the network, and fixes →](10-settings-tray-and-faq.md)

# What it cost, and why a request failed

Two jobs. **Usage** is where you see what you spent. **Activity Log** is where you see why one request was slow, switched accounts, or failed.

Every number comes from requests recorded on this machine. The money on the page is an estimate from the rate table. What Google or the provider actually bills is on their invoice.

## Usage: where the money and the quota went

![Usage](../../img/en/usage_statistics.png)

The top of the page switches between **Usage Overview** and **Plan Value**. The toolbar has **today / 1 day / 7 days / 14 days / 30 days**, or a custom range down to the minute. **End time follows now** keeps the window moving. Search by a model keyword (search `claude`, then select every match), filter by more than one client, and set an auto refresh of its own. The default is 1 minute. You can turn it off, or use 5 seconds, 10 seconds, 30 seconds, or 1 minute.

Two summary cards sit side by side:

- **Cost, the dark card on the left.** The corner switches the main currency between yuan `¥` and dollars `$`. A Chinese UI starts on `¥`. You get the estimated total, the same total in the other currency, the average per call, **how much the cache saved**, and how much of the usage has a price. If some models have no price, you see how many, plus a shortcut to set the rate.
- **The summary card on the right.** Four numbers on top: **total tokens** (and the average per call), **cache hit rate**, **calls / sessions** (and the average calls per session), and **total output** (model output plus thinking, and thinking's share). Under that, the token mix: **input, cache read, model output, thinking**. When there is data, **cache write** and **unattributed** show up too.

Click any slice of that mix and the chart on the right switches to that slice, on its own scale. Click it again to leave. **Collapse empty gaps** is on. Four or more empty slots in a row fold up. **Expand the full axis** opens them again.

> If a long chat keeps showing a very low **cache read** share, the account pool is probably switching accounts and breaking the cache upstream. On [the account pool](05-account-pool-scheduling.md), switch the strategy to **Sticky Session**. That usually shows up right away.

Under the chart, three ways to read the rows. A **source** card in the corner shows which client the calls came from. Click a client and the page filters to that one.

- **Models.** Sort by cost, tokens, or calls. Expand a row for the token mix and the cache share, or click to look at that model only. Image models are recognized, and Fast on a provider you added is priced on its own.
- **Projects.** Grouped by workspace. Copy the project path, or reveal it in Finder or File Explorer. Expand a project to see the chats that cost the most.
- **Sessions.** The main chats that cost the most, up to 150. Expand a row for the token mix, or click **Open Session** to jump to Sessions.

### What the plan quota is worth

Switch to **Plan Value** at the top, or open **Plan Quota Stats** from Accounts. Pick the model pool and the plan tier. You get this machine's estimate of a **full 5-hour bucket, a full weekly bucket, a sample dialog, and a comparison with the community baseline**. **Anonymous sharing** is at the bottom of the page, on by default. Turn it off and Studio stops sending anonymous numbers. You can still read the community baseline.

- **Full quota** expresses usage at current API rates. It tells you neither your bill nor a fixed token limit. If Studio records $6 of usage while the quota drops by 20%, that sample projects to $30. Studio takes a weighted median across samples, considering the observed drop, record quality and age. A single call can count against both windows, so keep their sample totals separate.
- **Calibrating / Refining** means Studio is still gathering cleaner evidence—for example, only a small share of the quota was recorded or projected token counts vary widely across cycles. Hover over the label to see the reason for that estimate. Studio evaluates the 5-hour and weekly estimates separately. Open **Details** to compare cycles.
- **Sample range** shows the projections for two cycles, with costs and token counts each sorted from low to high. With three or more cycles, **Middle 50%** shows the central half of the estimates by weight. Future usage may fall outside that range.
- **Details** uses ≥ for the lower bound of the recorded value. Studio skips intervals with incomplete usage. It only shares new samples with complete usage and full coverage at public rates. The community table counts anonymous installations. Model percentages show cost share, while the cache bar shows token share.
- **Community Benchmarks** gives each tier its own scale. With at least 4 anonymous installs, it splits the track into Lower 25%, Middle 50%, and Upper 25% with boundary amounts; the vertical tick marks the community median, and the diamond and label show both your estimate and the zone it lands in. Smaller tiers show the full min-to-max range, and a single sample appears as one value. Compare amounts across tiers. Click a tier you have to see your estimates above.

"One week is about N full 5-hour buckets" comes from how much each window actually dropped in the same stretch of time. Say the 5-hour bucket on one account goes from 100% to 50% (50 points down) while the weekly bucket goes from 80% to 67.5% (12.5 points down). A full week is then about `50 ÷ 12.5 = 4` full 5-hour buckets. Each cycle measures net start-to-end drop to cancel transient reservation rebounds, and when three or more usable cycles exist Studio takes their weighted median for the same pool and tier. Not enough samples, and the multiple is not shown. The estimate is so you have a number in your head. Picking an account still uses the real leftover quota.

### A price for a relay alias or a local model

A relay's model alias often does not match the built-in rate table. The row then shows as unpriced, and the total cost is only a floor.

Click the configure icon on that row, or the **Unpriced** badge, or **set pricing** on the cost card. Every rule you have already saved can be added, edited, or removed from **N rules** on the toolbar of **Usage → Models**. A whole LiteLLM rate-table JSON file is loaded under **Settings → Data & Logs**, the custom rate file.

![Set a price](../../img/en/guide/usage_pricing_override.png)

- **Where it applies.** One relay alias often maps to different base models. Use **the whole binding** for that. Under the same binding, the model that actually came back can be priced very differently. Use **this response model only** for that.
- **How it is priced.**
  - **Link a catalog rate.** Pick a built-in model and use its unit price and its tiers. This is the one you will use most. After you pick it, **Copy to Custom Rates** copies those numbers over so you can nudge them.
  - **Custom rates.** Per million tokens: input, output, cache read, cache write, and thinking. Leave thinking blank and it uses the output price.
  - **Free ($0).** Everything is recorded as `$0`. Use it for Ollama on this machine, or for a free route, so those calls are not mixed in with the unpriced ones.

**Save & Recalculate** applies the new rule to old rows and to new requests. **Reset Default** puts the built-in rule back.

## Activity Log: slow, wrong, or the wrong account

![Activity Log](../../img/en/activity_logs.png)

The recent dispatch list at the bottom of Gateway Hub is this same log. **By session** groups one chat so you can expand it. **Time stream** is newest first, for hunting a failure. **Auto-scroll / pause** follows live traffic. Pages are 20, 50, or 100 rows. The top has time presets, including all time, a keyword search, and a filter with 7 dimensions: host, model, provider or route, linked session, request status, purpose, and endpoint. **Only AI Chat** is a switch at the bottom of that dialog.

The **Logs kept N days** badge in the header (7 days by default, up to 30 in Settings) opens the log database folder. **Clear Logs** on the pager at the bottom of the list deletes the history. That cannot be undone.

Each row lines up the **action, the model that actually ran, the account or provider, TTFT, total time, generation rate, cache hit rate, and context**. A robot icon is a subagent. The retry count sits next to it. A cancel the client started (499) is shown in neutral gray.

If the quota is dropping faster than you are typing, open the filter and look at **purpose**. The client also sends its own requests: context compaction, the tool safety review (**hidden in the list by default so it does not flood the page; check it under purpose when you need it**), web search, Tab completion, terminal wait detection, and automatic titles. Next-prompt prediction is counted in usage, but it is not folded into the main chat's performance numbers, and the prediction text is never stored.

> **How fast each model actually is.** Click the metric strip on the right of the second toolbar, **`TTFT · output rate · duration ↗`**. That opens **Model Speed & Latency**. Three views: rank, compare, and best, plus multi-select filters. The headline TTFT and total time are averages. The output rate is a bucketed P50. Exact per-token speed is kept apart from the `≈` estimate that includes thinking or a reply delivered in chunks. The end-to-end effective rate is in the strip's tooltip and in a single row's detail. These stats leave out failures, rate limits, cancels, and Studio's own three kinds of auxiliary calls.

## Open one row

![Request detail](../../img/en/guide/activity_detail.png)

A reply got slow, the output stuttered, the model was wrong, or it just failed. Open that row and look at three blocks:

1. **Route and the call.** **Requested model → sent to the provider → model that answered.** See if it was redirected or swapped, which account was used, which strategy, and the **account pick** (why this one, and who was left out). A request to a provider you added also shows the **tier you asked for / the tier the provider reported** (standard, Fast, or not confirmed), how many upstream turns, and why an adaptive retry happened (historical media removed, an incompatible thinking signature cleaned up, a parameter the upstream rejected removed).
2. **Where the time went.** The color bar is **before the first content**, **delivering the content**, and **wrap-up**. A stream that stutters shows how many stalls and the longest gap between chunks. Output rate and the end-to-end effective rate sit next to that.
3. **Where the error came from, and handing it to an assistant.**

The short way: on a failed row, click **Help me investigate this** and paste the read-only instruction into [an assistant that can already talk to Studio](01-getting-started.md#let-an-assistant-set-it-up). That works for `req_`, `opt_`, and `title_` rows. The instruction only carries this log id. It does not carry the chat or any secret. The assistant reads the cause and tells you how to check the next step. If you are filing a bug, you can then ask it to draft a redacted issue from that id. The bottom of the detail also has copy redacted diagnostics, save JSON, and copy the error. With developer mode on, the raw request and response preview and **Copy cURL** are available here. Next-prompt prediction still must not store a payload.

To read the error source yourself:

| Error source | What it means | First thing to do |
| :--- | :--- | :--- |
| Upstream response | Google or a third party returned 429, 403, or 500 | Read the status and the message. A 429 is usually quota or a temporary rate limit. |
| Upstream authentication | The account grant or the API key was rejected | For an official account, authorize again on Accounts. For a provider you added, check the API key. |
| Request timed out | Connecting, or waiting for the first tokens, passed the limit | Check the proxy. For a model that thinks for a long time, raise the streaming-gap timeout. |
| Upstream network | Could not connect, or the stream died halfway | Open the network status at the bottom left and run a checkup. |
| Upstream response could not be parsed | The third party's body did not parse | On Models, check the protocol and the preset. |
| Account quota and permission check | The local gateway stopped it. The request never left. | On Accounts, see if any account in the pool is still over the threshold and allowed to use the model. |
| Studio protocol adapter / inside the proxy | The local translation or the gateway itself failed | Check the protocol, or send the author a redacted error. |
| Downstream connection / request canceled | The client disconnected. Usually you pressed stop. | Normal. Leave it. |

---

[← Previous: Chats from all four clients, and AI titles](08-sessions-and-ai-titles.md) · [Find a chapter](README.md) · [Next: Settings, shortcuts, the network, and fixes →](10-settings-tray-and-faq.md)
