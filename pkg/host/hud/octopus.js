  // 主题与声明式宠物配置来自当前窗口的 get_metrics 回复。按会话广播的快照可能同时送到 IDE 和 App。
  function syncOctopusPreference(reply) {
    var petCfg = reply && reply.composer_pet;
    if (petCfg && typeof petCfg === "object") {
      if (petCfg.unchanged) {
        if (!state.composerPet || state.composerPet.hash !== petCfg.hash) {
          state.composerPet = null;
          state.petHash = "";
        }
      } else {
        state.composerPet = petCfg;
        state.petHash = petCfg.hash || "";
      }
      var petMode = (state.composerPet && state.composerPet.mode) || petCfg.mode;
      state.octopusMode = petMode === "light" || petMode === "dark" || petMode === "both" ? petMode : "";
    } else {
      state.composerPet = null;
      state.petHash = "";
      var mode = reply && reply.octopus_mode;
      state.octopusMode = mode === "light" || mode === "dark" || mode === "both" ? mode : "";
    }
    state.reduceMotion = Boolean(reply && reply.reduce_motion);
    syncOctopus();
  }

  function activePetSlot(theme) {
    var cfg = state.composerPet;
    if (!cfg) return null;
    var slot = theme === "dark" ? cfg.dark : cfg.light;
    if (!slot) return null;
    return {
      slot: slot,
      sprite: slot.sprite_data_url || cfg.shared_sprite || ""
    };
  }

  function petCaption(customKey, fallbackKey, vars) {
    var slot = state.octopus && state.octopus.slot;
    var map = slot && slot.captions;
    var lang = state.language === "en-US" ? "en" : "zh-CN";
    var tpl = (map && map[lang] && map[lang][customKey]) || (map && map.en && map.en[customKey]);
    if (!tpl) return tHud(fallbackKey, vars);
    var out = String(tpl);
    if (vars && typeof vars === "object") {
      Object.keys(vars).forEach(function (k) {
        out = out.split("{" + k + "}").join(vars[k] === undefined || vars[k] === null ? "" : String(vars[k]));
      });
    }
    return out;
  }

  function applyPetSkin(pet, theme) {
    var resolved = activePetSlot(theme);
    var slot = resolved && resolved.slot;
    pet.slot = slot || null;
    var skinKey = (state.petHash || "builtin") + "|" + theme;
    if (pet.skinKey === skinKey) return;
    pet.skinKey = skinKey;
    var style = pet.lane.style;
    var setVar = function (k, v) { if (v !== "" && v !== undefined && v !== null) style.setProperty(k, String(v)); else style.removeProperty(k); };
    var useCustom = Boolean(slot && !slot.builtin && resolved.sprite);
    setVar("--octo-sheet", useCustom ? 'url("' + resolved.sprite + '")' : "");
    var dual = !slot || slot.builtin || Boolean(slot.dual_sheet);
    setVar("--octo-rows", dual ? "8" : "4");
    setVar("--octo-offset", dual && theme === "dark" ? "-4" : "0");
    setVar("--octo-size-base", slot && slot.display_size ? slot.display_size + "px" : "");
    setVar("--octo-size-narrow", slot && slot.narrow_size ? slot.narrow_size + "px" : "");
    setVar("--octo-ground-y", slot ? slot.ground_offset_y + "%" : "");
    var pal = slot && slot.palette;
    setVar("--octo-water", pal && pal.water ? pal.water : "");
    setVar("--octo-glint", pal && pal.glint ? pal.glint : "");
    setVar("--octo-paper", pal && pal.paper ? pal.paper : "");
    setVar("--octo-ink", pal && pal.ink ? pal.ink : "");
    setClassFlag(pet.lane, "is-smooth", Boolean(slot && slot.rendering === "auto"));
    setClassFlag(pet.lane, "is-face-right", Boolean(slot && slot.facing === "right"));
    setClassFlag(pet.lane, "no-ripple", Boolean(slot && slot.ripple === false));
    setClassFlag(pet.lane, "no-bubbles", Boolean(slot && slot.bubbles === false));
  }

  function syncOctopusTheme(theme, accent) {
    var key = theme + "|" + accent;
    var changed = state.octopusThemeKey && state.octopusThemeKey !== key;
    state.octopusThemeKey = key;
    if (changed && state.metrics) {
      // 同一明暗模式下也可能改选其他预设，生成期间普通指标轮询会暂停。
      syncOctopusPreference(null);
      requestMetrics(true);
    } else if (state.octopusMode) {
      syncOctopus();
      positionOctopus();
    }
  }

  function removeOctopus() {
    var pet = state.octopus;
    if (!pet) return;
    state.octopus = null;
    clearTimeout(pet.typingTimer);
    clearTimeout(pet.ideaTimer);
    clearTimeout(pet.alertTimer);
    clearInterval(pet.thinkTimer);
    if (pet.controls) pet.controls.disconnect();
    if (pet.trip) pet.trip.cancel();
    if (pet.resize) pet.resize.disconnect();
    if (pet.motion && pet.motion.removeEventListener) pet.motion.removeEventListener("change", syncOctopus);
    window.removeEventListener("resize", positionOctopus);
    document.removeEventListener("scroll", positionOctopus, true);
    if (pet.lane.parentNode) pet.lane.parentNode.removeChild(pet.lane);
  }

  // 输入卡片外层可能裁剪子元素，复用 HUD 浮层方式，跟随真实顶栏而非窗口底边。
  function positionOctopus(event) {
    var pet = state.octopus;
    if (!pet) return;
    // 滚动侧栏不影响输入框。向上翻阅对话时先收起，避免覆盖正在阅读的内容。
    var scroller = event && event.type === "scroll" && event.target;
    if (scroller && scroller !== pet.scroller && scroller.closest && !scroller.contains(pet.card)) {
      var view = pet.card.closest('[data-testid="conversation-view"], [data-testid="subagent-tab-conversation"], [data-testid="side-question-tab-conversation"]');
      if (!view || !view.contains(scroller) || pet.card.contains(scroller) || pet.top.contains(scroller) ||
          scroller.closest("pre, code, textarea") || scroller.scrollHeight <= scroller.clientHeight) return;
      pet.scroller = scroller;
    }
    var top = state.topEl;
    if (!pet.card.isConnected || !top || !top.isConnected) {
      removeOctopus();
      return;
    }
    var rect = (top.classList.contains("is-empty") ? pet.card : top).getBoundingClientRect();
    var left = Math.max(0, Math.round(rect.left));
    var right = Math.min(window.innerWidth, Math.round(rect.left + rect.width));
    var y = Math.round(rect.top) - 4;
    var lane = pet.lane;
    var history = pet.scroller;
    var reading = history && history.isConnected && history.scrollHeight - history.clientHeight - history.scrollTop > 8;
    lane.hidden = Boolean(reading || right - left < 144 || y < 68 || y >= (window.innerHeight || Infinity) || rect.height <= 0);
    if (!lane.hidden) {
      lane.style.left = left + "px";
      lane.style.width = (right - left) + "px";
      lane.style.top = (y - 68) + "px";
    }
    paintOctopus(pet);
  }

  function mountOctopus(card) {
    var lane = el("div", "agy-studio-octo");
    lane.setAttribute("aria-hidden", "true");
    lane.setAttribute("data-studio-hud-portal", "1");
    var track = el("div", "agy-studio-octo-track");
    var body = el("div", "agy-studio-octo-body");
    body.appendChild(el("span", "agy-studio-octo-sprite"));
    var squad = body.appendChild(el("span", "agy-studio-octo-squad"));
    body.appendChild(el("span", "agy-studio-octo-signal"));
    var caption = body.appendChild(el("span", "agy-studio-octo-caption"));
    caption.hidden = true;
    var captionText = caption.appendChild(el("span", "agy-studio-octo-caption-text"));
    var captionSub = caption.appendChild(el("span", "agy-studio-octo-caption-sub"));
    track.appendChild(body);
    lane.appendChild(track);
    var pet = state.octopus = {
      lane: lane, track: track, card: card, top: state.topEl, squad: squad,
      caption: caption, captionText: captionText, captionSub: captionSub, activity: "", right: true,
      motion: typeof window.matchMedia === "function" ? window.matchMedia("(prefers-reduced-motion: reduce)") : null
    };
    document.body.appendChild(lane);
    if (pet.motion && pet.motion.addEventListener) pet.motion.addEventListener("change", syncOctopus);
    if (typeof ResizeObserver === "function") {
      pet.resize = new ResizeObserver(positionOctopus);
      pet.resize.observe(card);
      pet.resize.observe(state.topEl);
      pet.resize.observe(state.topEl.parentElement);
    }
    // 宿主可能复用同一个发送按钮，只改属性。只在章鱼挂载时跟踪输入区控件。
    if (typeof MutationObserver === "function") {
      pet.controls = new MutationObserver(function (changes) {
        if (pet !== state.octopus) return;
        if (changes.some(function (change) {
          var node = change.target;
          return !state.hudEl.contains(node) && !pet.top.contains(node) && !node.closest('[contenteditable="true"], textarea');
        })) checkHostRunning(state.observedFooter, state.lastConversationId);
      });
      pet.controls.observe(card, {
        subtree: true, childList: true, attributes: true,
        attributeFilter: ["aria-label", "title", "data-testid", "data-tooltip-id", "disabled", "hidden", "class", "style"]
      });
    }
    window.addEventListener("resize", positionOctopus);
    document.addEventListener("scroll", positionOctopus, true);
    positionOctopus();
    return pet;
  }

  // 轨道宽度扣掉一个精灵，百分比位移可在窗口缩放时保留行程。每段仅在折返时执行 JS。
  function startOctopusLeg(pet) {
    var end = pet.right ? "translateX(100%)" : "translateX(0%)";
    var start = pet.right ? "translateX(0%)" : "translateX(100%)";
    pet.lane.setAttribute("data-direction", pet.right ? "right" : "left");
    pet.trip = pet.track.animate([{ transform: start }, { transform: end }], {
      duration: 10400, fill: "both", easing: "cubic-bezier(.31,.17,.69,.83)"
    });
    pet.rate = 1;
    pet.trip.onfinish = function () {
      if (pet !== state.octopus || pet.trip !== this) return;
      pet.trip.cancel();
      pet.right = !pet.right;
      startOctopusLeg(pet);
      paintOctopus(pet);
    };
  }

  function paintOctopus(pet) {
    var reduced = state.reduceMotion || Boolean(pet.motion && pet.motion.matches);
    var pose = pet.activity || (pet.typingTimer ? "typing" : "sleep");
    if (reduced) {
      if (pet.trip) pet.trip.cancel();
      pet.trip = null;
      pet.right = true;
      pet.lane.setAttribute("data-direction", "left");
    } else if (!pet.activity || pose === "wait" || pet.lane.hidden) {
      if (pet.trip && pet.trip.playState === "running") pet.trip.pause();
    } else if (typeof pet.track.animate === "function") {
      if (!pet.trip) startOctopusLeg(pet);
      var slow = pose === "think" || (pose === "subagent" && pet.subThinking);
      var rate = slow ? 0.55 : pose === "reply" ? (pet.replyRate || 1.45) : 1.1;
      if (pet.rate !== rate) {
        pet.trip.updatePlaybackRate(rate);
        pet.rate = rate;
      }
      if (pet.trip.playState === "paused") pet.trip.play();
    }
    setClassFlag(pet.lane, "is-still", reduced);
    setClassFlag(pet.lane, "is-sub-think", pose === "subagent" && Boolean(pet.subThinking));
    setClassFlag(pet.lane, "is-turbo", pose === "reply" && Boolean(pet.replyTurbo));
    if (pet.lane.getAttribute("data-pose") !== pose) pet.lane.setAttribute("data-pose", pose);
  }

  function octopusInput(target) {
    var pet = state.octopus;
    if (pet.activity || !pet.card.contains(target)) return;
    var input = findComposerInput(state.observedFooter);
    if (!input || !input.contains(target)) return;
    clearTimeout(pet.typingTimer);
    pet.typingTimer = setTimeout(function () {
      pet.typingTimer = null;
      if (state.octopus === pet) paintOctopus(pet);
    }, 1350);
    paintOctopus(pet);
  }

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
    return kind === "tool_call" || kind === "local_tool" || kind === "background_task";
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
    var fmt = (est ? "≈" : "") + (tps >= 100 ? Math.round(tps) : tps.toFixed(1)) + " t/s";
    if (tps >= 100) return { rate: 2.15, turbo: true, text: petCaption("replyTurbo", "octopusReplyTurbo", { tps: fmt }) };
    if (tps >= 35) return { rate: 1.55, turbo: false, text: petCaption("replySpeed", "octopusReplySpeed", { tps: fmt }) };
    return { rate: 1.15, turbo: false, text: petCaption("replySpeed", "octopusReplySpeed", { tps: fmt }) };
  }

  function octopusActivity(perf, running, subCount) {
    var status = pick(perf, "status");
    if (status === "streaming") {
      var kind = pick(perf, "action_kind", "actionKind");
      var label = String(pick(perf, "action_label", "actionLabel") || "").trim();
      if (label === "等待确认" || label === "Wait Confirm") return "wait";
      if (kind === "thinking") return "think";
      if (kind === "tool_call" || kind === "local_tool" || kind === "background_task") return "tool";
      if (kind === "responding" || (!kind && pick(perf, "output_tokens", "outputTokens") > 0)) return "reply";
      return "walk";
    }
    if (status === "retrying") return "walk";
    if (subCount > 0) return "subagent";
    return running ? "walk" : "";
  }

  function octopusThinkingElapsedSec(pet, perf) {
    var reportedMs = Math.max(0, numVal(pick(perf, "duration_ms", "durationMs"), 0));
    var localMs = pet.thinkStartAt ? Math.max(0, Date.now() - pet.thinkStartAt) : 0;
    return Math.floor(Math.max(reportedMs, localMs) / 1000);
  }

  function octopusCaptionState(pet, perf, routing, subs) {
    var activity = pet.activity;
    if (!activity) {
      if (pet.alertText) return { text: pet.alertText, sub: "", idea: false, tone: "danger" };
      return { text: "", sub: "", idea: false, tone: "" };
    }
    var badge = subs.count > 0 ? tHud("octopusSubagentBadge", { count: subs.count }) : "";
    if (activity === "wait") {
      var waitTarget = octopusShortTarget(pick(perf, "action_target", "actionTarget"));
      var waitBase = petCaption("waitConfirm", "octopusWaitConfirm");
      var waitText = waitTarget ? waitBase.replace(/[！!]$/, "") + " · " + waitTarget : waitBase;
      return { text: waitText, sub: badge, idea: false, tone: "warn" };
    }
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
    if (status === "retrying") {
      var retryText = isRelayed || retryCount > 0 ? petCaption("switching", "octopusSwitching") : petCaption("retrying", "octopusRetrying");
      return { text: retryText, sub: badge, idea: false, tone: "warn" };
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
    for (var i = 0; i < visible; i++) {
      var node = pet.squad.children[i];
      var item = subs.items[i];
      setClassFlag(node, "is-thinking", isSubagentThinking(item));
      setClassFlag(node, "is-tool", isSubagentTool(item));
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

  function syncOctopus() {
    var top = state.topEl;
    var theme = top && top.getAttribute("data-theme");
    if (!state.octopusMode || (state.octopusMode !== "both" && state.octopusMode !== theme) ||
        state.unmounted || document.hidden || state.topCollapsed || !top || !top.isConnected || !document.body) {
      removeOctopus();
      return;
    }
    var card = findComposerCard(state.observedFooter);
    if (!card || !card.isConnected) return removeOctopus();
    var pet = state.octopus;
    if (pet && (!pet.lane.isConnected || pet.card !== card || pet.top !== top)) removeOctopus();
    pet = state.octopus || mountOctopus(card);
    if (pet.lane.getAttribute("data-theme") !== theme) pet.lane.setAttribute("data-theme", theme);
    applyPetSkin(pet, theme);
    var isEmpty = pick(state.metrics, "source_kind", "sourceKind") === "empty";
    var perf = isEmpty ? null : pick(state.metrics, "performance", "metrics");
    var routing = isEmpty ? null : pick(state.metrics, "routing");
    var subs = isEmpty ? { count: 0, items: [], allThinking: false } : octopusActiveSubagents(state.metrics);
    // 顶栏已汇总当前会话的网关、宿主和活跃子代理。结果提示与休眠同时显示。
    var activity = octopusActivity(perf, state.lastHostRunning || top.classList.contains("is-streaming"), subs.count);
    var subThinking = activity === "subagent" && subs.allThinking;
    var isThinking = activity === "think" || subThinking;
    var reply = activity === "reply" ? octopusReplyProfile(perf) : { rate: 1.45, turbo: false, text: "" };
    pet.replyRate = reply.rate;
    pet.replyTurbo = reply.turbo;
    pet.replyText = reply.text;
    if (pet.activity !== activity || Boolean(pet.subThinking) !== subThinking) {
      var prevActivity = pet.activity;
      clearTimeout(pet.typingTimer);
      pet.typingTimer = null;
      var status = pick(perf, "status");
      if (activity) {
        clearTimeout(pet.alertTimer);
        pet.alertTimer = null;
        pet.alertText = "";
      }
      // 长思考满 15 秒自动过渡为“深度思考 · Ns”，离开思考立即停表。
      clearInterval(pet.thinkTimer);
      pet.thinkTimer = null;
      if (activity === "think") {
        var reportedMs = Math.max(0, numVal(pick(perf, "duration_ms", "durationMs"), 0));
        pet.thinkStartAt = Date.now() - reportedMs;
        pet.thinkTimer = setInterval(function () {
          if (state.octopus === pet && pet.activity === "think") syncOctopus();
        }, 1000);
      } else {
        pet.thinkStartAt = 0;
      }
      // 思考与下一次工具调用之间可能短暂只有宿主运行信号。等实际动作到达再提示。
      if (!activity || isThinking || activity === "wait" || TOP_ALERT_KEYS[status]) {
        clearTimeout(pet.ideaTimer);
        pet.ideaTimer = null;
        pet.ideaPending = isThinking;
      } else if (pet.ideaPending && (activity === "tool" || activity === "reply" || activity === "subagent")) {
        pet.ideaPending = false;
        pet.ideaTimer = setTimeout(function () {
          pet.ideaTimer = null;
          if (state.octopus === pet) syncOctopus();
        }, 1250);
      }
      var result = "";
      if (!activity && status === "ok") result = "done";
      if (!activity && TOP_ALERT_KEYS[status] && status !== "canceled") {
        result = "error";
        if (prevActivity && OCTOPUS_ERROR_KEYS[status]) {
          pet.alertText = petCaption(OCTOPUS_ERROR_KEYS[status][0], OCTOPUS_ERROR_KEYS[status][1]);
          clearTimeout(pet.alertTimer);
          pet.alertTimer = setTimeout(function () {
            pet.alertTimer = null;
            pet.alertText = "";
            if (state.octopus === pet) syncOctopus();
          }, 4500);
        }
      }
      pet.lane.setAttribute("data-result", result);
      pet.activity = activity;
      pet.subThinking = subThinking;
    }
    applyOctopusCaption(pet, perf, routing, subs);
    paintOctopus(pet);
  }
