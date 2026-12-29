[← Previous: Other models in the client you already use](06-models-and-byok.md) · [Find a chapter](README.md) · [Next: The status bar, rewrite, and the next prompt →](03-composer-hud.md)

# Send background work to a cheaper model

After a while you notice it. You only sent about ten messages, and the main model's quota dropped fast.

The Activity Log explains it. Behind the chat you see, the client sends its own background calls: a research subagent searching the code, a web agent driving the browser, a review agent checking the work, and **PolicyGuardian** before each terminal command. Leave them alone and they keep spending the expensive main model, or the official default quota.

**AI Policy** is how Studio, on the local gateway, tells who sent a background request and what it is for, then sends it to a model you would rather pay for. **Each change is stored as you make it and applies immediately.** There is no save button, and the client does not restart.

![Subagents and the safety review](../../img/en/settings_subagent.png)

Open **Settings → AI Policy → Auxiliary model routing** to review the settings for session titles, prompt optimization, research subagents, and tool safety review. Each button opens the relevant model picker or rule editor. Viewing or opening a setting leaves routing unchanged.

- The title and optimization shortcuts take you to the corresponding options under **Customize → Clients**.
- Research shows the enabled `role:research` rule or the global subagent fallback. An exact type rule can take priority. The model that actually handles the request also depends on availability.
- Tool safety review has its own setting. Inheriting the main model may still consume its quota. Before choosing a third-party provider, check that you can share that task’s data with it.

## How a rule is chosen

Top to bottom. The first level that matches, and whose target model is usable, is the one that runs.

```text
Custom exact type (typeName)
        ↓ not set, not enabled, target unusable,
          or set to follow the main session and the main session has not been seen yet
6 role buckets
        ↓ not set, not enabled, target unusable,
          or set to follow the main session and the main session has not been seen yet
Global fallback
        ↓ target unusable, or the main session has not been seen yet
Official default
```

Each level first checks that the model you named is still there, and that its enable switch is on. Delete a provider you added, or turn it off, and the request does not go out with a dead ID and then error. The menu marks it in red: the target model is currently disabled or missing, and the runtime falls back. The request drops to the next level and keeps going. When the gateway moves a subagent onto another model, it also retunes the thinking config for that model, so official thinking parameters are not carried over into a 400.

### The global fallback

Anything you did not single out comes here.

| Mode | What it does |
| :--- | :--- |
| Official Default | Antigravity keeps its own assignment. Only a role or an exact type you turned on is replaced |
| Follow Main Session | Whatever the main session is using, official or a provider you added, the subagent uses too. The gateway tracks at most the latest 512 main sessions. If it has not seen the main session yet, it falls back to the official default |
| Global Fixed Model | Every subagent that is not overridden on its own uses this one model |

If the main session moved to DeepSeek or another provider you added, and you do not want background subagents to keep spending Google quota, set the global fallback to **Follow Main Session**.

### Roles, and one exact type

On **Role & Exact Type Overrides**, click **Edit Rules (N)**. Off means it follows the global fallback. The first time you enable a role, if a usable candidate exists, it defaults to **Custom Model** so you can pick one.

| Role | Keywords, clearer features first | What to point it at |
| :--- | :--- | :--- |
| Image Generation | `image-generator`, `image_generator`, `image generator` | Usually leave it. Do not point it at a text-only model |
| Browser Control | `browser` | It has to see images and call tools. Before you switch, check that the target does both |
| Audit & Verify | `auditor`, `reviewer`, `challenger`, `verifier`, `spec_miner`, `checker` | A mid reasoning model is usually enough |
| Research & Explore | `research`, `investigator`, `explorer`, `search` | Lots of calls, a large context. The best one to hand to Flash, or to a cheap provider you added |
| Orchestrator / Self | exact `self`, or the name contains `orchestrator` or `coordinator` | It splits the work and coordinates. Do not drop the tier casually |
| Coding & Build | `coder`, `worker`, `updater`, `implement`, `developer` | This one edits files. Follow the main session, or leave it on the main model |

Inside one role, if you want a single subagent on its own (only `DeepCoderWorkerL0`, not every ordinary `worker`), type the exact `typeName` at the bottom of the dialog. Do not write `type:`. A duplicate is dropped. Case does not matter. Four shortcuts sit under the field: `DeepCoderWorkerL0`, `teamwork_preview_explorer`, `module-auditor`, `backend-updater`. An exact type wins over the role.

## PolicyGuardian

Before the client runs a terminal command or another sensitive action, it runs a PolicyGuardian check in the background. By default that spends official Gemini quota. Studio classifies these requests on their own, so they do not drag the main session's context and model stats off course.

Set it under **Settings → AI Policy → Tool Safety Guard Model**. It does not follow the subagent rules:

- **Official Default.** Leave the native check as it is.
- **Follow Main Session.** It uses whatever the main session uses, including a provider you added.
- **Fixed Model.** Always a cheaper model, or a local one, so the official Gemini quota is not spent on the check.

> **It will not stall the command.** If the model you configured is disabled or deleted, the request is left unrewritten. If the check was routed to a model you added and upstream errors before any result comes back, Studio falls back to the official model for that decision. The log marks the hit as `guardian:*:fallback_official`. The command is not left hanging.

## Three setups

1. **Save quota on a normal day.** Leave the global fallback on **Official Default**. **Edit Rules**, point **Research & Explore** and the tool safety check at Flash or a cheap third-party model, set **Coding & Build** to follow the main session, set **Audit & Verify** to a mid model, and leave the rest.
2. **Every official account is cooling down, and a provider you added has to carry it.** Set both the subagent global fallback and the tool safety check to **Follow Main Session**. If that provider cannot generate images, lock **Image Generation** back to the official default. After you switch the chat to that provider, the background subagents follow it and stop touching the official accounts.
3. **You have a local model.** Point **Research & Explore** at Ollama or vLLM on this machine. Before you rely on it, run `studioctl byok test <model> --tools --stream`, or have the assistant call `studio_byok_test`, and confirm the tool calls actually complete.

## Checking that it hit

Send a task that dispatches subagents. Open the row in the **Activity Log**, or expand that conversation's subagent tree in **Sessions**. Each step shows the rule that hit (`role:research`, `type:DeepCoderWorkerL0`, `global:inherit`, `guardian:custom:fallback_official`) and the model the request actually went to.

---

[← Previous: Other models in the client you already use](06-models-and-byok.md) · [Find a chapter](README.md) · [Next: The status bar, rewrite, and the next prompt →](03-composer-hud.md)
