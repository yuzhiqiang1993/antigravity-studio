[← Previous: Automatic switching, if you want it](05-account-pool-scheduling.md) · [Find a chapter](README.md) · [Next: Send background work to a cheaper model →](07-subagent-routing.md)

# Other models in the client you already use

A lot of people install Studio for this. You do not switch apps. Another provider, or a model running on this machine, shows up in the model menu of Antigravity itself.

The annoying case is a long one. A hard task, a dozen turns, the context finally in place, and the official model hits a limit or runs out. Open another tool and you start the context, and the agent tools, over.

After you connect a third-party model (DeepSeek, OpenAI, Anthropic, OpenRouter, Vertex credit, and the rest) or a local one (Ollama, LM Studio, vLLM):

- It shows up in the Antigravity model menu, with a clear provider suffix, like `model name · provider`. A duplicate name gets a short code, so it does not sit in a pile with the official models.
- You can switch models in the same conversation and keep going. The context stays. Reading files, editing code, the terminal, and the other native tools keep working.
- That request spends the other provider's quota, or the compute on this machine. It does not touch the Google account's quota, and it does not go through the account pool.

> The Models page and the config also call this **BYOK** (Bring Your Own Key). Same thing.

![Models](../../img/en/model_management.png)

**Models** is on the left. The far left of the top bar is **Official models**. To the right of that, the third-party and local providers you added. At the far right, **Ask AI to Set Up** and **Add Upstream Provider**.

## Adding one

**Add Upstream Provider**, top right. Pick a preset, fill in the connection, pick the models.

![Provider presets](../../img/en/provider_presets.png)

### Pick a preset, or start blank

There are 34 built-in presets for common providers and local tools, plus the first **Custom** card, 35 in all. Official APIs, aggregator relays (OpenAI, Anthropic, Gemini, Vertex AI, DeepSeek, OpenRouter, SiliconFlow, Alibaba Bailian, Volcengine Ark, Kimi, Zhipu, New API / One API, and others), and local tools. Search by name, protocol, or domain.

The preset fills in the protocol and the default address. Four standard protocols:

| Protocol | Usually for |
| :--- | :--- |
| OpenAI · Chat Completions | Most compatible APIs, DeepSeek, OpenRouter, relays, Ollama / LM Studio / vLLM |
| OpenAI · Responses API | OpenAI's own `/v1/responses` |
| Anthropic · Messages API | Anthropic's own `/v1/messages` and compatible sites. Tool schemas and prompt-cache breakpoints are normalized. A relay that does not understand cache has the cache fields stripped, and the request is retried without them |
| Google · Gemini generateContent | Google AI Studio and Google Vertex AI |

### Address and key

The address is the root, for example `https://api.deepseek.com/v1`. A missing `https://` is filled in. `localhost` or `127.0.0.1` gets `http://`. A local model that does not need a key: leave the key empty.

### Fetch the list, and turn it on

**Fetch Model List** pulls what the provider offers. Eight or fewer come back selected. More than eight, and you check the ones you want. If there is no list API, **Configure models manually** and type the model ID.

A checked model needs a **context window** and a **max output per call**. Both are required. A missing one is marked yellow. After a multi-select, **Batch Set Context / Batch Set Max Output** takes `128K` or `1M` directly. Save, and make sure the **enable switch** at the top right of the model card is on. Go back to the client (the first connect asks you to restart once) and it is in the menu.

### Vertex credit, and a free model on this machine

**Google Vertex AI.** If you have GCP credit or a company project, pick the Vertex AI preset. Auth switches between **service account credentials (recommended)** and **API Key**. For a service account you can drop in a `.json`, click choose file, or clear the path and paste the JSON. Pasted JSON is easier to carry to another machine. The JSON has to include `type: "service_account"`, `client_email`, and `private_key`. Signing and the token exchange happen on this machine. Leave the project ID empty and it reads `project_id` from the JSON. Under the location there are shortcuts, `global (recommended) / us / eu / us-central1 / asia-northeast1`, and a preview of the real request endpoint. A new model often 404s on a single region. Leave `global`. If you only have a key and no permission to list models, type the model ID yourself.

**A local model, or a gateway on this machine.** The protocol is OpenAI · Chat Completions. A service with no auth leaves the key empty:

| Local tool | Default address |
| :--- | :--- |
| Ollama | `http://127.0.0.1:11434/v1` |
| LM Studio | `http://127.0.0.1:1234/v1` |
| vLLM | `http://127.0.0.1:8000/v1` |

Besides those three, the presets also include Magpie (`127.0.0.1:3425/v1`), CLIProxyAPI (`127.0.0.1:8317/v1`), and Sub2API (`127.0.0.1:8080/v1`).

> After a local model list comes back, fill in the context length you actually set on this machine. Otherwise the client compresses too early, on the default.

## Reasoning, Fast, and timeouts

You do not have to open a large dialog again. **Edit** on the bottom bar of the model card, or the `⋮` menu at the top right, changes it in place.

