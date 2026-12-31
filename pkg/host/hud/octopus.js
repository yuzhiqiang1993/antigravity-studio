  var OCTOPUS_LEG_DURATION = 10400;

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
    clearTimeout(pet.poseTimer);
    clearInterval(pet.thinkTimer);
    clearOctopusReactions(pet);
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
    clearTimeout(pet.typingTimer); pet.typingTimer = null;
    clearTimeout(pet.ideaTimer); pet.ideaTimer = null; pet.ideaPending = false;
    clearTimeout(pet.alertTimer); pet.alertTimer = null; pet.alertKeys = null;
    clearTimeout(pet.stageUpTimer); pet.stageUpTimer = null;
    clearTimeout(pet.poseTimer); pet.poseTimer = null; pet.pendingPose = null;
    clearInterval(pet.thinkTimer); pet.thinkTimer = null; pet.thinkStartAt = 0;
    clearOctopusReactions(pet);
    pet.lastStageIndex = -1;
    pet.lastStageConv = "";
    pet.activity = "";
    pet.waitingPace = false;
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
    if (!pet || pet.lane.hidden) return;
    pet.lane.hidden = true;
    pet.lastBox = null;
    if (pet.trip && pet.trip.playState === "running") pet.trip.pause();
  }

  function observeOctopusAnchors(pet, card, top) {
    if (pet.resize) {
      pet.resize.disconnect();
      pet.resize = null;
    }
    pet.observed = [];
    if (typeof ResizeObserver === "function") {
      pet.resize = new ResizeObserver(positionOctopus);
      var watch = function (node) {
        if (!node || pet.observed.indexOf(node) >= 0) return;
        pet.observed.push(node);
        pet.resize.observe(node);
      };
      watch(card);
      watch(top);
      // 监听从输入卡片到 body 的祖先分栏容器：居中输入框水平平移时自身宽高不变，
      // 必须靠外层分栏宽度变化在当帧 Paint 前同步触发对齐，避免拖边框时精灵滞后闪动。
      var anc = card && card.parentElement;
      for (var depth = 0; anc && depth < 16 && anc !== document.documentElement; depth++, anc = anc.parentElement) {
        watch(anc);
        if (anc === document.body) break;
      }
      if (top && top.parentElement) watch(top.parentElement);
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
          var node = change && change.target;
          if (!node || (state.hudEl && state.hudEl.contains(node)) || (pet.top && pet.top.contains(node))) return false;
          var elem = node.nodeType === 1 ? node : node.parentElement;
          return !elem || typeof elem.closest !== "function" || !elem.closest('[contenteditable="true"], textarea');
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
    pet.lastBox = null;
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
    if (!anchor) return suspendOctopus();
    if (anchor.shell && anchor.shell !== pet.shell && pet.resize) {
      pet.shell = anchor.shell;
      if (!pet.observed || pet.observed.indexOf(anchor.shell) < 0) {
        if (!pet.observed) pet.observed = [];
        pet.observed.push(anchor.shell);
        pet.resize.observe(anchor.shell);
      }
    }
    var left = Math.max(0, Math.round(anchor.left * 2) / 2);
    var clippedLeft = Math.max(0, -anchor.left);
    var maxW = Math.max(0, (window.innerWidth || Infinity) - left);
    var width = Math.max(0, Math.min(maxW, Math.round((anchor.width - clippedLeft) * 2) / 2));
    var y = Math.round(anchor.top * 2) / 2 - (anchor.shell ? 1 : 4);
    var lane = pet.lane;
    var narrow = pet.isNarrow ? width < 436 : width <= 420;
    pet.isNarrow = narrow;
    setClassFlag(lane, "is-narrow", narrow);
    var effSizes = resolveEffectivePetSizes(pet.slot, pet.stage);
    var petSize = narrow ? (pet.effNarrowSize || effSizes.effNarrow) : (pet.effDisplaySize || effSizes.effDisplay);
    var laneHeight = Math.max(68, petSize + 24);
    var hidden = Boolean(width < 144 || y < laneHeight || y >= (window.innerHeight || Infinity) || anchor.height <= 0);
    var topPx = y - laneHeight;
    var prev = pet.lastBox;
    var visChanged = !prev || prev.hidden !== hidden || Boolean(lane.hidden) !== hidden;
    if (visChanged) lane.hidden = hidden;
    if (!hidden) {
      if (!prev || prev.hidden || prev.left !== left) lane.style.left = left + "px";
      if (!prev || prev.hidden || prev.width !== width) {
        lane.style.width = width + "px";
        if (typeof lane.style.setProperty === "function") lane.style.setProperty("--octo-lane-w", width + "px");
      }
      if (!prev || prev.hidden || prev.height !== laneHeight) lane.style.height = laneHeight + "px";
      if (!prev || prev.hidden || prev.top !== topPx) lane.style.top = topPx + "px";
    }
    var widthChanged = Boolean(prev && !prev.hidden && !hidden && prev.width !== width);
    pet.lastBox = { hidden: hidden, left: left, top: topPx, width: width, height: laneHeight };
    if (widthChanged && pet.trip && pet.trip.playState === "paused") {
      var curTime = Number(pet.trip.currentTime);
      if (Number.isFinite(curTime) && curTime >= 0) {
        try { pet.trip.currentTime = curTime; } catch (_) {}
      }
    }
    if (visChanged) paintOctopus(pet);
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
    bindOctopusInteraction(pet);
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

  function isPetPoseStationary(pet, pose) {
    var list = (pet && pet.stage && Array.isArray(pet.stage.stationary_poses))
      ? pet.stage.stationary_poses
      : (pet && pet.slot && pet.slot.stationary_poses);
    if (!Array.isArray(list) || list.length === 0) return false;
    if (pose === "subagent" && pet.subThinking) return list.indexOf("think") >= 0;
    return list.indexOf(pose) >= 0;
  }

  function isPetSteadyPace(pet) {
    return Boolean(pet && pet.slot && pet.slot.pace_mode === "steady");
  }

  function petCustomNormalSpeed(pet) {
    var raw = pet && pet.slot && typeof pet.slot.normal_speed === "number" ? pet.slot.normal_speed : 0;
    if (!Number.isFinite(raw) || raw <= 0) return 0;
    return Number(Math.max(0.25, Math.min(1.5, raw)).toFixed(2));
  }

  function petPoseDebounceMs(pet) {
    var ms = pet && pet.slot && typeof pet.slot.pose_debounce_ms === "number" ? pet.slot.pose_debounce_ms : 0;
    return ms > 0 ? Math.min(2000, Math.round(ms)) : 0;
  }

  function clearPendingPose(pet) {
    if (!pet) return;
    clearTimeout(pet.poseTimer);
    pet.poseTimer = null;
    pet.pendingPose = null;
  }

  function scheduleOctopusActivityChange(pet, activity, subThinking, isThinking, perf) {
    var debounceMs = petPoseDebounceMs(pet);
    if (debounceMs <= 0 || !pet.activity || !activity || activity === "wait") {
      clearPendingPose(pet);
      applyOctopusActivityChange(pet, activity, subThinking, isThinking, perf);
      return;
    }
    var nextKey = activity + "|" + (subThinking ? "1" : "0");
    if (pet.pendingPose && pet.pendingPose.key === nextKey) return;
    clearPendingPose(pet);
    pet.pendingPose = { key: nextKey, activity: activity, subThinking: subThinking, isThinking: isThinking };
    pet.poseTimer = setTimeout(function () {
      if (state.octopus !== pet) return;
      var pending = pet.pendingPose;
      clearPendingPose(pet);
      if (!pending) return;
      if (pet.activity !== pending.activity || Boolean(pet.subThinking) !== pending.subThinking) {
        var curEmpty = pick(state.metrics, "source_kind", "sourceKind") === "empty";
        var curPerf = curEmpty ? null : pick(state.metrics, "performance", "metrics");
        applyOctopusActivityChange(pet, pending.activity, pending.subThinking, pending.isThinking, curPerf);
        syncOctopus();
      }
    }, debounceMs);
  }

  function paintOctopus(pet) {
    var reduced = state.reduceMotion || Boolean(pet.motion && pet.motion.matches);
    var pose = pet.activity || (pet.typingTimer ? "typing" : "sleep");
    var stationary = !reduced && Boolean(pet.activity) && isPetPoseStationary(pet, pose);
    var steadyPace = isPetSteadyPace(pet);
    if (reduced) {
      if (pet.trip) pet.trip.cancel();
      pet.trip = null;
      pet.pendingTime = 0;
      state.octopusProgress = null;
      pet.right = true;
      pet.lane.setAttribute("data-direction", "left");
    } else if (!pet.activity || pose === "wait" || stationary || pet.lane.hidden) {
      if (!pet.trip && pet.pendingTime > 0 && !pet.lane.hidden && typeof pet.track.animate === "function") {
        startOctopusLeg(pet, pet.pendingTime);
      }
      if (pet.trip && pet.trip.playState === "running") pet.trip.pause();
    } else if (typeof pet.track.animate === "function") {
      if (!pet.trip) startOctopusLeg(pet, pet.pendingTime);
      var slow = pose === "think" || (pose === "subagent" && pet.subThinking);
      var customNormal = petCustomNormalSpeed(pet);
      var steadyNormal = customNormal || 0.65;
      var baseRate = slow ? 0.4 : steadyPace ? steadyNormal : pose === "reply" ? (pet.replyRate || 1.45) : (pose === "walk" && pet.waitingPace) ? 0.8 : (customNormal || 1.1);
      var speedScale = state.petSpeedScale >= 50 && state.petSpeedScale <= 200 ? state.petSpeedScale / 100 : 1;
      var rate = Number((baseRate * speedScale).toFixed(3));
      if (pet.rate !== rate) {
        pet.trip.updatePlaybackRate(rate);
        pet.rate = rate;
      }
      if (pet.trip.playState === "paused") pet.trip.play();
    }
    setClassFlag(pet.lane, "is-still", reduced);
    setClassFlag(pet.lane, "is-stationary", stationary);
    setClassFlag(pet.lane, "is-sub-think", pose === "subagent" && Boolean(pet.subThinking));
    setClassFlag(pet.lane, "is-turbo", !steadyPace && pose === "reply" && Boolean(pet.replyTurbo));
    var prevPose = pet.lane.getAttribute("data-pose");
    if (prevPose !== pose) {
      pet.lane.setAttribute("data-pose", pose);
      if (prevPose && !reduced) {
        var transKind = prevPose === "sleep" ? "wake"
          : pose === "sleep" ? "sleep"
          : pose === "wait" ? "wait"
          : (!steadyPace && pose === "reply" && pet.replyTurbo) ? "boost"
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
    var hasText = hasComposerInputText(input);
    if (hasText) clearOctopusReactions(pet);
    pet.typingTimer = hasText ? setTimeout(function () {
      pet.typingTimer = null;
      if (state.octopus === pet) syncOctopus();
    }, 1350) : null;
    if (wasTyping !== Boolean(pet.typingTimer)) syncOctopus();
  }

  function octopusActivity(perf, running, subCount) {
    var status = pick(perf, "status");
    if (status === "streaming") {
      var kind = pick(perf, "action_kind", "actionKind");
      var label = String(pick(perf, "action_label", "actionLabel") || "").trim();
      if (kind === "wait_confirm" || label === "等待确认" || label === "Wait Confirm" || label === "等待確認" || label === "確認待ち" || label === "확인 대기") return "wait";
      if (kind === "thinking") return "think";
      if (kind === "tool_call" || kind === "local_tool" || kind === "background_task") return "tool";
      if (kind === "responding" || (!kind && pick(perf, "output_tokens", "outputTokens") > 0)) return "reply";
      return "walk";
    }
    if (status === "retrying") return "walk";
    if (subCount > 0) return "subagent";
    return running ? "walk" : "";
  }

  // 仅统计真实进入思考阶段的耗时：优先使用后端上报的 action_started_at_ms，避免把等待响应/重试时间算进深度思考。
  function octopusReportedThinkMs(perf) {
    if (pick(perf, "status") !== "streaming") return 0;
    var actionStart = numVal(pick(perf, "action_started_at_ms", "actionStartedAtMs"), 0);
    if (actionStart > 0) return Math.max(0, Date.now() - actionStart);
    return Math.max(0, numVal(pick(perf, "duration_ms", "durationMs"), 0));
  }

  function octopusThinkingElapsedSec(pet, perf) {
    var reportedMs = octopusReportedThinkMs(perf);
    var localMs = pet.thinkStartAt ? Math.max(0, Date.now() - pet.thinkStartAt) : 0;
    var hasActionStart = numVal(pick(perf, "action_started_at_ms", "actionStartedAtMs"), 0) > 0;
    var elapsedMs = hasActionStart ? reportedMs : Math.max(reportedMs, localMs);
    return Math.floor(elapsedMs / 1000);
  }

  function applyOctopusActivityChange(pet, activity, subThinking, isThinking, perf) {
    var prevActivity = pet.activity;
    clearTimeout(pet.typingTimer);
    pet.typingTimer = null;
    var status = pick(perf, "status");
    if (activity) {
      clearTimeout(pet.alertTimer);
      pet.alertTimer = null;
      pet.alertKeys = null;
      clearOctopusGreet(pet);
      if (pet.lane && pet.lane.getAttribute("data-react") === "tap") {
        pet.lane.removeAttribute("data-react");
      }
    }
    // 长思考满 15 秒自动过渡为“深度思考 · Ns”，离开思考立即停表。
    clearInterval(pet.thinkTimer);
    pet.thinkTimer = null;
    if (activity === "think") {
      pet.thinkStartAt = Date.now() - octopusReportedThinkMs(perf);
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
        pet.alertKeys = OCTOPUS_ERROR_KEYS[status];
        clearTimeout(pet.alertTimer);
        pet.alertTimer = setTimeout(function () {
          pet.alertTimer = null;
          pet.alertKeys = null;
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
    var activity = octopusActivity(perf, state.lastHostRunning || top.classList.contains("is-streaming"), subs.count);
    var subThinking = activity === "subagent" && subs.allThinking;
    var isThinking = activity === "think" || subThinking;
    var actionKind = String(pick(perf, "action_kind", "actionKind") || "").trim().toLowerCase();
    pet.waitingPace = activity === "walk" && actionKind === "waiting";
    var reply = activity === "reply" ? octopusReplyProfile(perf) : { rate: 1.45, turbo: false, text: "" };
    pet.replyRate = reply.rate;
    pet.replyTurbo = reply.turbo;
    pet.replyText = reply.text;
    if (pet.activity !== activity || Boolean(pet.subThinking) !== subThinking) {
      scheduleOctopusActivityChange(pet, activity, subThinking, isThinking, perf);
    } else {
      clearPendingPose(pet);
    }
    applyOctopusCaption(pet, perf, routing, subs);
    paintOctopus(pet);
  }
