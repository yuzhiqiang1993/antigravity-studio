  function stopLiveDurationTimer() {
    if (state.liveDurationTimer) {
      clearInterval(state.liveDurationTimer);
      state.liveDurationTimer = null;
    }
  }

  function syncLiveDurationAnchor(perfData, reportedDurMs) {
    var convKey = state.lastConversationId || (state.metrics && pick(state.metrics, "conversation_id", "conversationId")) || "_active";
    var serverStarted = perfData ? numVal(pick(perfData, "started_at_ms", "startedAtMs"), 0) : 0;
    var sessionKey = String(convKey) + "|" + (serverStarted > 0 ? String(Math.round(serverStarted)) : "streaming");
    var now = Date.now();
    var reported = Math.max(0, numVal(reportedDurMs, 0));
    var cur = state.liveTimerAnchor;
    if (cur && cur.key === sessionKey) {
      var curElapsed = Math.max(0, now - cur.startedAtClientMs);
      if (reported > curElapsed + 300) {
        cur.startedAtClientMs = now - reported;
      }
      if (reported > cur.maxElapsedMs) {
        cur.maxElapsedMs = reported;
      }
      return;
    }
    state.liveTimerAnchor = {
      key: sessionKey,
      startedAtClientMs: now - reported,
      maxElapsedMs: reported
    };
  }

  function readCurrentLiveDurationMs() {
    var cur = state.liveTimerAnchor;
    if (!cur) {
      return 0;
    }
    var elapsed = Math.max(cur.maxElapsedMs || 0, Math.max(0, Date.now() - cur.startedAtClientMs));
    cur.maxElapsedMs = elapsed;
    return elapsed;
  }

  function renderLiveDurationTick() {
    if (state.unmounted || !state.els || !state.metrics) {
      stopLiveDurationTimer();
      return;
    }
    var perfData = pick(state.metrics, "performance", "metrics");
    if ((!perfData || pick(perfData, "status") !== "streaming") && !state.lastHostRunning) {
      stopLiveDurationTimer();
      return;
    }
    if (typeof document !== "undefined" && document.hidden) {
      return;
    }
    var e = state.els;
    var liveMs = readCurrentLiveDurationMs();
    var durText = formatLiveDurationCompact(liveMs);
    var popDurText = formatLiveDurationPopover(liveMs);
    var elapsedTitle = tHud("liveElapsed", { val: popDurText });
    setKVItem(e.durKV, durText, elapsedTitle, false);
    setClassFlag(e.durKV.val, "is-live", true);
    if (e.mxDur && e.mxDur.turn) {
      setTraceCell(e.mxDur.turn, popDurText, "", "live", elapsedTitle);
    } else {
      setTextIfChanged(e.durRow, popDurText);
    }
    var base = state.liveLatencyBase;
    if (base) {
      setTextIfChanged(e.foldSumLatency, formatFoldLatencySummary(base.hasTtft, base.ttftText, true, durText, base.hasTps, base.tpsText));
    }
  }

  function ensureLiveDurationTimer() {
    if (state.liveDurationTimer || state.unmounted) {
      return;
    }
    state.liveDurationTimer = setInterval(renderLiveDurationTick, 50);
  }

  function resetHUDToEmpty(convId) {
    stopLiveDurationTimer();
    syncOptimizeBtnForCurrentConv(state.observedFooter);
    state.liveTimerAnchor = null;
    state.liveLatencyBase = null;
    state.lastAppliedAt = 0;
    state.lastSubagentRenderKey = "";
    state.lastHostRunning = false;
    state.hudFitTier = 0;
    state.hudFitInitialized = false;
    state.pendingRenderData = null;
    if (state.rafId) {
      if (!state.rafFallback && typeof window.cancelAnimationFrame === "function") {
        window.cancelAnimationFrame(state.rafId);
      } else {
        clearTimeout(state.rafId);
      }
      state.rafId = 0;
    }
    state.metrics = {
      conversation_id: convId || "",
      optimize_model: pick(state.metrics, "optimize_model", "optimizeModel"),
      language: state.language,
      source_kind: "empty",
      source_label: convId ? tHud("syncing") : tHud("newChat"),
      context: null,
      performance: null,
      routing: null,
      subagents: null
    };
    closeAllHudPopovers();
    renderMetrics(state.metrics);
  }

  function scheduleRenderMetrics(data) {
    if (state.unmounted || !state.els || !data) {
      return;
    }
    state.pendingRenderData = data;
    if (state.rafId) {
      return;
    }
    var flush = function () {
      state.rafId = 0;
      state.rafFallback = false;
      if (state.unmounted || !state.pendingRenderData) {
        return;
      }
      var next = state.pendingRenderData;
      state.pendingRenderData = null;
      renderMetrics(next);
    };
    if (typeof window.requestAnimationFrame === "function") {
      state.rafFallback = false;
      state.rafId = window.requestAnimationFrame(flush);
    } else {
      state.rafFallback = true;
      state.rafId = setTimeout(flush, 16);
    }
  }

  function applyAlertStyle(node, status) {
    if (!node || !node.classList) {
      return;
    }
    node.classList.remove("is-live", "is-warn", "is-danger");
    if (status === "streaming") {
      node.classList.add("is-live");
    } else if (
      status === "context_overflow" ||
      status === "quota_exhausted" ||
      status === "rate_limited" ||
      status === "auth_error" ||
      status === "error"
    ) {
      node.classList.add("is-danger");
    } else if (
      status === "retrying" ||
      status === "service_unavailable" ||
      status === "network_error" ||
      status === "canceled"
    ) {
      node.classList.add("is-warn");
    }
  }

  var SOURCE_ORIGIN_LABELS = {
    "网关实时": true,
    "实时同步": true,
    "本地记录": true,
    "本地估算": true,
    "生成中": true,
    "Gateway Live": true,
    "Live Sync": true,
    "Local History": true,
    "Local Estimate": true,
    "Streaming": true
  };

  var TOP_ALERT_KEYS = {
    context_overflow: "alertContextOverflow",
    quota_exhausted: "alertQuotaExhausted",
    rate_limited: "alertRateLimited",
    auth_error: "alertAuthError",
    service_unavailable: "alertServiceUnavailable",
    network_error: "alertNetworkError",
    canceled: "alertCanceled",
    retrying: "alertRetrying",
    error: "alertError"
  };

  function resolveTopAlertLabel(status) {
    var key = TOP_ALERT_KEYS[status];
    return key ? tHud(key) : "";
  }

  var RECOVERABLE_ALERT_STATUSES = {
    rate_limited: true,
    service_unavailable: true,
    network_error: true,
    canceled: true,
    retrying: true
  };

  function isVisibleHostNode(node) {
    if (!node || !node.isConnected) {
      return false;
    }
    try {
      if (typeof node.getBoundingClientRect === "function") {
        var rect = node.getBoundingClientRect();
        if (!rect || rect.width <= 0 || rect.height <= 0) {
          return false;
        }
      }
      if (typeof window.getComputedStyle === "function") {
        var st = window.getComputedStyle(node);
        if (st && (st.display === "none" || st.visibility === "hidden" || (st.opacity !== "" && st.opacity !== undefined && Number(st.opacity) === 0))) {
          return false;
        }
      }
    } catch (_) {
      return false;
    }
    return true;
  }

  function isVividRedColor(cssColor) {
    if (!cssColor || typeof cssColor !== "string") {
      return false;
    }
    var m = cssColor.match(/rgba?\(\s*(\d+(?:\.\d+)?)\s*[,\s]\s*(\d+(?:\.\d+)?)\s*[,\s]\s*(\d+(?:\.\d+)?)/i);
    if (m) {
      var r = Number(m[1]);
      var g = Number(m[2]);
      var b = Number(m[3]);
      return r >= 170 && g <= 105 && b <= 105 && (r - g) >= 70 && (r - b) >= 70;
    }
    var srgb = cssColor.match(/color\(\s*srgb\s+([0-9.]+)\s+([0-9.]+)\s+([0-9.]+)/i);
    if (srgb) {
      var sr = Number(srgb[1]);
      var sg = Number(srgb[2]);
      var sb = Number(srgb[3]);
      return sr >= 0.65 && sg <= 0.42 && sb <= 0.42 && (sr - sg) >= 0.25 && (sr - sb) >= 0.25;
    }
    var oklch = cssColor.match(/oklch\(\s*([0-9.]+%?)\s+([0-9.]+)\s+([0-9.]+)/i);
    if (oklch) {
      var chroma = Number(oklch[2]);
      var hue = Number(oklch[3]);
      return chroma >= 0.14 && ((hue >= 10 && hue <= 42) || hue >= 345);
    }
    return false;
  }

  var NON_STOP_HOST_BTN_RE = /(?:^|[\s_-])(?:selector|model|permission|permissions|context|attach|attachment|upload|record|voice|mic|microphone|send|submit|quota|plan|credit|credits|menu|dropdown|copy|delete|remove|trash|close|dismiss|clear|warning|error|alert)(?:$|[\s_-])/i;

  function isRedStopFallbackCandidate(btn, testId, tooltipId, aria, title) {
    if (!btn) {
      return false;
    }
    var hasPopup = (btn.getAttribute("aria-haspopup") || "").trim().toLowerCase();
    if (hasPopup && hasPopup !== "false") {
      return false;
    }
    if (btn.getAttribute("aria-expanded") !== null) {
      return false;
    }
    if (
      NON_STOP_HOST_BTN_RE.test(testId) ||
      NON_STOP_HOST_BTN_RE.test(tooltipId) ||
      NON_STOP_HOST_BTN_RE.test(aria) ||
      NON_STOP_HOST_BTN_RE.test(title)
    ) {
      return false;
    }
    if (String(btn.textContent || "").trim() !== "") {
      return false;
    }
    if (typeof btn.getBoundingClientRect === "function") {
      var br = btn.getBoundingClientRect();
      if (br && (br.width > 48 || br.height > 48)) {
        return false;
      }
    }
    return true;
  }

  function detectHostComposerRunning(footer) {
    try {
      var scope = footer || findComposerFooter();
      if (!scope) {
        return false;
      }
      var card = findComposerCard(scope) || scope;
      if (!card || typeof card.querySelectorAll !== "function") {
        return false;
      }
      var buttons = card.querySelectorAll('button, [role="button"]');
      for (var i = 0; i < buttons.length; i++) {
        var btn = buttons[i];
        if (!btn || (state.hudEl && state.hudEl.contains(btn)) || (state.topEl && state.topEl.contains(btn))) {
          continue;
        }
        if (btn.disabled) {
          continue;
        }
        var testId = (btn.getAttribute("data-testid") || "").toLowerCase();
        var tooltipId = (btn.getAttribute("data-tooltip-id") || "").toLowerCase();
        var aria = (btn.getAttribute("aria-label") || "").trim();
        var title = (btn.getAttribute("title") || "").trim();
        if (
          testId.indexOf("cancel") >= 0 ||
          testId.indexOf("stop") >= 0 ||
          testId.indexOf("terminate") >= 0 ||
          tooltipId.indexOf("cancel") >= 0 ||
          tooltipId.indexOf("stop") >= 0 ||
          /(?:^|\b)(?:stop|cancel|abort|terminate|interrupt)(?:\b|$)|停止|取消|终止/i.test(aria) ||
          /(?:^|\b)(?:stop|cancel|abort|terminate|interrupt)(?:\b|$)|停止|取消|终止/i.test(title)
        ) {
          if (isVisibleHostNode(btn)) {
            return true;
          }
        }
        if (
          typeof window.getComputedStyle === "function" &&
          isRedStopFallbackCandidate(btn, testId, tooltipId, aria, title) &&
          isVisibleHostNode(btn)
        ) {
          var icons = btn.querySelectorAll("div, span, svg, rect, path");
          for (var j = 0; j < icons.length && j < 16; j++) {
            var ic = icons[j];
            if (!ic || typeof ic.getBoundingClientRect !== "function") {
              continue;
            }
            var r = ic.getBoundingClientRect();
            if (!r || r.width <= 0 || r.height <= 0 || r.width > 24 || r.height > 24) {
              continue;
            }
            var cs = window.getComputedStyle(ic);
            if (
              cs &&
              (isVividRedColor(cs.backgroundColor) ||
                isVividRedColor(cs.color) ||
                isVividRedColor(cs.fill) ||
                isVividRedColor(cs.stroke))
            ) {
              return true;
            }
          }
        }
      }
    } catch (_) {
      // 忽略宿主停止按钮探测异常
    }
    return false;
  }

  function resolveTopStatusDisplay(opts) {
    var status = opts.status || "";
    var srcLabel = opts.srcLabel || "";
    var activeSub = Math.max(0, numVal(opts.activeSubagentCount, 0));
    var hostRunning = Boolean(opts.hostRunning);
    var subLiveText = activeSub === 1 ? tHud("subagentRunning") : tHud("subagentParallel", { count: activeSub });
    if (!opts.hasPerf) {
      if (activeSub > 0) {
        return {
          showChip: true,
          idle: false,
          isSubagentLive: true,
          isHostLive: false,
          topText: subLiveText,
          popBadge: subLiveText,
          title: tHud("subagentLiveTitle", { label: subLiveText }),
          routeFallback: srcLabel || subLiveText
        };
      }
      if (hostRunning) {
        var runText = tHud("running");
        return {
          showChip: true,
          idle: false,
          isSubagentLive: false,
          isHostLive: true,
          topText: runText,
          popBadge: runText,
          title: srcLabel ? tHud("runningFrom", { src: srcLabel }) : tHud("runningFallback"),
          routeFallback: srcLabel || runText
        };
      }
      if (!opts.hasCtx || opts.rootSrcKind === "empty") {
        var emptyLabel = srcLabel || tHud("newChat");
        return { showChip: true, idle: false, isSubagentLive: false, isHostLive: false, topText: emptyLabel, popBadge: emptyLabel, title: "", routeFallback: emptyLabel };
      }
      var idleText = tHud("idle");
      return {
        showChip: true,
        idle: true,
        isSubagentLive: false,
        isHostLive: false,
        topText: idleText,
        popBadge: srcLabel || idleText,
        title: srcLabel ? tHud("idleFrom", { src: srcLabel }) : idleText,
        routeFallback: srcLabel || idleText
      };
    }
    if (status === "streaming") {
      var liveLabel = opts.actionLabel || (srcLabel && !SOURCE_ORIGIN_LABELS[srcLabel] ? srcLabel : tHud("replying"));
      return {
        showChip: true,
        idle: false,
        isSubagentLive: false,
        isHostLive: false,
        topText: liveLabel,
        popBadge: liveLabel,
        title: opts.errHint || (opts.actionTarget ? liveLabel + " · " + opts.actionTarget : tHud("inProgressTitle", { label: liveLabel })),
        routeFallback: liveLabel
      };
    }
    var alertLabel = resolveTopAlertLabel(status);
    if (alertLabel) {
      var baseTitle = opts.errHint || alertLabel;
      if (RECOVERABLE_ALERT_STATUSES[status] && opts.hasCtx) {
        baseTitle += tHud("contextSafeSuffix");
      }
      return {
        showChip: true,
        idle: false,
        isSubagentLive: false,
        isHostLive: false,
        topText: alertLabel,
        popBadge: alertLabel,
        title: baseTitle,
        routeFallback: alertLabel
      };
    }
    if (activeSub > 0) {
      return {
        showChip: true,
        idle: false,
        isSubagentLive: true,
        isHostLive: false,
        topText: subLiveText,
        popBadge: subLiveText,
        title: tHud("subagentLiveTitle", { label: subLiveText }),
        routeFallback: srcLabel || subLiveText
      };
    }
    if (hostRunning) {
      var runLabel = tHud("running");
      return {
        showChip: true,
        idle: false,
        isSubagentLive: false,
        isHostLive: true,
        topText: runLabel,
        popBadge: runLabel,
        title: srcLabel ? tHud("runningFrom", { src: srcLabel }) : tHud("runningFallback"),
        routeFallback: srcLabel || runLabel
      };
    }
    var idleFallback = tHud("idle");
    return {
      showChip: true,
      idle: true,
      isSubagentLive: false,
      isHostLive: false,
      topText: idleFallback,
      popBadge: srcLabel || idleFallback,
      title: opts.errHint || (srcLabel ? tHud("idleFrom", { src: srcLabel }) : idleFallback),
      routeFallback: srcLabel || idleFallback
    };
  }

  function compactSubagentTarget(raw) {
    var s = String(raw || "").trim();
    if (!s) {
      return "";
    }
    var slash = Math.max(s.lastIndexOf("/"), s.lastIndexOf("\\"));
    if (slash >= 0 && slash < s.length - 1) {
      return s.slice(slash + 1);
    }
    return s;
  }

  function formatSubagentElapsed(ms) {
    var v = Math.max(0, numVal(ms, 0));
    if (v <= 0) {
      return "";
    }
    if (v >= 60000) {
      var mins = Math.floor(v / 60000);
      var secs = Math.floor((v % 60000) / 1000);
      return mins + "m" + (secs < 10 ? "0" : "") + secs + "s";
    }
    return (v / 1000).toFixed(1) + "s";
  }

  function renderSubagents(e, subData) {
    if (!e || !e.subagentTrigger) {
      return;
    }
    var items = subData && Array.isArray(subData.items) ? subData.items : [];
    var activeCount = subData ? Math.max(0, numVal(pick(subData, "active_count", "activeCount"), 0)) : 0;

    var activeItems = [];
    for (var i = 0; i < items.length; i++) {
      if (items[i] && items[i].status === "streaming") {
        activeItems.push(items[i]);
      }
    }

    // 仅在当前确实存在运行中子代理时显示；无活跃子代理时完全隐藏
    if (!subData || activeCount <= 0 || (items.length > 0 && activeItems.length === 0)) {
      setClassFlag(e.subagentTrigger, "is-hidden", true);
      setClassFlag(e.subagentTrigger, "is-live", false);
      if (e.subagentPop) {
        setClassFlag(e.subagentPop, "is-open", false);
      }
      if (state.lastSubagentRenderKey !== "") {
        state.lastSubagentRenderKey = "";
        while (e.subagentList.firstChild) {
          e.subagentList.removeChild(e.subagentList.firstChild);
        }
      }
      return;
    }

    setClassFlag(e.subagentTrigger, "is-hidden", false);
    setClassFlag(e.subagentTrigger, "is-live", true);

    var liveCount = activeItems.length > 0 ? activeItems.length : activeCount;
    var pillText = tHud(liveCount === 1 ? "subagentPillSingle" : "subagentPillPlural", { count: liveCount });

    setClassFlag(e.subagentLiveDot, "is-hidden", false);
    setTextIfChanged(e.subagentCount, "");
    setClassFlag(e.subagentCount, "is-hidden", true);
    setTextIfChanged(e.subagentLabel, pillText);
    setTextIfChanged(e.subagentMeta, "");
    setClassFlag(e.subagentMeta, "is-hidden", true);
    e.subagentTrigger.title = tHud("subagentTriggerTitle", { count: liveCount });

    var popBadgeText = tHud("subagentActiveBadge", { count: liveCount });
    setTextIfChanged(e.subagentPopBadge, popBadgeText);
    setClassFlag(e.subagentPopBadge, "is-live", true);

    var sumTokens = numVal(pick(subData, "total_tokens", "totalTokens"), 0);
    var sumCost = numVal(pick(subData, "estimated_cost_usd", "estimatedCostUsd"), 0);
    if (sumTokens > 0 || sumCost > 0) {
      var footParts = [];
      if (sumTokens > 0) footParts.push(formatTokens(sumTokens) + " Tokens");
      if (sumCost > 0) footParts.push(formatCost(sumCost));
      setTextIfChanged(e.subagentFootVal, footParts.join(" · "));
      setClassFlag(e.subagentFoot, "is-hidden", false);
    } else {
      setClassFlag(e.subagentFoot, "is-hidden", true);
    }

    var renderParts = [state.language, popBadgeText];
    for (var k = 0; k < activeItems.length; k++) {
      var it = activeItems[k];
      if (!it) continue;
      var iDur = numVal(pick(it, "duration_ms", "durationMs"), 0);
      var iDurRound = iDur > 0 ? Math.floor(iDur / 100) : 0;
      renderParts.push([
        it.id || k,
        it.role || "",
        pick(it, "type_name", "typeName") || "",
        it.status || "",
        pick(it, "action_label", "actionLabel") || "",
        pick(it, "action_target", "actionTarget") || "",
        pick(it, "display_model", "displayModel", "model_id", "modelId") || "",
        numVal(pick(it, "tokens_per_second", "tokensPerSecond"), 0).toFixed(1),
        iDurRound,
        numVal(pick(it, "total_tokens", "totalTokens"), 0),
        numVal(pick(it, "estimated_cost_usd", "estimatedCostUsd"), 0).toFixed(4)
      ].join("|"));
    }
    var renderKey = renderParts.join(";");
    if (renderKey === state.lastSubagentRenderKey) {
      return;
    }
    state.lastSubagentRenderKey = renderKey;

    while (e.subagentList.firstChild) {
      e.subagentList.removeChild(e.subagentList.firstChild);
    }
    for (var m = 0; m < activeItems.length; m++) {
      var sub = activeItems[m];
      if (!sub) continue;
      var subStatus = String(sub.status || "done");
      var itemCls = "agy-studio-hud-sa-item";
      if (subStatus === "streaming") itemCls += " is-live";
      else if (subStatus === "error") itemCls += " is-error";
      else itemCls += " is-done";

      var card = el("div", itemCls);
      var topRow = el("div", "agy-studio-hud-sa-top");
      var nameWrap = el("div", "agy-studio-hud-sa-name-wrap");
      nameWrap.appendChild(el("span", "agy-studio-hud-sa-dot"));
      var roleName = String(pick(sub, "role", "id") || tHud("subagentDefaultName"));
      var saNameEl = el("span", "agy-studio-hud-sa-name", roleName);
      saNameEl.title = roleName;
      nameWrap.appendChild(saNameEl);
      var kindName = String(pick(sub, "type_name", "typeName") || "").trim();
      if (kindName && kindName !== roleName) {
        nameWrap.appendChild(el("span", "agy-studio-hud-sa-kind", "· " + kindName));
      }

      var actionTxt = String(pick(sub, "action_label", "actionLabel") || tHud(subStatus === "streaming" ? "running" : "subagentStandbyDone"));
      var subTps = numVal(pick(sub, "tokens_per_second", "tokensPerSecond"), 0);
      var subDur = numVal(pick(sub, "duration_ms", "durationMs"), 0);
      if (subStatus === "streaming") {
        var liveStatParts = [actionTxt];
        if (subDur > 0) {
          liveStatParts.push(formatSubagentElapsed(subDur));
        }
        if (subTps > 0) {
          liveStatParts.push((subTps >= 100 ? Math.round(subTps) : subTps.toFixed(1)) + " t/s");
        }
        actionTxt = liveStatParts.join(" · ");
      }
      topRow.appendChild(nameWrap);
      topRow.appendChild(el("span", "agy-studio-hud-sa-state", actionTxt));
      card.appendChild(topRow);

      var subModel = String(pick(sub, "display_model", "displayModel", "model_id", "modelId") || "").trim();
      var subTarget = compactSubagentTarget(pick(sub, "action_target", "actionTarget"));
      var leftSubParts = [];
      if (subModel) leftSubParts.push(subModel);
      if (subTarget) leftSubParts.push(subTarget);
      var subTok = numVal(pick(sub, "total_tokens", "totalTokens"), 0);
      var subCost = numVal(pick(sub, "estimated_cost_usd", "estimatedCostUsd"), 0);
      var statParts = [];
      if (subTok > 0) statParts.push(formatTokens(subTok));
      if (subCost > 0) statParts.push(formatCost(subCost));

      if (leftSubParts.length > 0 || statParts.length > 0) {
        var subRow = el("div", "agy-studio-hud-sa-sub");
        subRow.appendChild(el("span", "agy-studio-hud-sa-model", leftSubParts.join(" · ") || sub.id || ""));
        subRow.appendChild(el("span", "agy-studio-hud-sa-stats", statParts.join(" · ")));
        card.appendChild(subRow);
      }

      e.subagentList.appendChild(card);
    }
  }

  function applyTopStatusDisplay(e, disp, alertStatus, popTitle, originText) {
    setClassFlag(e.topSourceChip, "is-hidden", !disp.showChip);
    setClassFlag(e.topSourceChip, "is-idle", Boolean(disp.idle));
    setTextIfChanged(e.topSourceText, disp.topText);
    e.topSourceChip.title = disp.title;
    applyAlertStyle(e.topSourceChip, disp.showChip ? alertStatus : "");
    applyAlertStyle(e.foldBtn, alertStatus);
    var originLabel = String(originText || "").trim() || disp.popBadge || tHud("newChat");
    if (e.perfOriginBadge) {
      setTextIfChanged(e.perfOriginBadge, originLabel);
      setClassFlag(e.perfOriginBadge, "is-hidden", !originLabel);
      e.perfOriginBadge.title = popTitle || originLabel;
    }
    var showRightBadge = Boolean(alertStatus && disp.popBadge && disp.popBadge !== originLabel);
    if (e.perfOriginBadge) {
      applyAlertStyle(e.perfOriginBadge, !showRightBadge ? alertStatus : "");
    }
    setTextIfChanged(e.perfScopeBadge, showRightBadge ? disp.popBadge : "");
    setClassFlag(e.perfScopeBadge, "is-hidden", !showRightBadge);
    e.perfScopeBadge.title = popTitle || "";
    applyAlertStyle(e.perfScopeBadge, showRightBadge ? alertStatus : "");
  }

  function formatStepsLabel(count) {
    return tHud(count === 1 ? "stepsSingle" : "stepsPlural", { count: count });
  }

  function formatReqsLabel(count) {
    return tHud(count === 1 ? "reqsSingle" : "reqsPlural", { count: count });
  }

  function formatReqsShortLabel(count) {
    return tHud(count === 1 ? "reqsShortSingle" : "reqsShortPlural", { count: count });
  }

  function formatTurnShortLabel(count) {
    return tHud(count === 1 ? "turnShortSingle" : "turnShortPlural", { count: count });
  }

  function renderSessionAverages(e, ttftMs, durationMs, tps) {
    var values = [ttftMs > 0 && formatDurationMs(ttftMs), durationMs > 0 && formatDurationMs(durationMs), tps > 0 && formatCompactTps(tps)];
    setClassFlag(e.sessionAvg, "is-hidden", !values.some(Boolean));
    e.sessionAvgItems.forEach(function (item, i) {
      setClassFlag(item.wrap, "is-hidden", !values[i]);
      if (values[i]) setKVItem(item, values[i]);
    });
  }

  function hasSnapshotFields(value) {
    return value != null && typeof value === "object" && Object.keys(value).length > 0;
  }

  function renderMetrics(data) {
    if (!state.els || !data) {
      return;
    }
    var e = state.els;
    var ctxData = pick(data, "context", "breakdown");
    var perfData = pick(data, "performance", "metrics");
    var rootSrcKind = pick(data, "source_kind", "sourceKind") || "";
    var rootSrcLabel = pick(data, "source_label", "sourceLabel") || "";

    var curOptEntry = state.optimizeByConv.size > 0
      ? state.optimizeByConv.get(getOptimizeScopeKey(state.observedFooter))
      : null;
    if (!(curOptEntry && curOptEntry.optimizing) && e.optBtn && !e.optBtn.classList.contains("is-success") && !e.optBtn.classList.contains("is-error")) {
      syncOptimizeTooltip("idle");
    }

    // 1. 渲染底部上下文窗口环与比例摘要（已用/上限合并于底部圆环旁）
    var hasCtx = rootSrcKind !== "empty" && hasSnapshotFields(ctxData);
    setClassFlag(e.ctxSeg, "is-hidden", !hasCtx);
    if (!hasCtx) {
      setClassFlag(e.ctxSeg, "is-open", false);
      e.ringFill.style.strokeDashoffset = e.circumference.toFixed(2);
      e.ringFill.style.stroke = "var(--hud-ok)";
      setTextIfChanged(e.pctLabel, "--%");
      setTextIfChanged(e.capLabel, "");
      setClassFlag(e.capSep, "is-hidden", true);
      setClassFlag(e.capLabel, "is-hidden", true);
      e.ctxBarFill.style.width = "0%";
      e.ctxBarFill.style.backgroundColor = "var(--hud-ok)";
      e.ctxBarThreshold.style.display = "none";
      setTextIfChanged(e.ctxPopPct, "--%");
      e.ctxPopPct.style.color = "";
      setTextIfChanged(e.ctxModelBadge, "");
      setClassFlag(e.ctxModelBadge, "is-hidden", true);
      setTextIfChanged(e.ctxSourceBadge, rootSrcLabel || tHud("newChat"));
      applyAlertStyle(e.ctxSourceBadge, "");
      setTextIfChanged(e.usedStat, "-");
      setTextIfChanged(e.limitStat, "-");
      setTextIfChanged(e.remStat, "-");
      for (var h = 0; h < e.ctxRowItems.length; h++) {
        setRowItem(e.ctxRowItems[h], false);
      }
    } else {
      var used = numVal(pick(ctxData, "used_tokens", "usedTokens", "total_tokens", "totalTokens", "estimated_tokens", "estimatedTokens"), 0);
      var limit = numVal(pick(ctxData, "limit_tokens", "limitTokens", "max_tokens", "maxTokens", "budget_tokens", "budgetTokens"), 0);
      var compThreshold = numVal(pick(ctxData, "compression_threshold", "compressionThreshold"), 0);
      var remaining = pick(ctxData, "remaining_tokens", "remainingTokens");
      if (remaining === undefined && limit > 0) {
        remaining = Math.max(0, limit - used);
      }
      var pct = pick(ctxData, "used_percent", "usedPercent", "percent");
      if (pct === undefined) {
        pct = limit > 0 ? (used / limit) * 100 : 0;
      }
      pct = Math.max(0, Math.min(100, numVal(pct, 0)));

      var earlyPerfStatus = perfData ? (pick(perfData, "status") || "") : "";
      var color = "var(--hud-ok)";
      if (earlyPerfStatus === "context_overflow" || pct >= 95) {
        color = "var(--hud-danger)";
      } else if ((compThreshold > 0 && used >= compThreshold) || pct >= 80) {
        color = "var(--hud-warn)";
      }

      var offset = e.circumference * (1 - pct / 100);
      e.ringFill.style.strokeDashoffset = offset.toFixed(2);
      e.ringFill.style.stroke = color;
      var pctDisplay = (pct >= 10 || pct === 0 ? Math.round(pct) : pct.toFixed(1)) + "%";
      setTextIfChanged(e.pctLabel, pctDisplay);

      var ctxModel = pick(ctxData, "model_id", "modelId", "model") || "";
      var ctxSrcLabel = pick(ctxData, "source_label", "sourceLabel") || rootSrcLabel || tHud("boundLabel");
      var ctxSummary = limit > 0 ? formatTokens(used) + "/" + formatTokens(limit) : (used > 0 ? formatTokens(used) : "");
      setTextIfChanged(e.capLabel, ctxSummary);
      setClassFlag(e.capSep, "is-hidden", !ctxSummary);
      setClassFlag(e.capLabel, "is-hidden", !ctxSummary);

      e.ctxBarFill.style.width = pct.toFixed(1) + "%";
      e.ctxBarFill.style.backgroundColor = color;
      setTextIfChanged(e.ctxPopPct, pctDisplay);
      e.ctxPopPct.style.color = color === "var(--hud-ok)" ? "" : color;

      if (limit > 0 && compThreshold > 0 && compThreshold < limit) {
        e.ctxBarThreshold.style.left = Math.min(99, Math.max(1, (compThreshold / limit) * 100)).toFixed(1) + "%";
        e.ctxBarThreshold.style.display = "block";
        e.ctxBarThreshold.title = tHud("ctxCompactTip", { val: formatTokens(compThreshold) });
      } else {
        e.ctxBarThreshold.style.display = "none";
      }

      setTextIfChanged(e.ctxModelBadge, ctxModel);
      setClassFlag(e.ctxModelBadge, "is-hidden", !ctxModel);
      e.ctxModelBadge.title = ctxModel;
      setTextIfChanged(e.ctxSourceBadge, ctxSrcLabel);
      applyAlertStyle(e.ctxSourceBadge, perfData && pick(perfData, "status") === "streaming" ? "streaming" : "");
      setTextIfChanged(e.usedStat, used > 0 ? formatTokens(used) : "-");
      setTextIfChanged(e.limitStat, limit > 0 ? formatTokens(limit) : "-");
      setTextIfChanged(e.remStat, remaining !== undefined && limit > 0 ? formatTokens(remaining) : "-");

      var breakdownKind = pick(ctxData, "breakdown_kind", "breakdownKind") || "";
      var items = e.ctxRowItems;
      if (breakdownKind === "gateway_5") {
        setRowItem(items[0], true, "System", "#5b82b8", formatTokens(numVal(pick(ctxData, "system_prompt_tokens", "systemPromptTokens"), 0)));
        setRowItem(items[1], true, "Tools", "#3a8e7a", formatTokens(numVal(pick(ctxData, "tools_tokens", "toolsTokens"), 0)));
        setRowItem(items[2], true, "MCP", "#7f76b3", formatTokens(numVal(pick(ctxData, "mcp_tokens", "mcpTokens"), 0)));
        setRowItem(items[3], true, "Skills", "#b38246", formatTokens(numVal(pick(ctxData, "skills_tokens", "skillsTokens"), 0)));
        setRowItem(items[4], true, "Messages", "#4f9478", formatTokens(numVal(pick(ctxData, "messages_tokens", "messagesTokens"), 0)));
        setRowItem(items[5], false);
      } else if (breakdownKind === "conversation_6") {
        var uTok = numVal(pick(ctxData, "user_tokens", "userTokens"), 0);
        var aTok = numVal(pick(ctxData, "assistant_tokens", "assistantTokens"), 0);
        var thTok = numVal(pick(ctxData, "thinking_tokens", "thinkingTokens"), 0);
        var tlTok = numVal(pick(ctxData, "tools_tokens", "toolsTokens", "tool_tokens", "toolTokens"), 0);
        var sTok = numVal(pick(ctxData, "summaries_tokens", "summariesTokens"), 0);
        var attTok = numVal(pick(ctxData, "attachments_tokens", "attachmentsTokens", "attachment_tokens", "attachmentTokens"), 0);
        var attCnt = numVal(pick(ctxData, "attachment_count", "attachmentCount", "attachments_count", "attachmentsCount"), 0);
        setRowItem(items[0], true, "User", "#5b82b8", formatTokens(uTok));
        setRowItem(items[1], true, "Assistant", "#7f76b3", formatTokens(aTok));
        setRowItem(items[2], true, "Thinking", "#b38246", formatTokens(thTok));
        setRowItem(items[3], true, "Tools", "#3a8e7a", formatTokens(tlTok));
        setRowItem(items[4], true, "Summaries", "#7e8b9c", formatTokens(sTok));
        setRowItem(items[5], true, "Attachments", "#b36f7b", attCnt > 0 ? tHud("ctxAttachments", { count: attCnt, tok: formatTokens(attTok) }) : formatTokens(attTok));
      } else {
        var stepsCount = numVal(pick(ctxData, "steps_count", "stepsCount"), 0);
        var pCacheRead = perfData ? numVal(pick(perfData, "cache_read_tokens", "cacheReadTokens"), 0) : 0;
        var pInTotal = perfData ? numVal(pick(perfData, "input_tokens", "inputTokens"), 0) + pCacheRead + numVal(pick(perfData, "cache_write_tokens", "cacheWriteTokens"), 0) : used;
        var pOutTok = perfData ? numVal(pick(perfData, "output_tokens", "outputTokens"), 0) : 0;
        var pHitPctText = pInTotal > 0 && pCacheRead > 0 ? formatTokens(pCacheRead) + " (" + Math.round((pCacheRead / pInTotal) * 100) + "%)" : formatTokens(pCacheRead);
        setRowItem(items[0], used > 0, tHud("ctxInputLevel"), "#5b82b8", formatTokens(used));
        setRowItem(items[1], pCacheRead > 0, tHud("ctxCacheHit"), "#4f9478", pHitPctText);
        setRowItem(items[2], pOutTok > 0, tHud("ctxTurnOutput"), "#7f76b3", formatTokens(pOutTok));
        setRowItem(items[3], stepsCount > 0, tHud("ctxTurns"), "#3a8e7a", formatTurnShortLabel(stepsCount));
        setRowItem(items[4], compThreshold > 0, tHud("ctxCompactLimit"), "#b38246", formatTokens(compThreshold));
        setRowItem(items[5], false);
      }
    }

  function renderRoutingTelemetry(e, data, perfData, ctxData, rootSrcKind, rootSrcLabel, quotaBadge) {
    var routing = data ? pick(data, "routing") : null;
    var ctxModelFallback = ctxData ? String(pick(ctxData, "model_id", "modelId", "model") || "").trim() : "";
    var hasRouteData = Boolean(
      rootSrcKind !== "empty" &&
      ((routing && typeof routing === "object") || (perfData && typeof perfData === "object") || ctxModelFallback !== "")
    );
    if (!hasRouteData) {
      setTextIfChanged(e.strategyTag, "");
      e.strategyTag.title = "";
      e.strategyTag.classList.remove("is-relay", "is-muted");
      setClassFlag(e.strategyTag, "is-hidden", true);
      setClassFlag(e.relayMark, "is-hidden", true);
      setTextIfChanged(e.accountName, "");
      setClassFlag(e.accountName, "is-hidden", true);
      setTextIfChanged(e.quotaPill, "");
      setClassFlag(e.quotaPill, "is-hidden", true);
      e.accountPill.title = "";
      setClassFlag(e.accountPill, "is-hidden", true);
      setClassFlag(e.modelArrow, "is-hidden", true);
      setTextIfChanged(e.modelChip, "");
      e.modelChip.title = "";
      setClassFlag(e.modelChip, "is-hidden", true);
      setClassFlag(e.hopBox, "is-hidden", true);
      setClassFlag(e.hopQuotaNode, "is-hidden", true);
      setClassFlag(e.pipeSub, "is-hidden", true);
      setClassFlag(e.pipeShortReason, "is-hidden", true);
      setClassFlag(e.hopReason, "is-hidden", true);
      setClassFlag(e.modelChainBox, "is-hidden", true);
      setClassFlag(e.foldRouteTop, "is-hidden", true);
      setTextIfChanged(e.foldRouteStrat, "");
      setTextIfChanged(e.foldRouteAcc, "");
      setTextIfChanged(e.foldRouteQuota, "");
      setTextIfChanged(e.foldRouteModel, "");
      setClassFlag(e.foldRouteModel, "is-hidden", true);
      setTextIfChanged(e.foldRouteEmpty, "-");
      setClassFlag(e.foldRouteEmpty, "is-hidden", false);
      return;
    }

    var rawStratLabel = routing ? String(pick(routing, "strategy_label", "strategyLabel") || "").trim() : "";
    var stratKey = routing ? String(pick(routing, "strategy") || "").trim().toUpperCase() : "";
    var stratLabel = (stratKey === "DIRECT_BYPASS" || rawStratLabel === "未经网关") ? "" : rawStratLabel;
    var isRelayed = Boolean(routing && pick(routing, "is_relayed", "isRelayed"));
    var retryCount = routing ? numVal(pick(routing, "retry_count", "retryCount"), 0) : 0;
    var accEmail = routing ? String(pick(routing, "account_email", "accountEmail") || "").trim() : "";
    var hostEmail = routing ? String(pick(routing, "host_account_email", "hostAccountEmail") || "").trim() : "";
    var provider = routing ? String(pick(routing, "provider_name", "providerName") || "").trim() : "";
    var reqModel = routing ? String(pick(routing, "requested_model_id", "requestedModelId") || "").trim() : "";
    var runModel = routing ? String(pick(routing, "runtime_model_id", "runtimeModelId") || "").trim() : "";
    var upModel = routing ? String(pick(routing, "upstream_model_id", "upstreamModelId") || "").trim() : "";
    var respModel = routing ? String(pick(routing, "response_model_id", "responseModelId") || "").trim() : "";
    var displayModel = routing ? String(pick(routing, "display_model", "displayModel") || "").trim() : "";
    if (!displayModel) {
      displayModel = stripModelPrefixFE(
        (perfData && pick(perfData, "model_id", "modelId")) ||
        ctxModelFallback ||
        ""
      );
    }
    var rawDecisionReason = routing ? String(pick(routing, "decision_reason", "decisionReason") || "").trim() : "";
    var decisionReason = rawDecisionReason.indexOf("未经过 Studio 代理网关") >= 0 ? "" : rawDecisionReason;
    var routingQuota = routing ? String(pick(routing, "quota_badge", "quotaBadge") || "").trim() : "";
    var quotaText = routingQuota || quotaBadge || "";
    var carrierText = accEmail || provider || hostEmail || "";

    setTextIfChanged(e.strategyTag, stratLabel);
    setClassFlag(e.strategyTag, "is-hidden", !stratLabel);
    e.strategyTag.classList.remove("is-relay", "is-muted");
    if (isRelayed || retryCount > 0) {
      e.strategyTag.classList.add("is-relay");
    } else if (
      stratLabel === "官方直连" ||
      stratLabel === "Official Direct" ||
      (stratKey === "" && (!routing || pick(routing, "is_official", "isOfficial") !== false))
    ) {
      e.strategyTag.classList.add("is-muted");
    }
    e.strategyTag.title = decisionReason || stratLabel;

    setClassFlag(e.relayMark, "is-hidden", !(isRelayed && carrierText));
    setTextIfChanged(e.accountName, carrierText);
    setClassFlag(e.accountName, "is-hidden", !carrierText);
    setTextIfChanged(e.quotaPill, quotaText);
    setClassFlag(e.quotaPill, "is-hidden", !quotaText);
    setClassFlag(e.accountPill, "is-hidden", !(carrierText || quotaText));
    if (isRelayed && hostEmail && accEmail && hostEmail !== accEmail) {
      e.accountPill.title = tHud("relayAccountTip", { host: hostEmail, acc: accEmail }) + (quotaText ? " · " + quotaText : "");
    } else {
      e.accountPill.title = [carrierText, quotaText ? tHud("availableQuotaTip", { val: quotaText }) : ""].filter(Boolean).join(" · ");
    }

    setTextIfChanged(e.modelChip, displayModel);
    setClassFlag(e.modelChip, "is-hidden", !displayModel);
    e.modelChip.title = upModel ? tHud("upstreamModelTip", { model: upModel }) : displayModel;
    setClassFlag(e.modelArrow, "is-hidden", !(displayModel && (stratLabel || carrierText || quotaText)));

    var hopStrat = stratLabel;
    var showReq = Boolean(reqModel);
    var showRun = Boolean(runModel && runModel !== reqModel && runModel !== upModel);
    var showUp = Boolean(upModel);
    var showResp = Boolean(respModel && respModel !== upModel);
    var hasModelRemap = Boolean(showRun || (showReq && showUp && reqModel !== upModel));
    var conciseReason = formatConciseDecisionReason(decisionReason, carrierText);
    var compactModelText = "";
    if (!hasModelRemap) {
      var baseModelName = upModel || reqModel || displayModel;
      if (baseModelName && showResp) {
        compactModelText = baseModelName + " → " + respModel;
      } else if (baseModelName) {
        compactModelText = baseModelName;
      }
    }
    var modelTitleParts = [];
    if (reqModel) modelTitleParts.push(tHud("chainReqTip", { model: reqModel }));
    if (showRun) modelTitleParts.push(tHud("chainRunTip", { model: runModel }));
    if (upModel && upModel !== reqModel) modelTitleParts.push(tHud("chainUpTip", { model: upModel }));
    if (showResp) modelTitleParts.push(tHud("chainRespTip", { model: respModel }));
    var modelFullTitle = modelTitleParts.join(" · ") || compactModelText;

    setTextIfChanged(e.hopStratNode, hopStrat);
    setClassFlag(e.hopStratNode, "is-hidden", !hopStrat);
    setClassFlag(e.hopStratNode, "is-relay", Boolean(isRelayed && retryCount <= 0));
    setClassFlag(e.hopStratNode, "is-warn", retryCount > 0);
    setTextIfChanged(e.hopAccNode, carrierText);
    e.hopAccNode.title = carrierText || "";
    setClassFlag(e.hopAccNode, "is-hidden", !carrierText);
    setTextIfChanged(e.hopQuotaNode, quotaText);
    setClassFlag(e.hopQuotaNode, "is-hidden", !quotaText);
    setClassFlag(e.pipeRow, "is-hidden", !(hopStrat || carrierText || quotaText));

    var inlineShortReason = Boolean(conciseReason && conciseReason.length <= 14 && compactModelText && !hasModelRemap);
    setTextIfChanged(e.pipeShortReason, inlineShortReason ? (conciseReason + " ·") : "");
    setClassFlag(e.pipeShortReason, "is-hidden", !inlineShortReason);
    setTextIfChanged(e.hopModelNode, compactModelText);
    e.hopModelNode.title = modelFullTitle;
    setClassFlag(e.hopModelNode, "is-hidden", !compactModelText);
    setClassFlag(e.pipeSub, "is-hidden", !(compactModelText || inlineShortReason));

    var standaloneReason = inlineShortReason ? "" : conciseReason;
    setTextIfChanged(e.hopReason, standaloneReason);
    setClassFlag(e.hopReason, "is-hidden", !standaloneReason);
    setClassFlag(e.hopBox, "is-hidden", !(hopStrat || carrierText || quotaText || compactModelText || conciseReason || hasModelRemap));

    setModelChainRow(e.mcReqRow, hasModelRemap && showReq, reqModel);
    setModelChainRow(e.mcRunRow, hasModelRemap && showRun, runModel);
    setModelChainRow(e.mcUpRow, hasModelRemap && showUp, upModel);
    setModelChainRow(e.mcRespRow, hasModelRemap && showResp, respModel);
    setClassFlag(e.modelChainBox, "is-hidden", !hasModelRemap);

    setTextIfChanged(e.foldRouteStrat, stratLabel);
    setClassFlag(e.foldRouteStrat, "is-hidden", !stratLabel);
    setClassFlag(e.foldRouteStrat, "is-relay", Boolean(isRelayed && retryCount <= 0));
    setClassFlag(e.foldRouteStrat, "is-warn", retryCount > 0);
    setTextIfChanged(e.foldRouteAcc, carrierText);
    setClassFlag(e.foldRouteAcc, "is-hidden", !carrierText);
    setTextIfChanged(e.foldRouteQuota, quotaText);
    setClassFlag(e.foldRouteQuota, "is-hidden", !quotaText);
    var hasFoldTop = Boolean(stratLabel || carrierText || quotaText);
    setClassFlag(e.foldRouteTop, "is-hidden", !hasFoldTop);
    setTextIfChanged(e.foldRouteModel, displayModel);
    e.foldRouteModel.title = modelFullTitle || displayModel || "";
    setClassFlag(e.foldRouteModel, "is-hidden", !displayModel);
    var hasFoldAny = Boolean(hasFoldTop || displayModel);
    setTextIfChanged(e.foldRouteEmpty, hasFoldAny ? "" : "-");
    setClassFlag(e.foldRouteEmpty, "is-hidden", hasFoldAny);
  }

    // 2. 渲染顶部外槽顶眉（全链路调度身份链 + 所属子代理 + 纯数字遥测轨）与折叠摘要
    var subagentsData = pick(data, "subagents");
    var activeSubCount = subagentsData ? Math.max(0, numVal(pick(subagentsData, "active_count", "activeCount"), 0)) : 0;
    var hostRunning = detectHostComposerRunning(state.observedFooter || findComposerFooter());
    state.lastHostRunning = hostRunning;
    var hasPerf = rootSrcKind !== "empty" && hasSnapshotFields(perfData);
    if (!hasPerf) {
      stopLiveDurationTimer();
      state.liveTimerAnchor = null;
      state.liveLatencyBase = null;
      var dataConvId = sanitizeConvId(pick(data, "conversation_id", "conversationId") || "");
      var isUnboundNewChat = rootSrcKind === "empty" && !dataConvId && !state.lastConversationId;
      var emptyHasSubLive = !isUnboundNewChat && (activeSubCount > 0 || hostRunning);
      var subOnlyTokens = isUnboundNewChat ? 0 : (subagentsData ? numVal(pick(subagentsData, "total_tokens", "totalTokens"), 0) : 0);
      var subOnlyCost = isUnboundNewChat ? 0 : (subagentsData ? numVal(pick(subagentsData, "estimated_cost_usd", "estimatedCostUsd"), 0) : 0);
      var hasRouting = rootSrcKind !== "empty" && hasSnapshotFields(data.routing);
      var empty = isUnboundNewChat || (!hasCtx && !emptyHasSubLive && !hasRouting && subOnlyTokens <= 0 && subOnlyCost <= 0);
      setClassFlag(e.hud, "is-streaming", emptyHasSubLive);
      setClassFlag(e.hud, "is-empty", empty);
      setClassFlag(e.top, "is-streaming", emptyHasSubLive);
      setClassFlag(e.top, "is-empty", empty);
      var emptyStatus = resolveTopStatusDisplay({
        hasPerf: false,
        hasCtx: hasCtx,
        rootSrcKind: rootSrcKind,
        srcLabel: rootSrcLabel,
        activeSubagentCount: isUnboundNewChat ? 0 : activeSubCount,
        hostRunning: isUnboundNewChat ? false : hostRunning
      });
      applyTopStatusDisplay(e, emptyStatus, (emptyStatus.isSubagentLive || emptyStatus.isHostLive) ? "streaming" : "", emptyStatus.title, rootSrcLabel || emptyStatus.popBadge);
      renderRoutingTelemetry(e, data, null, ctxData, rootSrcKind, emptyStatus.routeFallback, "");
      renderSubagents(e, subagentsData);

      setKVItem(e.inKV, "-", "", true);
      setKVItem(e.outKV, "-", "", true);
      setClassFlag(e.outKV.val, "is-live", false);
      setKVItem(e.cacheKV, "-", "", true);
      setKVItem(e.ttftKV, "-", "", true);
      setKVItem(e.durKV, "-", "", true);
      setClassFlag(e.durKV.val, "is-live", false);
      setKVItem(e.tpsKV, "-", "", true);
      setClassFlag(e.tpsKV.val, "is-live", false);
      setKVItem(e.usageKV, subOnlyTokens > 0 ? formatTokens(subOnlyTokens) : "-", subOnlyTokens > 0 ? tHud("subagentUsageTip", { val: formatTokens(subOnlyTokens) }) : "", subOnlyTokens <= 0);
      setKVItem(e.costKV, subOnlyCost > 0 ? formatCost(subOnlyCost) : "-", subOnlyCost > 0 ? tHud("subagentCostTip", { val: formatCost(subOnlyCost) }) : "", subOnlyCost <= 0);

      setTextIfChanged(e.foldSumIO, "-");
      setTextIfChanged(e.foldSumCache, "-");
      setTextIfChanged(e.foldSumLatency, "-");
      renderSessionAverages(e, 0, 0, 0);
      var subFoldParts = [];
      if (subOnlyTokens > 0) subFoldParts.push(formatTokens(subOnlyTokens));
      if (subOnlyCost > 0) subFoldParts.push(formatCost(subOnlyCost));
      setTextIfChanged(e.foldSumUsage, subFoldParts.length > 0 ? subFoldParts.join(" · ") : "-");

      setTraceCell(e.mxInput.turn, "-", "", "", "");
      setTraceCell(e.mxInput.sess, "-", "", "", "");
      setTraceCell(e.mxCache.turn, "-", "", "", "");
      setTraceCell(e.mxCache.sess, "-", "", "", "");
      setTraceCell(e.mxOutput.turn, "-", "", "", "");
      setTraceCell(e.mxOutput.sess, "-", "", "", "");
      setTraceCell(e.mxTtft.turn, "-", "", "", "");
      setTraceCell(e.mxTtft.sess, "-", "", "", "");
      setTraceCell(e.mxDur.turn, "-", "", "", "");
      setTraceCell(e.mxDur.sess, "-", "", "", "");
      setTraceCell(e.mxTps.turn, "-", "", "", "");
      setTraceCell(e.mxTps.sess, "-", "", "", "");
      var noPerfSteps = ctxData ? numVal(pick(ctxData, "steps_count", "stepsCount"), 0) : 0;
      var noPerfText = noPerfSteps > 0 ? formatStepsLabel(noPerfSteps) : "";
      setTextIfChanged(e.stepsTail, noPerfText);
      setClassFlag(e.stepsTail, "is-hidden", !noPerfText);
      e.stepsTail.title = noPerfSteps > 0 ? tHud("stepsOnlyTitle", { count: noPerfSteps }) : "";
      var subHeroUsage = subOnlyTokens > 0 ? formatTokens(subOnlyTokens) : "-";
      setTextIfChanged(e.popTotalUsage, subHeroUsage);
      setClassFlag(e.popTotalUsage, "is-muted", subHeroUsage === "-");
      setTextIfChanged(e.heroUsageSub, noPerfText || "-");
      var subHeroCost = subOnlyCost > 0 ? formatCost(subOnlyCost) : "-";
      setTextIfChanged(e.heroSessCost, subHeroCost);
      setClassFlag(e.heroSessCost, "is-muted", subHeroCost === "-");
      setTextIfChanged(e.heroTurnCostSub, tHud("turnCost", { val: "-" }));
      if (state.observedFooter) {
        updateCompactMode(state.observedFooter);
      }
      return;
    }

    var ttft = pick(perfData, "first_token_ms", "firstTokenMs", "ttft_ms", "ttftMs");
    var ttftFallback = Boolean(pick(perfData, "first_token_fallback_used", "firstTokenFallbackUsed"));
    var tps = pick(perfData, "tokens_per_second", "tokensPerSecond", "tps");
    var tpsFallback = Boolean(pick(perfData, "tps_fallback_used", "tpsFallbackUsed"));
    var dur = pick(perfData, "duration_ms", "durationMs", "latency_ms", "latencyMs");
    var durFallback = Boolean(pick(perfData, "duration_fallback_used", "durationFallbackUsed"));
    var inTok = numVal(pick(perfData, "input_tokens", "inputTokens"), 0);
    var outTok = numVal(pick(perfData, "output_tokens", "outputTokens"), 0);
    var cacheRead = numVal(pick(perfData, "cache_read_tokens", "cacheReadTokens"), 0);
    var cacheWrite = numVal(pick(perfData, "cache_write_tokens", "cacheWriteTokens"), 0);
    var reasTok = numVal(pick(perfData, "reasoning_tokens", "reasoningTokens"), 0);
    var estCost = pick(perfData, "estimated_cost_usd", "estimatedCostUsd", "cost_usd", "costUsd");
    var sessCost = pick(perfData, "session_cost_usd", "sessionCostUsd");
    var sessTokens = numVal(pick(perfData, "session_total_tokens", "sessionTotalTokens"), 0);
    var quotaBadge = String(pick(perfData, "quota_badge", "quotaBadge") || "").trim();
    var perfStatus = pick(perfData, "status") || "ok";
    var errHint = pick(perfData, "error_hint", "errorHint") || "";
    var perfSrcLabel = pick(perfData, "source_label", "sourceLabel") || rootSrcLabel || tHud("currentSession");
    var perfActionLabel = String(pick(perfData, "action_label", "actionLabel") || "").trim();
    var perfActionTarget = String(pick(perfData, "action_target", "actionTarget") || "").trim();

    var tpsValid = tps !== undefined && numVal(tps, 0) > 0;
    var ttftValid = ttft !== undefined && numVal(ttft, 0) > 0;
    var durValid = dur !== undefined && numVal(dur, 0) > 0;
    var tpsNum = numVal(tps, 0);
    var ttftNum = numVal(ttft, 0);
    var durNum = numVal(dur, 0);

    var isStreaming = perfStatus === "streaming";
    if (isStreaming && ttftFallback) {
      ttftValid = false;
      ttftFallback = false;
    }
    var hasAnyLive = isStreaming || activeSubCount > 0 || (hostRunning && !TOP_ALERT_KEYS[perfStatus]);
    setClassFlag(e.hud, "is-streaming", hasAnyLive);
    setClassFlag(e.hud, "is-empty", false);
    setClassFlag(e.top, "is-streaming", hasAnyLive);
    setClassFlag(e.top, "is-empty", false);

    var liveStatus = resolveTopStatusDisplay({
      hasPerf: true,
      hasCtx: hasCtx,
      rootSrcKind: rootSrcKind,
      status: perfStatus,
      srcLabel: perfSrcLabel,
      actionLabel: perfActionLabel,
      actionTarget: perfActionTarget,
      errHint: errHint,
      activeSubagentCount: activeSubCount,
      hostRunning: hostRunning
    });
    var chipAlertStatus = isStreaming ? perfStatus : ((liveStatus.isSubagentLive || liveStatus.isHostLive) ? "streaming" : perfStatus);
    applyTopStatusDisplay(
      e,
      liveStatus,
      chipAlertStatus,
      errHint || (isStreaming && perfActionTarget ? liveStatus.topText + " · " + perfActionTarget : liveStatus.title),
      perfSrcLabel || rootSrcLabel
    );

    var promptTotal = inTok + cacheRead + cacheWrite;
    var inTitle = promptTotal > 0 ? tHud("inTitleFmt", { uncached: formatTokens(inTok), cr: formatTokens(cacheRead), cw: formatTokens(cacheWrite) }) : "";
    setKVItem(e.inKV, promptTotal > 0 ? formatTokens(promptTotal) : "-", inTitle, promptTotal <= 0);

    var outTitle = reasTok > 0 ? tHud("outThinking", { val: formatTokens(reasTok) }) : "";
    setKVItem(e.outKV, outTok > 0 ? formatTokens(outTok) : "-", outTitle, outTok <= 0);
    setClassFlag(e.outKV.val, "is-live", isStreaming && outTok > 0);

    var cacheSumText = "-";
    var cacheTip = "";
    if (cacheRead > 0 && promptTotal > 0) {
      var hitRate = Math.round((cacheRead / promptTotal) * 100);
      cacheTip = tHud("cacheHitShort", { cr: formatTokens(cacheRead) }) + (cacheWrite > 0 ? tHud("cacheWriteSuffix", { cw: formatTokens(cacheWrite) }) : "");
      cacheSumText = hitRate + "%·" + formatTokens(cacheRead);
      setKVItem(e.cacheKV, cacheSumText, cacheTip, false);
    } else if (cacheWrite > 0) {
      var writeText = tHud("cacheWriteLabel", { val: formatTokens(cacheWrite) });
      cacheTip = tHud("turnCacheWriteTip", { val: formatTokens(cacheWrite) });
      cacheSumText = writeText;
      setKVItem(e.cacheKV, writeText, cacheTip, false);
    } else {
      setKVItem(e.cacheKV, "-", "", true);
    }

    var ttftText = ttftValid ? (ttftFallback ? "~" : "") + formatCompactLatency(ttftNum) : "-";
    var tpsText = tpsValid ? (tpsFallback ? "~" : "") + formatCompactTps(tpsNum) : "-";
    setKVItem(e.ttftKV, ttftText, ttftValid ? tHud(ttftFallback ? "ttftAvgTip" : "ttftTip", { val: formatDurationMs(ttftNum) }) : "", !ttftValid);
    setKVItem(e.tpsKV, tpsText, tpsValid ? tHud(tpsFallback ? "tpsAvgTip" : "tpsTip", { val: tpsNum.toFixed(1) }) : "", !tpsValid);
    setClassFlag(e.tpsKV.val, "is-live", isStreaming && tpsValid && !tpsFallback);

    var durText = "-";
    var durRowText = "-";
    if (isStreaming || liveStatus.isHostLive) {
      syncLiveDurationAnchor(isStreaming ? perfData : null, isStreaming ? Math.max(0, durNum) : 0);
      var liveDurMs = readCurrentLiveDurationMs();
      durValid = true;
      durFallback = false;
      durText = formatLiveDurationCompact(liveDurMs);
      durRowText = formatLiveDurationPopover(liveDurMs);
      setKVItem(e.durKV, durText, tHud("liveElapsed", { val: durRowText }), false);
      setClassFlag(e.durKV.val, "is-live", true);
      state.liveLatencyBase = {
        hasTtft: ttftValid,
        ttftText: ttftText,
        hasTps: tpsValid,
        tpsText: tpsText
      };
      ensureLiveDurationTimer();
    } else {
      stopLiveDurationTimer();
      state.liveTimerAnchor = null;
      state.liveLatencyBase = null;
      durText = durValid ? (durFallback ? "~" : "") + formatCompactLatency(durNum) : "-";
      durRowText = durValid ? formatDurationMs(durNum) + (durFallback ? tHud("durAvgSuffix") : "") : "-";
      setKVItem(e.durKV, durText, durValid ? tHud(durFallback ? "durAvgTip" : "durTip", { val: formatDurationMs(durNum) }) : "", !durValid);
      setClassFlag(e.durKV.val, "is-live", false);
    }

    var displayUsage = sessTokens > 0 ? sessTokens : (promptTotal + outTok);
    var usageTip = sessTokens > 0 ? tHud("usageSessTip", { val: formatTokens(sessTokens) }) : (displayUsage > 0 ? tHud("usageTurnTip") : "");
    var usageDisplay = displayUsage > 0 ? formatTokens(displayUsage) : "-";
    setKVItem(e.usageKV, usageDisplay, usageTip, displayUsage <= 0);

    var estCostNum = estCost !== undefined ? numVal(estCost, 0) : 0;
    var sessCostNum = sessCost !== undefined ? numVal(sessCost, 0) : 0;
    var costDisplay = sessCostNum > 0 ? formatCost(sessCostNum) : (estCostNum > 0 ? formatCost(estCostNum) : "-");
    var costTip = (estCostNum > 0 ? tHud("turnCost", { val: formatCost(estCostNum) }) : "") + (estCostNum > 0 && sessCostNum > 0 ? " · " : "") + (sessCostNum > 0 ? tHud("sessionCost", { val: formatCost(sessCostNum) }) : "");
    setKVItem(e.costKV, costDisplay, costTip, costDisplay === "-");

    renderRoutingTelemetry(e, data, perfData, ctxData, rootSrcKind, perfSrcLabel, quotaBadge);
    renderSubagents(e, subagentsData);

    setTextIfChanged(e.foldSumIO, (promptTotal > 0 ? formatTokens(promptTotal) : "-") + " / " + (outTok > 0 ? formatTokens(outTok) : "-"));
    setTextIfChanged(e.foldSumCache, cacheSumText);
    setTextIfChanged(e.foldSumLatency, formatFoldLatencySummary(ttftValid, ttftText, durValid, durText, tpsValid, tpsText));
    var ucParts = [];
    if (usageDisplay !== "-") ucParts.push(usageDisplay);
    if (costDisplay !== "-") ucParts.push(costDisplay);
    setTextIfChanged(e.foldSumUsage, ucParts.length > 0 ? ucParts.join(" · ") : "-");

    var sessIn = numVal(pick(perfData, "session_input_tokens", "sessionInputTokens"), 0);
    var sessOut = numVal(pick(perfData, "session_output_tokens", "sessionOutputTokens"), 0);
    var sessCacheRead = numVal(pick(perfData, "session_cache_read_tokens", "sessionCacheReadTokens"), 0);
    var sessCacheWrite = numVal(pick(perfData, "session_cache_write_tokens", "sessionCacheWriteTokens"), 0);
    var sessReas = numVal(pick(perfData, "session_reasoning_tokens", "sessionReasoningTokens"), 0);
    if (sessTokens <= 0 && sessIn === 0 && sessOut === 0 && sessCacheRead === 0 && sessCacheWrite === 0 && (promptTotal > 0 || outTok > 0)) {
      sessIn = inTok;
      sessOut = outTok;
      sessCacheRead = cacheRead;
      sessCacheWrite = cacheWrite;
      sessReas = reasTok;
    }
    var sessPromptTotal = sessIn + sessCacheRead + sessCacheWrite;

    var turnInNote = (promptTotal > 0 && inTok > 0 && (cacheRead > 0 || cacheWrite > 0)) ? tHud("uncachedNote", { val: formatTokens(inTok) }) : "";
    var sessInNote = (sessPromptTotal > 0 && sessIn > 0 && (sessCacheRead > 0 || sessCacheWrite > 0)) ? tHud("uncachedNote", { val: formatTokens(sessIn) }) : "";
    var sessInTitle = sessPromptTotal > 0 ? tHud("inTitleFmt", { uncached: formatTokens(sessIn), cr: formatTokens(sessCacheRead), cw: formatTokens(sessCacheWrite) }) : "";
    setTraceCell(e.mxInput.turn, promptTotal > 0 ? formatTokens(promptTotal) : "-", turnInNote, "", inTitle);
    setTraceCell(e.mxInput.sess, sessPromptTotal > 0 ? formatTokens(sessPromptTotal) : "-", sessInNote, "", sessInTitle);

    var turnCacheVal = "-";
    var turnCacheNote = "";
    var turnCacheTone = "";
    if (cacheRead > 0 && promptTotal > 0) {
      var turnHitPct = Math.round((cacheRead / promptTotal) * 100);
      turnCacheVal = turnHitPct + "% · " + tHud("cacheReadShort", { val: formatTokens(cacheRead) });
      if (cacheWrite > 0) turnCacheNote = tHud("cacheWriteNote", { val: formatTokens(cacheWrite) });
      turnCacheTone = "cache";
    } else if (cacheWrite > 0) {
      turnCacheVal = tHud("cacheWriteLabel", { val: formatTokens(cacheWrite) });
    }
    var sessCacheVal = "-";
    var sessCacheNote = "";
    var sessCacheTip = "";
    var sessCacheTone = "";
    if (sessCacheRead > 0) {
      var sessHitRate = sessPromptTotal > 0 ? Math.round((sessCacheRead / sessPromptTotal) * 100) : 0;
      sessCacheVal = (sessPromptTotal > 0 ? sessHitRate + "% · " : "") + tHud("cacheReadShort", { val: formatTokens(sessCacheRead) });
      if (sessCacheWrite > 0) sessCacheNote = tHud("cacheWriteNote", { val: formatTokens(sessCacheWrite) });
      sessCacheTip = tHud("cacheHitShort", { cr: formatTokens(sessCacheRead) }) +
        (sessCacheWrite > 0 ? tHud("cacheWriteSuffix", { cw: formatTokens(sessCacheWrite) }) : "") +
        (sessPromptTotal > 0 ? tHud("cacheHitRateSuffix", { pct: sessHitRate }) : "");
      sessCacheTone = "cache";
    } else if (sessCacheWrite > 0) {
      sessCacheVal = tHud("cacheWriteLabel", { val: formatTokens(sessCacheWrite) });
      sessCacheTip = tHud("sessCacheWriteTip", { val: formatTokens(sessCacheWrite) });
    }
    setTraceCell(e.mxCache.turn, turnCacheVal, turnCacheNote, turnCacheTone, cacheTip);
    setTraceCell(e.mxCache.sess, sessCacheVal, sessCacheNote, sessCacheTone, sessCacheTip);

    var turnOutNote = reasTok > 0 ? tHud("thinkNote", { val: formatTokens(reasTok) }) : "";
    var sessOutNote = sessReas > 0 ? tHud("thinkNote", { val: formatTokens(sessReas) }) : "";
    setTraceCell(e.mxOutput.turn, outTok > 0 ? formatTokens(outTok) : "-", turnOutNote, isStreaming && outTok > 0 ? "live" : "", outTitle);
    setTraceCell(e.mxOutput.sess, sessOut > 0 ? formatTokens(sessOut) : "-", sessOutNote, "", sessReas > 0 ? tHud("thinkNote", { val: formatTokens(sessReas) }) : "");

    var avgTtftNum = numVal(pick(perfData, "session_avg_first_token_ms", "sessionAvgFirstTokenMs"), 0);
    var avgDurNum = numVal(pick(perfData, "session_avg_duration_ms", "sessionAvgDurationMs"), 0);
    var avgTpsNum = numVal(pick(perfData, "session_avg_tokens_per_second", "sessionAvgTokensPerSecond"), 0);
    // 底栏只展示显式的会话均值，不使用下方详情里的旧版回退值。
    renderSessionAverages(e, avgTtftNum, avgDurNum, avgTpsNum);

    if (avgTtftNum <= 0 && ttftFallback && ttftValid) avgTtftNum = ttftNum;
    setTraceCell(e.mxTtft.turn, (ttftValid && !ttftFallback) ? formatDurationMs(ttftNum) : "-", "", "", (ttftValid && !ttftFallback) ? tHud("ttftTip", { val: formatDurationMs(ttftNum) }) : "");
    setTraceCell(e.mxTtft.sess, avgTtftNum > 0 ? formatDurationMs(avgTtftNum) : "-", "", "", avgTtftNum > 0 ? tHud("sessAvgTtftTip", { val: formatDurationMs(avgTtftNum) }) : "");

    if (avgDurNum <= 0 && !isStreaming && durFallback && durValid) avgDurNum = durNum;
    var isLiveDur = isStreaming || liveStatus.isHostLive;
    var durTurnDisplay = (durValid && !durFallback) ? formatDurationMs(durNum) : "-";
    if (isLiveDur && durRowText !== "-") durTurnDisplay = durRowText;
    setTraceCell(e.mxDur.turn, durTurnDisplay, "", isLiveDur ? "live" : "", "");
    setTraceCell(e.mxDur.sess, avgDurNum > 0 ? formatDurationMs(avgDurNum) : "-", "", "", avgDurNum > 0 ? tHud("sessAvgDurTip", { val: formatDurationMs(avgDurNum) }) : "");

    if (avgTpsNum <= 0 && tpsFallback && tpsValid) avgTpsNum = tpsNum;
    setTraceCell(e.mxTps.turn, (tpsValid && !tpsFallback) ? tpsNum.toFixed(1) + " t/s" : "-", "", isStreaming && tpsValid && !tpsFallback ? "live" : "", (tpsValid && !tpsFallback) ? tpsNum.toFixed(1) + " tok/s" : "");
    setTraceCell(e.mxTps.sess, avgTpsNum > 0 ? avgTpsNum.toFixed(1) + " t/s" : "-", "", "", avgTpsNum > 0 ? tHud("sessAvgTpsTip", { val: avgTpsNum.toFixed(1) }) : "");

    var sessSteps = numVal(pick(perfData, "session_steps_count", "sessionStepsCount"), 0);
    var sessReqs = numVal(pick(perfData, "session_request_count", "sessionRequestCount"), 0);
    var ctxSteps = ctxData ? numVal(pick(ctxData, "steps_count", "stepsCount"), 0) : 0;
    var stepsText = "";
    var stepsTitle = "";
    var heroStepsSub = "";
    if (sessSteps > 0 && sessReqs > 0 && sessReqs !== sessSteps) {
      var stText = formatStepsLabel(sessSteps);
      var rqText = formatReqsLabel(sessReqs);
      stepsText = tHud("stepsBoth", { stepsText: stText, reqsText: rqText });
      stepsTitle = tHud("stepsBothTitle", { steps: sessSteps, reqs: sessReqs, stepsText: stText, reqsText: rqText });
      heroStepsSub = formatTurnShortLabel(sessSteps) + " · " + formatReqsShortLabel(sessReqs);
    } else if (sessSteps > 0) {
      stepsText = formatStepsLabel(sessSteps);
      stepsTitle = tHud("stepsOnlyTitle", { count: sessSteps });
      heroStepsSub = stepsText;
    } else if (sessReqs > 0) {
      stepsText = formatReqsLabel(sessReqs);
      stepsTitle = tHud("reqsOnlyTitle", { count: sessReqs });
      heroStepsSub = formatReqsShortLabel(sessReqs);
    } else if (ctxSteps > 0) {
      stepsText = formatStepsLabel(ctxSteps);
      stepsTitle = tHud("stepsOnlyTitle", { count: ctxSteps });
      heroStepsSub = stepsText;
    }
    setTextIfChanged(e.stepsTail, stepsText);
    setClassFlag(e.stepsTail, "is-hidden", !stepsText);
    e.stepsTail.title = stepsTitle;
    setTextIfChanged(e.popTotalUsage, usageDisplay);
    setClassFlag(e.popTotalUsage, "is-muted", usageDisplay === "-");
    setTextIfChanged(e.heroUsageSub, heroStepsSub || (promptTotal > 0 ? tHud("turnUsage", { val: formatTokens(promptTotal + outTok) }) : "-"));
    var heroSessCostVal = sessCostNum > 0 ? formatCost(sessCostNum) : (estCostNum > 0 ? formatCost(estCostNum) : "-");
    setTextIfChanged(e.heroSessCost, heroSessCostVal);
    setClassFlag(e.heroSessCost, "is-muted", heroSessCostVal === "-");
    setTextIfChanged(e.heroTurnCostSub, tHud("turnCost", { val: estCostNum > 0 ? formatCost(estCostNum) : "-" }));
    if (state.observedFooter) {
      updateCompactMode(state.observedFooter);
    }
  }


  function requestMetrics(force) {
    if (state.unmounted) {
      return;
    }
    if (typeof window.__studioBridge !== "function") {
      if (!state.retryBridgeTimer) {
        state.retryBridgeTimer = setTimeout(function () {
          state.retryBridgeTimer = null;
          requestMetrics(force);
        }, 180);
      }
      return;
    }
    var footer = findComposerFooter();
    var convId = detectConversationId(footer);
    if (!force && state.metrics && convId === state.lastConversationId) {
      return;
    }
    state.lastConversationId = convId;
    var reqGen = ++state.metricsGen;
    var domCtxWin = detectDOMContextWindow(footer);
    callBridge("get_metrics", { conversationId: convId, domContextWindow: domCtxWin }, 12000)
      .then(function (res) {
        if (state.unmounted || !res || reqGen !== state.metricsGen) {
          return;
        }
        var resLang = pick(res, "language");
        if (resLang) {
          setHudLanguage(resLang, false);
        }
        var resConv = sanitizeConvId(pick(res, "conversation_id", "conversationId") || "");
        var liveConv = detectConversationId();
        if (resConv !== liveConv) {
          return;
        }
        var resTs = numVal(pick(res, "updated_at", "updatedAt"), 0);
        if (resTs > 0 && state.lastAppliedAt > resTs) {
          return;
        }
        if (resTs > 0) {
          state.lastAppliedAt = resTs;
        }
        state.metrics = res;
        scheduleRenderMetrics(res);
      })
      .catch(function () {
        // 静默忽略后台指标预取失败，避免打扰用户输入
      });
  }