- **Reasoning.** In the edit dialog, check **Reasoning Config**. OpenAI has Low / Medium / High / Extra High / Max, plus a custom reasoning override. Anthropic has five budget levels from Low to Max, and Adaptive. Gemini checks Low / Medium / High. Open the advanced reasoning settings for a default thinking budget (`-1` dynamic, `0`, or a positive integer) and a minimum thinking budget.
- **Fast, and the Fast test.** For an OpenAI-protocol GPT chat model that supports Fast, check **Show Fast version** in the card's `⋮` menu or in **Edit**. The original model stays. Acceleration is requested only when you pick the Fast version, and its usage and cost are counted on their own. Once it is on, the bottom bar shows **Fast**. That sends one real Fast request and checks the tier. It does not quietly fall back to a lower tier, and it may be billed at the Fast rate. The result says **Fast Confirmed**, **Echoed default**, **Fast Unconfirmed**, or some other tier the upstream reported.
- **A connectivity test, and a tool-call probe.** **Ping** on the bottom bar of one card checks whether it answers. **Test All Connectivity** on the provider page tests every bound model at once. **Test all** in step 3 of editing the provider tests them one by one. Failures can be run again with **Retry Failed**. To see whether a model you added can finish two rounds of streaming tool calls (function calling), run `studioctl byok test <model> --tools --stream` in a terminal, or have an assistant that is connected to Studio run `studio_byok_test`.
- **A compatibility fallback.** If the body is too large, a thinking signature from another source errors, or upstream rejects an optional field (`reasoning_effort`, `cache_control`, `stream_options`, and the like), Studio strips it, remembers that downgrade, and retries. Fewer unexplained 400s.
- **Prompt caching on compatible gateways.** For OpenAI Chat or Responses, open **Advanced Settings** on the connection page and turn on **Send a prompt cache key to compatible gateways**. This option is off by default. Studio reuses the same `prompt_cache_key` for a given conversation, provider, and model. Pass-through requests keep any key already supplied. Cache hits depend on the gateway and its upstream. Tool restrictions and reasoning settings stay unchanged.
- **Endpoints, timeouts, and retries.** On the connection page, open **Advanced Settings (Endpoints & Timeouts)**. If the other side uses a non-standard path, fill in **Model List Endpoint (Custom)** and **Completions Endpoint (Custom)** yourself. Four timeouts and a retry:

| Setting | Default | When to change it |
| :--- | :--- | :--- |
| Connect Timeout | 30 seconds | The handshake across a border is slow |
| Stream Idle Timeout | 600 seconds | A deep-thinking model sits a long time before the next chunk (the wait between two pieces of output) |
| Request Timeout | 600 seconds | Non-streaming requests only |
| Max Retries | 2 | Metered billing, and you do not want a repeat charge: set it to `0` or `1` |

## The official models

**Official models**, far left of the top bar, is the Google list:

- It follows whatever client is current and fetches the catalog on its own. You usually leave it. If several clients are installed, or the signed-in account has thin permission and you want to see another account's models, set the source client or the source account yourself.
- Different tiers of the same model name share one card. Turn the **enable switch** at the top right off, and that model leaves the client menu. Subagent routing will not pick it either.
- If the **bottom left** of the card shows **High traffic** or **Congested**, upstream is queued and a rate limit is more likely. Switch to another model for now.

## When a long chat gets compressed

When a long conversation is about to blow the context, or you want to spend fewer input tokens, change the automatic compaction for that model. Official models and a provider you added both allow it.

Two numbers on the card, and they are not the same:

- **The physical size, such as `1M/64K`.** The model's own context cap, and the max output of one call. Official physical sizes are read-only. For a provider you added, change them in **Edit**.
- **Compaction Limit.** The **Compaction Limit** entry in the lower middle of the card. It controls how long a conversation gets before the client compresses the old history.

![Context window and compaction](../../img/en/guide/model_context_policy.png)

The row on top is the **context window capacity (`max_token_limit`)**. That is what actually decides when the client compresses. The presets are `256K / 384K / 512K / 640K / 768K / 896K`. A preset past the physical window minus the output reserve is gray. **Custom** takes `256K`, `1M`, or a percentage. On the right, the **preparation line (`token_threshold`)** tells the client where to start preparing a summary. On a normal preset the slider runs from 50K up to the working cap minus at least 128K of buffer. A very small window scales that range down. If you drag it into a mess, **Reset**.

Three limits when you change this:

1. **Compaction only. The physical cap does not move.** Save is blocked if the working cap is past the physical window minus the output reserve, or if the preparation line plus the summary's output reserve is past the working cap.
2. **The 256K cap is only Antigravity CLI in Gemini REST mode.** In that mode the working window caps at 256K (if the total window is over 40K, at least 40K is reserved for output), and the separate preparation line does not apply. Antigravity App, the IDE, VS Code, and `agy acp` go through the local gateway injection path. They are **not** under the 256K cap.
3. **The client has to restart before it takes effect.** If a client process is running when you save, the model card gets a **Restart** mark. It clears after every old client process has been restarted. If an old chat was already over the new cap, one more message after the restart triggers compaction.

> If you upgraded from `v1.28.0`, an older save of a compaction preset for a provider you added could zero the snapshot and retry defaults. Loading and saving in `v2.0.0` puts those fields back. The working cap and the preparation line you set stay.

## If something looks wrong

- **The model is not in the client menu.** Three places: the switch at the top right of the card, whether context and max output are filled in, and whether the client is still the process from before the first connect and has not been restarted. After you delete a model you added, look at [Send background work to a cheaper model](07-subagent-routing.md) in case a rule still points at it.
- **Vertex AI 404s on the first request.** The location is probably a single region. Put it back to `global`.
- **You changed the compaction limit, and a long chat still does not compress.** See if the card still says **Restart**. After a full restart of the client, send one more message in the old chat.

---

[← Previous: Automatic switching, if you want it](05-account-pool-scheduling.md) · [Find a chapter](README.md) · [Next: Send background work to a cheaper model →](07-subagent-routing.md)
