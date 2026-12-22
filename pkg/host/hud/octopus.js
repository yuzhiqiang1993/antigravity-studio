  var OCTOPUS_LEG_DURATION = 13000;
  var OCTOPUS_HOST_START_THINK_MS = 2200;

  function clearHostStartGrace(pet) {
    if (!pet) return;
    clearTimeout(pet.hostStartTimer);
    pet.hostStartTimer = null;
    pet.hostStartGrace = false;
  }

  // 状态切换与折返时的轻量物理弹性过渡（通过 CSS class 触发，不占用 Web Animations 句柄，且减少动态效果时由 CSS 自动关闭）。
  function triggerOctopusTransition(pet, kind) {
    if (!pet || !pet.body) return;
    if (state.reduceMotion || Boolean(pet.motion && pet.motion.matches) || pet.lane.hidden) return;
    clearTimeout(pet.transTimer);
    pet.transTimer = null;
    pet.body.removeAttribute("data-trans");
    // 下一帧写入 data-trans 以稳定重触发同类型 CSS 弹性过渡，零布局同步回流。
    var apply = function () {
      if (state.octopus !== pet) return;
      pet.body.setAttribute("data-trans", kind);
      pet.transTimer = setTimeout(function () {
        pet.transTimer = null;
        if (state.octopus === pet && pet.body) pet.body.removeAttribute("data-trans");
      }, 300);
    };
    if (typeof window.requestAnimationFrame === "function") {
      window.requestAnimationFrame(apply);
    } else {
      apply();
    }
  }

  function saveOctopusProgress(pet) {
    if (!pet) return;
    var right = Boolean(pet.right);
    var time = 0;
    if (pet.trip) {
      var cur = Number(pet.trip.currentTime);
      if (Number.isFinite(cur) && cur >= 0) {
        if (cur >= OCTOPUS_LEG_DURATION) {
          right = !right;
          time = 0;
        } else {
          time = cur;
        }
      }
    } else if (pet.pendingTime > 0) {
      time = pet.pendingTime;
    } else if (state.octopusProgress && typeof state.octopusProgress.time === "number") {
      right = Boolean(state.octopusProgress.right);
      time = state.octopusProgress.time;
    }
    state.octopusProgress = { right: right, time: time };
  }

  function removeOctopus(clearProgress) {
    var pet = state.octopus;
    if (clearProgress) {
      state.octopusProgress = null;
    } else if (pet) {
      saveOctopusProgress(pet);
    }
    if (!pet) return;
    state.octopus = null;
    clearTimeout(pet.typingTimer);
    clearTimeout(pet.ideaTimer);
    clearTimeout(pet.alertTimer);
    clearTimeout(pet.stageUpTimer);
    clearTimeout(pet.transTimer);
    clearHostStartGrace(pet);
    clearInterval(pet.thinkTimer);
    if (pet.controls) pet.controls.disconnect();
    if (pet.trip) pet.trip.cancel();
    if (pet.resize) pet.resize.disconnect();
    if (pet.motion && pet.motion.removeEventListener) pet.motion.removeEventListener("change", syncOctopus);
    window.removeEventListener("resize", positionOctopus);
    document.removeEventListener("scroll", positionOctopus, true);
    if (pet.lane.parentNode) pet.lane.parentNode.removeChild(pet.lane);
  }

  // 切换会话时仅清空上个会话的动作、气泡、计时器与子代理，保留当前巡游位置与朝向并原地休眠。
  function resetOctopusForConversation() {
    var pet = state.octopus;
    if (!pet) return;
    clearTimeout(pet.typingTimer);
    pet.typingTimer = null;
    clearTimeout(pet.ideaTimer);
    pet.ideaTimer = null;
    pet.ideaPending = false;
    clearTimeout(pet.alertTimer);
    pet.alertTimer = null;
    pet.alertText = "";
    clearTimeout(pet.stageUpTimer);
    pet.stageUpTimer = null;
    pet.stageUpText = "";
    pet.lastStageIndex = -1;
    pet.lastStageConv = "";
    clearInterval(pet.thinkTimer);
    pet.thinkTimer = null;
    pet.thinkStartAt = 0;
    clearHostStartGrace(pet);
    pet.activity = "";
    pet.subThinking = false;
    pet.replyRate = 1.45;
    pet.replyTurbo = false;
    pet.replyText = "";
    pet.lane.setAttribute("data-result", "");
    var theme = state.topEl && state.topEl.getAttribute("data-theme");
    if (theme) applyPetSkin(pet, theme, null);
    applyOctopusCaption(pet, null, null, { count: 0, items: [], allThinking: false });
    paintOctopus(pet);
  }

  function suspendOctopus() {
    var pet = state.octopus;
    if (!pet) return;
    pet.lane.hidden = true;
    if (pet.trip && pet.trip.playState === "running") pet.trip.pause();
  }

  function observeOctopusAnchors(pet, card, top) {
    if (pet.resize) {
      pet.resize.disconnect();
      pet.resize = null;
    }
    if (typeof ResizeObserver === "function") {
      pet.resize = new ResizeObserver(positionOctopus);
      pet.resize.observe(card);
      if (top) {
        pet.resize.observe(top);
        if (top.parentElement) pet.resize.observe(top.parentElement);
      }
    }
    if (pet.controls) {
      pet.controls.disconnect();
      pet.controls = null;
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
  }

  // 宿主切分屏/打开 Diff 面板重建输入区容器时，原地重绑观察器并保留巡游动画进度与方向。
  function rebindOctopus(pet, card, top) {
    pet.card = card;
    pet.top = top;
    pet.shell = null;
    observeOctopusAnchors(pet, card, top);
    positionOctopus();
  }

  // 输入卡片外层可能裁剪子元素，复用 HUD 浮层方式，跟随真实顶栏而非窗口底边。
  function positionOctopus(event) {
    var pet = state.octopus;
    if (!pet) return;
    // 滚动消息流、代码块或侧栏不移动输入框，跳过无关重算并保持精灵可见。
    var scroller = event && event.type === "scroll" && event.target;
    if (scroller && scroller !== document && scroller !== window && typeof scroller.contains === "function" && !scroller.contains(pet.card)) {
      return;
    }
    var top = state.topEl;
    if (!pet.card.isConnected || !top || !top.isConnected) {
      suspendOctopus();
      scheduleMount();
      return;
    }
    var anchor = resolveOctopusAnchor(pet, top);
    if (anchor.shell && anchor.shell !== pet.shell && pet.resize) {
      pet.shell = anchor.shell;
      pet.resize.observe(anchor.shell);
    }
    var left = Math.max(0, Math.round(anchor.left));
    var right = Math.min(window.innerWidth, Math.round(anchor.left + anchor.width));
    var y = Math.round(anchor.top) - (anchor.shell ? 1 : 4);
    var lane = pet.lane;
    var width = right - left;
    var effSlot = pet.stage || pet.slot;
    var petSize = (effSlot && (width <= 420 ? effSlot.narrow_size : effSlot.display_size)) || (pet.slot && (width <= 420 ? pet.slot.narrow_size : pet.slot.display_size)) || (width <= 420 ? 36 : 44);
    var laneHeight = Math.max(68, petSize + 24);
    lane.hidden = Boolean(width < 144 || y < laneHeight || y >= (window.innerHeight || Infinity) || anchor.height <= 0);
    if (!lane.hidden) {
      lane.style.left = left + "px";
      lane.style.width = width + "px";
      lane.style.height = laneHeight + "px";
      lane.style.top = (y - laneHeight) + "px";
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
    var saved = state.octopusProgress;
    var pet = state.octopus = {
      lane: lane, track: track, body: body, card: card, top: state.topEl, squad: squad,
      caption: caption, captionText: captionText, captionSub: captionSub, activity: "",
      right: saved ? Boolean(saved.right) : true,
      pendingTime: saved && saved.time > 0 ? saved.time : 0,
      motion: typeof window.matchMedia === "function" ? window.matchMedia("(prefers-reduced-motion: reduce)") : null
    };
    state.octopusProgress = null;
    lane.setAttribute("data-direction", pet.right ? "right" : "left");
    document.body.appendChild(lane);
    if (pet.motion && pet.motion.addEventListener) pet.motion.addEventListener("change", syncOctopus);
    observeOctopusAnchors(pet, card, state.topEl);
    window.addEventListener("resize", positionOctopus);
    document.addEventListener("scroll", positionOctopus, true);
    positionOctopus();
    return pet;
  }

  // 轨道宽度扣掉一个精灵，百分比位移可在窗口缩放时保留行程。每段仅在折返时执行 JS。
  function startOctopusLeg(pet, initialTime) {
    var end = pet.right ? "translateX(100%)" : "translateX(0%)";
    var start = pet.right ? "translateX(0%)" : "translateX(100%)";
    pet.lane.setAttribute("data-direction", pet.right ? "right" : "left");
    pet.trip = pet.track.animate([{ transform: start }, { transform: end }], {
      duration: OCTOPUS_LEG_DURATION, fill: "both", easing: "cubic-bezier(.31,.17,.69,.83)"
    });
    if (initialTime > 0 && initialTime < OCTOPUS_LEG_DURATION) {
      try { pet.trip.currentTime = initialTime; } catch (_) {}
    }
    pet.pendingTime = 0;
    pet.rate = 1;
    pet.trip.onfinish = function () {
      if (pet !== state.octopus || pet.trip !== this) return;
      pet.trip.cancel();
      pet.right = !pet.right;
      startOctopusLeg(pet, 0);
      triggerOctopusTransition(pet, "turn");
      paintOctopus(pet);
    };
  }

  function paintOctopus(pet) {
    var reduced = state.reduceMotion || Boolean(pet.motion && pet.motion.matches);
    var pose = pet.activity || (pet.typingTimer ? "typing" : "sleep");
    if (reduced) {
      if (pet.trip) pet.trip.cancel();
      pet.trip = null;
      pet.pendingTime = 0;
      state.octopusProgress = null;
      pet.right = true;
      pet.lane.setAttribute("data-direction", "left");
    } else if (!pet.activity || pose === "wait" || pet.lane.hidden) {
      if (!pet.trip && pet.pendingTime > 0 && !pet.lane.hidden && typeof pet.track.animate === "function") {
        startOctopusLeg(pet, pet.pendingTime);
      }
      if (pet.trip && pet.trip.playState === "running") pet.trip.pause();
    } else if (typeof pet.track.animate === "function") {
      if (!pet.trip) startOctopusLeg(pet, pet.pendingTime);
      var slow = pose === "think" || (pose === "subagent" && pet.subThinking);
      var rate = slow ? 0.4 : pose === "reply" ? (pet.replyRate || 1.45) : 1.1;
      if (pet.rate !== rate) {
        pet.trip.updatePlaybackRate(rate);
        pet.rate = rate;
      }
      if (pet.trip.playState === "paused") pet.trip.play();
    }
    setClassFlag(pet.lane, "is-still", reduced);
    setClassFlag(pet.lane, "is-sub-think", pose === "subagent" && Boolean(pet.subThinking));
    setClassFlag(pet.lane, "is-turbo", pose === "reply" && Boolean(pet.replyTurbo));
    var prevPose = pet.lane.getAttribute("data-pose");
    if (prevPose !== pose) {
      pet.lane.setAttribute("data-pose", pose);
      if (prevPose && !reduced) {
        var transKind = prevPose === "sleep" ? "wake"
          : pose === "sleep" ? "sleep"
          : pose === "wait" ? "wait"
          : (pose === "reply" && pet.replyTurbo) ? "boost"
          : "shift";
        triggerOctopusTransition(pet, transKind);
      }
    }
  }

  function octopusInput(target) {
    var pet = state.octopus;
    if (pet.activity || !pet.card.contains(target)) return;
    var input = findComposerInput(state.observedFooter);
    if (!input || !input.contains(target)) return;
    var wasTyping = Boolean(pet.typingTimer);
    clearTimeout(pet.typingTimer);
    pet.typingTimer = hasComposerInputText(input) ? setTimeout(function () {
      pet.typingTimer = null;
      if (state.octopus === pet) syncOctopus();
    }, 1350) : null;
    if (wasTyping !== Boolean(pet.typingTimer)) syncOctopus();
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

  // 发送消息刚唤醒时，宿主停止按钮或初始分发帧常先于网关思考帧到达；
  // 先以思考慢步承接短暂空窗，避免先冲刺跑路再急刹切思考的突兀跳变。
  function resolveOctopusStartActivity(pet, rawActivity, perf, routing, subCount) {
    var status = pick(perf, "status");
    var kind = pick(perf, "action_kind", "actionKind");
    var isRelayed = Boolean(pick(routing, "is_relayed", "isRelayed"));
    var retryCount = numVal(pick(routing, "retry_count", "retryCount"), 0);
    var isStartupWalk = rawActivity === "walk" && subCount === 0 && (
      (status !== "streaming" && status !== "retrying") ||
      (kind === "dispatching" && !(isRelayed && retryCount > 0))
    );
    if (!isStartupWalk) {
      clearHostStartGrace(pet);
      return rawActivity;
    }
    if (!pet.activity) {
      clearHostStartGrace(pet);
      pet.hostStartGrace = true;
      pet.hostStartTimer = setTimeout(function () {
        pet.hostStartTimer = null;
        pet.hostStartGrace = false;
        if (state.octopus === pet) syncOctopus();
      }, OCTOPUS_HOST_START_THINK_MS);
      return "think";
    }
    return pet.hostStartGrace ? "think" : rawActivity;
  }

  function octopusReportedThinkMs(pet, perf) {
    if ((pet && pet.hostStartGrace) || pick(perf, "status") !== "streaming") return 0;
    return Math.max(0, numVal(pick(perf, "duration_ms", "durationMs"), 0));
  }

  function octopusThinkingElapsedSec(pet, perf) {
    var reportedMs = octopusReportedThinkMs(pet, perf);
    var localMs = pet.thinkStartAt ? Math.max(0, Date.now() - pet.thinkStartAt) : 0;
    return Math.floor(Math.max(reportedMs, localMs) / 1000);
  }

  function octopusCaptionState(pet, perf, routing, subs) {
    var activity = pet.activity;
    if (!activity) {
      if (pet.alertText) return { text: pet.alertText, sub: "", idea: false, tone: "danger" };
      if (pet.stageUpText) return { text: pet.stageUpText, sub: "", idea: true, tone: "" };
      var idleText = pet.typingTimer ? petCaption("typing", "octopusTyping") : petCaption("sleep");
      return { text: idleText, sub: "", idea: false, tone: "" };
    }
    var badge = subs.count > 0 ? tHud("octopusSubagentBadge", { count: subs.count }) : "";
    if (activity === "wait") {
      var waitTarget = octopusShortTarget(pick(perf, "action_target", "actionTarget"));
      var waitBase = petCaption("waitConfirm", "octopusWaitConfirm");
      var waitText = waitTarget ? waitBase.replace(/[！!]$/, "") + " · " + waitTarget : waitBase;
      return { text: waitText, sub: badge, idea: false, tone: "warn" };
    }
    if (pet.stageUpText) return { text: pet.stageUpText, sub: badge, idea: true, tone: "" };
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

  function applyOctopusActivityChange(pet, activity, subThinking, isThinking, perf) {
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
      pet.thinkStartAt = Date.now() - octopusReportedThinkMs(pet, perf);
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
      pet.ideaPending = isThinking && !pet.hostStartGrace;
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

  function syncOctopus() {
    var top = state.topEl;
    var theme = top && top.getAttribute("data-theme");
    if (!state.octopusMode || (state.octopusMode !== "both" && state.octopusMode !== theme) ||
        state.unmounted || document.hidden || state.topCollapsed || !top || !top.isConnected || !document.body) {
      removeOctopus(!state.octopusMode || state.unmounted);
      return;
    }
    var card = findComposerCard(state.observedFooter);
    if (!card || !card.isConnected) return removeOctopus();
    var pet = state.octopus;
    if (pet && !pet.lane.isConnected) {
      removeOctopus();
      pet = null;
    }
    if (pet && (pet.card !== card || pet.top !== top)) {
      rebindOctopus(pet, card, top);
    } else if (pet && pet.lane.hidden) {
      positionOctopus();
    }
    pet = state.octopus || mountOctopus(card);
    if (pet.lane.getAttribute("data-theme") !== theme) pet.lane.setAttribute("data-theme", theme);
    var prevSkin = pet.skinKey;
    applyPetSkin(pet, theme, state.metrics);
    if (prevSkin !== pet.skinKey && !pet.lane.hidden) positionOctopus();
    var isEmpty = pick(state.metrics, "source_kind", "sourceKind") === "empty";
    var perf = isEmpty ? null : pick(state.metrics, "performance", "metrics");
    var routing = isEmpty ? null : pick(state.metrics, "routing");
    var subs = isEmpty ? { count: 0, items: [], allThinking: false } : octopusActiveSubagents(state.metrics);
    // 顶栏已汇总当前会话的网关、宿主和活跃子代理。结果提示与休眠同时显示。
    var rawActivity = octopusActivity(perf, state.lastHostRunning || top.classList.contains("is-streaming"), subs.count);
    var wasHostStartGrace = Boolean(pet.hostStartGrace);
    var activity = resolveOctopusStartActivity(pet, rawActivity, perf, routing, subs.count);
    var subThinking = activity === "subagent" && subs.allThinking;
    var isThinking = activity === "think" || subThinking;
    var reply = activity === "reply" ? octopusReplyProfile(perf) : { rate: 1.45, turbo: false, text: "" };
    pet.replyRate = reply.rate;
    pet.replyTurbo = reply.turbo;
    pet.replyText = reply.text;
    if (pet.activity !== activity || Boolean(pet.subThinking) !== subThinking) {
      applyOctopusActivityChange(pet, activity, subThinking, isThinking, perf);
    } else if (wasHostStartGrace && !pet.hostStartGrace && isThinking) {
      pet.ideaPending = true;
      var confirmedMs = octopusReportedThinkMs(pet, perf);
      if (confirmedMs > 0) {
        var serverStart = Date.now() - confirmedMs;
        pet.thinkStartAt = pet.thinkStartAt ? Math.min(pet.thinkStartAt, serverStart) : serverStart;
      }
    }
    applyOctopusCaption(pet, perf, routing, subs);
    paintOctopus(pet);
  }
