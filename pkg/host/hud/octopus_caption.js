  function isSubagentThinking(item) {
    if (!item) return false;
    var kind = String(pick(item, "action_kind", "actionKind") || "").trim().toLowerCase();
    if (kind === "thinking") return true;
    if (kind) return false;
    var label = String(pick(item, "action_label", "actionLabel") || "").trim();
    return label === "模型思考" || label === "思考" || label === "思考中" || label === "Thinking";
  }

  function isSubagentTool(item) {
    if (!item) return false;
    var kind = String(pick(item, "action_kind", "actionKind") || "").trim().toLowerCase();
    return kind === "tool_call" || kind === "local_tool" || kind === "wait_confirm" || kind === "background_task";
  }

  function octopusActiveSubagents(metrics) {
    var sub = pick(metrics, "subagents");
    if (!sub) return { count: 0, items: [], allThinking: false };
    var activeCount = Math.max(0, numVal(pick(sub, "active_count", "activeCount"), 0));
    var items = Array.isArray(sub.items) ? sub.items : [];
    var live = [];
    for (var i = 0; i < items.length; i++) {
      if (items[i] && items[i].status === "streaming") live.push(items[i]);
    }
    if (activeCount <= 0 || (items.length > 0 && live.length === 0)) return { count: 0, items: [], allThinking: false };
    var allThinking = live.length > 0;
    for (var j = 0; j < live.length; j++) {
      if (!isSubagentThinking(live[j])) { allThinking = false; break; }
    }
    return { count: live.length > 0 ? live.length : activeCount, items: live, allThinking: allThinking };
  }

  function octopusShortTarget(raw) {
    var text = String(raw || "").replace(/\s+/g, " ").trim();
    if (!text) return "";
    if (/^https?:\/\//i.test(text)) {
      text = text.replace(/^https?:\/\//i, "").split(/[/?#]/)[0] || text;
    } else if (text.indexOf(" ") < 0 && (text.indexOf("/") >= 0 || text.indexOf("\\") >= 0)) {
      text = compactSubagentTarget(text);
    }
    return text.length > 18 ? text.slice(0, 17) + "…" : text;
  }

  function octopusJoinDetail(label, target) {
    var cleanLabel = String(label || "").trim();
    var shortTarget = octopusShortTarget(target);
    if (!shortTarget || !cleanLabel || cleanLabel.toLowerCase() === shortTarget.toLowerCase()) return cleanLabel;
    return cleanLabel + " · " + shortTarget;
  }

  var OCTOPUS_ERROR_KEYS = {
    quota_exhausted: ["errQuota", "octopusErrQuota"],
    rate_limited: ["errRate", "octopusErrRate"],
    context_overflow: ["errCtx", "octopusErrCtx"],
    auth_error: ["errAuth", "octopusErrAuth"],
    service_unavailable: ["errBusy", "octopusErrBusy"],
    network_error: ["errNet", "octopusErrNet"],
    error: ["errGeneric", "octopusErrGeneric"]
  };

  function octopusReplyProfile(perf) {
    var fallback = Boolean(pick(perf, "tps_fallback_used", "tpsFallbackUsed"));
    var tps = fallback ? 0 : numVal(pick(perf, "tokens_per_second", "tokensPerSecond", "tps"), 0);
    if (tps <= 0) return { rate: 1.45, turbo: false, text: "" };
    var est = Boolean(pick(perf, "tps_estimated", "tpsEstimated"));
    var fmt = (est ? "≈" : "") + formatCompactTps(tps);
    if (tps >= 100) return { rate: 2.15, turbo: true, text: petCaption("replyTurbo", "octopusReplyTurbo", { tps: fmt }) };
    if (tps >= 35) return { rate: 1.55, turbo: false, text: petCaption("replySpeed", "octopusReplySpeed", { tps: fmt }) };
    return { rate: 1.15, turbo: false, text: petCaption("replySpeed", "octopusReplySpeed", { tps: fmt }) };
  }

  function octopusCaptionState(pet, perf, routing, subs) {
    var activity = pet.activity;
    var stageUpText = pet.stageUpTimer && petCaption("stageUp");
    if (!activity) {
      if (pet.alertKeys) return { text: petCaption(pet.alertKeys[0], pet.alertKeys[1]), sub: "", idea: false, tone: "danger" };
      if (stageUpText) return { text: stageUpText, sub: "", idea: true, tone: "" };
      if (pet.tapTimer && pet.tapText) return { text: pet.tapText, sub: "", idea: false, tone: "" };
      if (pet.typingTimer) return { text: petCaption("typing", "octopusTyping"), sub: "", idea: false, tone: "" };
      if (pet.greetTimer) return { text: petCaption("greet", "octopusGreet"), sub: "", idea: false, tone: "" };
      return { text: petCaption("sleep"), sub: "", idea: false, tone: "" };
    }
    var badge = subs.count > 0 ? tHud("octopusSubagentBadge", { count: subs.count }) : "";
    if (activity === "wait") {
      var waitTarget = octopusShortTarget(pick(perf, "action_target", "actionTarget"));
      var waitBase = petCaption("waitConfirm", "octopusWaitConfirm");
      var waitText = waitTarget ? waitBase.replace(/[！!]$/, "") + " · " + waitTarget : waitBase;
      return { text: waitText, sub: badge, idea: false, tone: "warn" };
    }
    if (stageUpText) return { text: stageUpText, sub: badge, idea: true, tone: "" };
    if (pet.tapTimer && pet.tapText) return { text: pet.tapText, sub: badge, idea: false, tone: "" };
    if (activity === "think") {
      var sec = octopusThinkingElapsedSec(pet, perf);
      var thinkText = sec >= 15 ? petCaption("deepThinking", "octopusDeepThink", { sec: sec }) : petCaption("thinking", "octopusThinking");
      return { text: thinkText, sub: badge, idea: false, tone: "" };
    }
    if (pet.ideaTimer) return { text: petCaption("idea", "octopusIdea"), sub: badge, idea: true, tone: "" };
    if (activity === "subagent") {
      if (subs.count > 1) {
        var multiText = tHud("octopusSubagentParallel", { count: subs.count });
        return { text: subs.allThinking ? multiText + " · " + petCaption("thinking", "octopusThinking") : multiText, sub: "", idea: false, tone: "" };
      }
      var first = subs.items[0];
      if (subs.allThinking) return { text: tHud("octopusSubagentSingle") + " · " + petCaption("thinking", "octopusThinking"), sub: "", idea: false, tone: "" };
      var subAction = first ? String(pick(first, "action_label", "actionLabel") || "").trim() : "";
      var subTarget = first ? pick(first, "action_target", "actionTarget") : "";
      var subRole = first ? String(pick(first, "role") || "").trim() : "";
      var detail = subAction && subAction !== tHud("running") && subAction !== "运行中" && subAction !== "Running"
        ? octopusJoinDetail(subAction, subTarget) : octopusShortTarget(subRole);
      var text = detail ? tHud("octopusSubagentSingle") + " · " + detail : tHud("octopusSubagentRunning");
      return { text: text, sub: "", idea: false, tone: "" };
    }
    var status = pick(perf, "status");
    var kind = pick(perf, "action_kind", "actionKind");
    var label = String(pick(perf, "action_label", "actionLabel") || "").trim();
    var target = pick(perf, "action_target", "actionTarget");
    var isRelayed = Boolean(pick(routing, "is_relayed", "isRelayed"));
    var retryCount = numVal(pick(routing, "retry_count", "retryCount"), 0);
    if (activity === "tool") {
      return { text: octopusJoinDetail(label || petCaption("toolFallback", "octopusToolFallback"), target), sub: badge, idea: false, tone: "" };
    }
    if (activity === "reply") {
      if (pet.replyText) return { text: pet.replyText, sub: badge, idea: false, tone: "" };
      var replyLabel = label && label !== tHud("replying") && label !== "生成回复" && label !== "Replying"
        ? octopusJoinDetail(label, target) : petCaption("replying", "octopusReplying");
      return { text: replyLabel, sub: badge, idea: false, tone: "" };
    }
    if (kind === "compression_task") return { text: petCaption("compacting", "octopusCompacting"), sub: badge, idea: false, tone: "" };
    if (status === "retrying" || kind === "retrying") {
      var retryText = isRelayed || retryCount > 0 ? petCaption("switching", "octopusSwitching") : petCaption("retrying", "octopusRetrying");
      return { text: retryText, sub: badge, idea: false, tone: "warn" };
    }
    if (kind === "waiting") {
      return { text: petCaption("waiting", "octopusWaiting"), sub: badge, idea: false, tone: "" };
    }
    if (kind === "dispatching" && isRelayed && retryCount > 0) {
      return { text: petCaption("switched", "octopusSwitched"), sub: badge, idea: false, tone: "warn" };
    }
    return { text: octopusJoinDetail(label || petCaption("working", "octopusWorking"), target), sub: badge, idea: false, tone: "" };
  }

  function renderOctopusSquad(pet, subs) {
    var allowed = !pet.slot || pet.slot.subagent_squad !== false;
    var visible = allowed ? Math.min(20, Math.max(0, subs.count)) : 0;
    while (pet.squad.children.length > visible) pet.squad.removeChild(pet.squad.children[pet.squad.children.length - 1]);
    while (pet.squad.children.length < visible) pet.squad.appendChild(el("span", "agy-studio-octo-mini"));
    setClassFlag(pet.squad, "is-crowd", visible >= 5);
    var subSkins = Array.isArray(pet.subSkins) ? pet.subSkins : [];
    for (var i = 0; i < visible; i++) {
      var node = pet.squad.children[i];
      var item = subs.items[i];
      setClassFlag(node, "is-thinking", isSubagentThinking(item));
      setClassFlag(node, "is-tool", isSubagentTool(item));
      var subSkin = subSkins.length > 0 ? subSkins[i % subSkins.length] : null;
      var wantKey = subSkin ? subSkin.key : "";
      if (node.__subSkinKey !== wantKey) {
        node.__subSkinKey = wantKey;
        if (subSkin) {
          node.style.setProperty("--octo-sheet", 'url("' + subSkin.sprite + '")');
          node.style.setProperty("--octo-rows", String(subSkin.totalRows));
          node.style.setProperty("--octo-offset", String(subSkin.offset));
          node.setAttribute("data-sub-stage", subSkin.stageId);
        } else {
          node.style.removeProperty("--octo-sheet");
          node.style.removeProperty("--octo-rows");
          node.style.removeProperty("--octo-offset");
          node.removeAttribute("data-sub-stage");
        }
      }
    }
  }

  function applyOctopusCaption(pet, perf, routing, subs) {
    var cap = octopusCaptionState(pet, perf, routing, subs);
    setTextIfChanged(pet.captionText, cap.text);
    setTextIfChanged(pet.captionSub, cap.sub);
    pet.captionSub.hidden = !cap.sub;
    pet.caption.hidden = !cap.text && !cap.sub;
    setClassFlag(pet.lane, "is-idea", cap.idea);
    setClassFlag(pet.lane, "is-warn", cap.tone === "warn");
    setClassFlag(pet.lane, "is-danger", cap.tone === "danger");
    renderOctopusSquad(pet, subs);
  }
