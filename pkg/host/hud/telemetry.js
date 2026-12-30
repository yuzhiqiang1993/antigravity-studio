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
    if (!state.topCollapsed) {
      setKVItem(e.durKV, durText, elapsedTitle, false);
      setClassFlag(e.durKV.val, "is-live", true);
    } else if (e.foldSumDur) {
      setTextIfChanged(e.foldSumDur, durText);
      setClassFlag(e.foldSumDur, "is-muted", false);
      setClassFlag(e.foldSumDur, "is-live", true);
    }
    if (e.mxDur && e.mxDur.turn) {
      setTraceCell(e.mxDur.turn, popDurText, "", "live", elapsedTitle);
    } else {
      setTextIfChanged(e.durRow, popDurText);
    }
  }

  function ensureLiveDurationTimer() {
    if (state.liveDurationTimer || state.unmounted) {
      return;
    }
    state.liveDurationTimer = setInterval(renderLiveDurationTick, 50);
  }

  function cancelPendingRenderRaf() {
    state.pendingRenderData = null;
    if (state.rafId) {
      if (!state.rafFallback && typeof window.cancelAnimationFrame === "function") {
        window.cancelAnimationFrame(state.rafId);
      } else {
        clearTimeout(state.rafId);
      }
      state.rafId = 0;
    }
  }

  function resetHUDToEmpty(convId) {
    callOpt("onPredictionConversationSwitch", convId);
    callOpt("resetOctopusForConversation");
    stopLiveDurationTimer();
    syncOptimizeBtnForCurrentConv(state.observedFooter);
    state.liveTimerAnchor = null;
    state.liveLatencyBase = null;
    state.lastAppliedAt = 0;
    state.lastSubagentRenderKey = "";
    state.lastSubagentStructKey = "";
    state.pendingSubagentRender = null;
    state.lastHostRunning = false;
    state.hudFitTier = 0;
    state.hudFitInitialized = false;
    state.lastHudLayoutSig = "";
    state.framePrivacy = null;
    state.hudPieceWidths = null;
    cancelPendingRenderRaf();
    state.metrics = {
      conversation_id: convId || "",
      optimize_model: pick(state.metrics, "optimize_model", "optimizeModel"),
      optimize_custom: pick(state.metrics, "optimize_custom", "optimizeCustom"),
      optimize_shortcut: pick(state.metrics, "optimize_shortcut", "optimizeShortcut"),
      language: state.language,
      source_kind: "empty",
      source_label: convId ? tHud("syncing") : tHud("newChat"),
      context: null,
      performance: null,
      routing: null,
      subagents: null,
      quota: null
    };
    clearQuotaTelemetry(state.els);
    closeAllHudPopovers();
    callOpt("closeFileActionMenu");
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

  function applyTopStatusDisplay(e, disp, alertStatus, popTitle, originText) {
    setClassFlag(e.topSourceChip, "is-hidden", !disp.showChip);
    setClassFlag(e.topSourceChip, "is-idle", Boolean(disp.idle));
    setTextIfChanged(e.topSourceText, disp.topText);
    e.topSourceChip.title = disp.title;
    applyAlertStyle(e.topSourceChip, disp.showChip ? alertStatus : "");
    applyAlertStyle(e.foldBtn, alertStatus);
    var cleanOrigin = String(originText || "").trim();
    if (isHiddenOriginLabel(cleanOrigin)) {
      cleanOrigin = "";
    }
    var cleanPopBadge = disp.popBadge || "";
    if (isHiddenOriginLabel(cleanPopBadge)) {
      cleanPopBadge = "";
    }
    var originLabel = cleanOrigin || cleanPopBadge || (disp.showChip ? "" : tHud("newChat"));
    if (e.perfOriginBadge) {
      setTextIfChanged(e.perfOriginBadge, originLabel);
      setClassFlag(e.perfOriginBadge, "is-hidden", !originLabel);
      e.perfOriginBadge.title = originLabel ? (popTitle || originLabel) : "";
    }
    var showRightBadge = Boolean(alertStatus && cleanPopBadge && cleanPopBadge !== originLabel);
    if (e.perfOriginBadge) {
      applyAlertStyle(e.perfOriginBadge, !showRightBadge ? alertStatus : "");
    }
    setTextIfChanged(e.perfScopeBadge, showRightBadge ? cleanPopBadge : "");
    setClassFlag(e.perfScopeBadge, "is-hidden", !showRightBadge);
    e.perfScopeBadge.title = showRightBadge ? (popTitle || "") : "";
    applyAlertStyle(e.perfScopeBadge, showRightBadge ? alertStatus : "");
  }

  function formatStepsLabel(count) {
    return tHud("steps", { count: count });
  }

  function formatReqsLabel(count) {
    return tHud("reqs", { count: count });
  }

  function formatReqsShortLabel(count) {
    return tHud("reqsShort", { count: count });
  }

  function formatTurnShortLabel(count) {
    return tHud("turnShort", { count: count });
  }

  function renderSessionAverages(e, ttftMs, durationMs, tps, tpsEstimated, tpsTip) {
    var tpsVal = tps > 0 && ((tpsEstimated ? "≈" : "") + formatCompactTps(tps));
    var values = [ttftMs > 0 && formatDurationMs(ttftMs), durationMs > 0 && formatDurationMs(durationMs), tpsVal];
    setClassFlag(e.sessionAvg, "is-hidden", !values.some(Boolean));
    e.sessionAvgItems.forEach(function (item, i) {
      setClassFlag(item.wrap, "is-hidden", !values[i]);
      if (values[i]) setKVItem(item, values[i], i === 2 ? (tpsTip || "") : "");
    });
  }

  function hasSnapshotFields(value) {
    return value != null && typeof value === "object" && Object.keys(value).length > 0;
  }

  function normalizeDomModelFallback(rawLabel) {
    var cleaned = String(rawLabel || "")
      .replace(/[▾▴⌄⌃∨∧▼▲›‹]/g, " ")
      .replace(/\s+/g, " ")
      .trim()
      .replace(/^(?:orchestrator\s+)+/i, "")
      .trim();
    if (!cleaned || cleaned.length > 80) {
      return "";
    }
    var lower = cleaned.toLowerCase();
    if (lower === "model" || lower === "select model" || lower === "choose model" || cleaned === "选择模型" || cleaned === "切换模型") {
      return "";
    }
    var slug = stripModelPrefixFE(cleaned)
      .replace(/\[[^\]]*\]/g, "")
      .toLowerCase()
      .replace(/[\s_()[\]]+/g, "-")
      .replace(/-+/g, "-")
      .replace(/^-|-$/g, "");
    return /[a-z]/.test(slug) && slug.length >= 3 ? slug : "";
  }

  function sanitizeMetricsOnBridgeDisconnect(domModelLabel) {
    var cur = state.metrics;
    if (!cur) return;
    if (pick(cur, "source_kind", "sourceKind") === "empty") {
      if (pick(cur, "pool_quota", "poolQuota")) resetHUDToEmpty(state.lastConversationId);
      return;
    }
    var domModel = normalizeDomModelFallback(domModelLabel);
    var prevRouting = pick(cur, "routing");
    var prevPerf = pick(cur, "performance", "metrics");
    var prevCtx = pick(cur, "context", "breakdown");
    var fallbackModel = domModel || stripModelPrefixFE(
      (prevRouting && pick(prevRouting, "display_model", "displayModel", "requested_model_id", "requestedModelId")) ||
      (prevCtx && pick(prevCtx, "model_id", "modelId")) ||
      (prevPerf && pick(prevPerf, "model_id", "modelId")) ||
      ""
    );
    var next = Object.assign({}, cur, {
      routing: fallbackModel ? {
        is_official: true,
        requested_model_id: fallbackModel,
        runtime_model_id: fallbackModel,
        display_model: fallbackModel
      } : null,
      subagents: null,
      quota: null,
      pool_quota: null,
      poolQuota: null
    });
    if (prevPerf && typeof prevPerf === "object") {
      next.performance = Object.assign({}, prevPerf, {
        quota_badge: "",
        quotaBadge: "",
        model_id: fallbackModel || pick(prevPerf, "model_id", "modelId") || "",
        status: pick(prevPerf, "status") === "streaming" ? "ok" : (pick(prevPerf, "status") || "ok")
      });
    }
    if (prevCtx && domModel && domModel !== normalizeDomModelFallback(pick(prevCtx, "model_id", "modelId", "model"))) {
      // 断线时只能确认选中的模型；旧快照的窗口仍属于上一模型。
      next.context = null;
      next.breakdown = null;
    }
    state.metrics = next;
    scheduleRenderMetrics(next);
  }

  function requestMetrics(force) {
    if (state.unmounted) {
      return;
    }
    if (typeof window.__studioBridge !== "function") {
      callOpt("syncOctopusPreference", null);
      callOpt("syncPredictionPreference", null);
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
    var prevConv = state.lastConversationId;
    if (!force && state.metrics && convId === prevConv) {
      return;
    }
    state.lastConversationId = convId;
    if (convId !== prevConv) {
      resetHUDToEmpty(convId);
    }
    var reqGen = ++state.metricsGen;
    var appearanceGen = ++state.appearanceGen;
    var trigger = findModelTrigger(footer);
    var domCtxWin = readModelContextWindow(trigger);
    var domModelLabel = readModelTriggerLabel(trigger);
    callBridge("get_metrics", {
      conversationId: convId,
      domContextWindow: domCtxWin,
      domModelLabel: domModelLabel,
      petHash: state.petHash || ""
    }, 12000)
      .then(function (res) {
        if (state.unmounted || !res) return;
        // 会话推送可能先于这次查询到达；仅窗口级回复能决定此宿主的主题。
        if (appearanceGen === state.appearanceGen) {
          callOpt("syncOctopusPreference", res);
          callOpt("syncFileActionsPreference", res);
          callOpt("syncPredictionPreference", res);
        }
        if (reqGen !== state.metricsGen) return;
        setHudLanguage(pick(res, "language"));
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
      .catch(function (err) {
        if (state.unmounted) return;
        if (appearanceGen === state.appearanceGen) {
          callOpt("syncOctopusPreference", null);
          callOpt("syncPredictionPreference", null);
        }
        if (reqGen !== state.metricsGen) return;
        var msg = err && err.message ? String(err.message) : "";
        if ((err && err.code === "BRIDGE_DISCONNECTED") || msg === "请求 Studio 后端超时" || msg === tHud("errBridgeTimeout") || msg === tHud("errBridgeNotReady")) {
          sanitizeMetricsOnBridgeDisconnect(domModelLabel);
        }
      });
  }
