  function syncPrivacyButtonState(active) {
    var e = state.els;
    if (!e || !e.privacyBtn || !e.privacySvg) {
      return;
    }
    var on = Boolean(active);
    setClassFlag(e.privacyBtn, "is-active", on);
    e.privacyBtn.setAttribute("aria-pressed", on ? "true" : "false");
    var tip = tHud(on ? "privacyDisableTitle" : "privacyEnableTitle");
    if (e.privacyBtn.title !== tip) {
      e.privacyBtn.title = tip;
      e.privacyBtn.setAttribute("aria-label", tip);
    }
    if (e.privacySvg.__hudPrivacyOn === on) {
      return;
    }
    e.privacySvg.__hudPrivacyOn = on;
    while (e.privacySvg.firstChild) {
      e.privacySvg.removeChild(e.privacySvg.firstChild);
    }
    if (on) {
      e.privacySvg.appendChild(svgEl("path", { d: "M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .696 10.747 10.747 0 0 1-1.444 2.49" }));
      e.privacySvg.appendChild(svgEl("path", { d: "M14.084 14.158a3 3 0 0 1-4.242-4.242" }));
      e.privacySvg.appendChild(svgEl("path", { d: "M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.696 10.75 10.75 0 0 1 4.446-5.143" }));
      e.privacySvg.appendChild(svgEl("path", { d: "m2 2 20 20" }));
      return;
    }
    e.privacySvg.appendChild(svgEl("path", { d: "M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0" }));
    e.privacySvg.appendChild(svgEl("circle", { cx: 12, cy: 12, r: 3 }));
  }

  function toggleHudPrivacy() {
    var next = !detectHostPrivacyMode(state.metrics);
    state.manualPrivacy = next;
    state.lastHostPrivacy = next;
    writePrivacyPref(next);
    syncPrivacyButtonState(next);
    if (state.metrics) {
      renderMetrics(state.metrics);
    }
  }

  var hudSourceLabel = hudLabelLookup([
    "newChat", "syncing", "sourceGatewayLive", "sourceLiveSync", "sourceLocalEstimate", "sourceStreaming"
  ]);

  function renderMetrics(data) {
    if (!state.els || !data) {
      return;
    }
    var e = state.els;
    state.framePrivacy = null;
    var privacy = detectHostPrivacyMode(data);
    state.framePrivacy = privacy;
    try {
      syncPrivacyButtonState(privacy);
      var ctxData = pick(data, "context", "breakdown");
      var perfData = pick(data, "performance", "metrics");
      var rootSrcKind = pick(data, "source_kind", "sourceKind") || "";
      var rawRootSrcLabel = pick(data, "source_label", "sourceLabel") || "";
      var rootSrcLabel = isHiddenOriginLabel(rawRootSrcLabel) ? "" : hudSourceLabel(rawRootSrcLabel);

      var curOptEntry = state.optimizeByConv.size > 0
        ? state.optimizeByConv.get(getOptimizeScopeKey(state.observedFooter))
        : null;
      if (!(curOptEntry && curOptEntry.optimizing) && e.optBtn && !e.optBtn.classList.contains("is-success") && !e.optBtn.classList.contains("is-error")) {
        syncOptimizeTooltip("idle");
      }
      if (typeof syncOptimizePresetTriggerState === "function") {
        syncOptimizePresetTriggerState();
      }
      if (state.optPresetPop && state.optPresetPop.classList.contains("is-open") && typeof renderOptimizePresetPopover === "function") {
        renderOptimizePresetPopover();
      }

      // 1. 渲染底部上下文窗口环与比例摘要（已用/上限合并于底部圆环旁）
      var hasCtx = rootSrcKind !== "empty" && hasSnapshotFields(ctxData);
      renderContextRing(e, ctxData, perfData, hasCtx, rootSrcLabel, data);

      // 2. 渲染顶部外槽顶眉（全链路调度身份链 + 所属子代理 + 纯数字遥测轨）与折叠摘要
      var subagentsData = pick(data, "subagents");
      var activeSubCount = subagentsData ? Math.max(0, numVal(pick(subagentsData, "active_count", "activeCount"), 0)) : 0;
      var hostRunning = detectHostComposerRunning(state.observedFooter || findComposerFooter());
      state.lastHostRunning = hostRunning;
      var view = { data, ctxData, perfData, rootSrcKind, rootSrcLabel, hasCtx, subagentsData, activeSubCount, hostRunning };
      var hasPerf = rootSrcKind !== "empty" && hasSnapshotFields(perfData);
      if (!hasPerf) {
        renderWithoutPerformance(e, view);
      } else {
        renderPerformanceMetrics(e, view);
      }
      callOpt("syncOctopus");
      callOpt("syncPromptPrediction", view);
    } finally {
      state.framePrivacy = null;
    }
  }

  function applyEmptyQuotaAccount(e, data, quotaData, ctxData) {
    var rawQuotaEmail = String(pick(quotaData, "account_email", "accountEmail") || "").trim();
    var quotaEmail = detectHostPrivacyMode(data) ? maskHudEmail(rawQuotaEmail) : rawQuotaEmail;
    var quotaRelayed = Boolean(pick(quotaData, "is_relayed", "isRelayed"));
    setClassFlag(e.relayMark, "is-hidden", !(quotaRelayed && quotaEmail));
    setTextIfChanged(e.accountName, quotaEmail);
    setClassFlag(e.accountName, "is-hidden", !quotaEmail);
    setClassFlag(e.accountPill, "is-hidden", !quotaEmail);
    e.accountPill.title = quotaEmail;
    renderQuotaTelemetry(e, data, null, null, ctxData, "");
  }

  function hudFooterLayoutSig(e) {
    var avgHidden = !e.sessionAvg || e.sessionAvg.classList.contains("is-hidden");
    var avgLens = "";
    if (!avgHidden && Array.isArray(e.sessionAvgItems)) {
      for (var i = 0; i < e.sessionAvgItems.length; i += 1) {
        var it = e.sessionAvgItems[i];
        avgLens += (!it || !it.wrap || it.wrap.classList.contains("is-hidden")) ? "0," : String(it.val && it.val.textContent ? it.val.textContent.length : 0) + ",";
      }
    }
    var ctxHidden = !e.ctxSeg || e.ctxSeg.classList.contains("is-hidden");
    var pctLen = !ctxHidden && e.pctLabel && e.pctLabel.textContent ? e.pctLabel.textContent.length : 0;
    var capLen = !ctxHidden && e.capLabel && e.capLabel.textContent ? e.capLabel.textContent.length : 0;
    var optHidden = !e.optBtn || e.optBtn.classList.contains("is-hidden");
    var emptyFlag = e.hud && e.hud.classList.contains("is-empty") ? "1" : "0";
    return emptyFlag + "|" + (avgHidden ? "1" : "0") + ":" + avgLens + "|" + (ctxHidden ? "1" : "0") + ":" + pctLen + ":" + capLen + "|" + (optHidden ? "1" : "0");
  }

  function syncCompactModeIfLayoutChanged(e) {
    if (!state.observedFooter) return;
    var sig = hudFooterLayoutSig(e);
    if (!state.hudFitInitialized || sig !== state.lastHudLayoutSig) {
      state.lastHudLayoutSig = sig;
      updateCompactMode(state.observedFooter);
    }
  }

  function renderWithoutPerformance(e, view) {
    var { data, ctxData, rootSrcKind, rootSrcLabel, hasCtx, subagentsData, activeSubCount, hostRunning } = view;
    stopLiveDurationTimer();
    state.liveTimerAnchor = null;
    state.liveLatencyBase = null;
    var dataConvId = sanitizeConvId(pick(data, "conversation_id", "conversationId") || "");
    var isUnboundNewChat = rootSrcKind === "empty" && !dataConvId && !state.lastConversationId;
    var emptyHasSubLive = !isUnboundNewChat && (activeSubCount > 0 || hostRunning);
    var subOnlyTokens = isUnboundNewChat ? 0 : (subagentsData ? numVal(pick(subagentsData, "total_tokens", "totalTokens"), 0) : 0);
    var subOnlyCost = isUnboundNewChat ? 0 : (subagentsData ? numVal(pick(subagentsData, "estimated_cost_usd", "estimatedCostUsd"), 0) : 0);
    var hasRouting = rootSrcKind !== "empty" && hasSnapshotFields(data.routing);
    var quotaData = data ? pick(data, "quota") : null;
    var hasQuota = Boolean(quotaData && Array.isArray(quotaData.families) && quotaData.families.length > 0);
    var empty = isUnboundNewChat || (!hasCtx && !emptyHasSubLive && !hasRouting && subOnlyTokens <= 0 && subOnlyCost <= 0);
    var emptyStatus = resolveTopStatusDisplay({
      hasPerf: false,
      hasCtx: hasCtx,
      rootSrcKind: rootSrcKind,
      srcLabel: rootSrcLabel,
      activeSubagentCount: isUnboundNewChat ? 0 : activeSubCount,
      hostRunning: isUnboundNewChat ? false : hostRunning
    });
    applyTopStatusDisplay(e, emptyStatus, (emptyStatus.isSubagentLive || emptyStatus.isHostLive) ? "streaming" : "", emptyStatus.title, rootSrcLabel || emptyStatus.popBadge);
    renderRoutingTelemetry(e, data, null, ctxData, rootSrcKind, "");
    if (empty && hasQuota) {
      applyEmptyQuotaAccount(e, data, quotaData, ctxData);
    }
    renderPoolQuota(e, data);
    var isQuotaOnly = empty && hasQuota;
    setClassFlag(e.hud, "is-streaming", emptyHasSubLive);
    setClassFlag(e.hud, "is-empty", empty);
    setClassFlag(e.top, "is-streaming", emptyHasSubLive);
    setClassFlag(e.top, "is-empty", empty && !isQuotaOnly);
    setClassFlag(e.top, "is-quota-only", isQuotaOnly);
    renderSubagents(e, subagentsData, data);

    setKVItem(e.inKV, "-", "", true);
    setKVItem(e.outKV, "-", "", true);
    setClassFlag(e.outKV.val, "is-live", false);
    setKVItem(e.cacheKV, "-", "", true);
    applyQuotaTone(e.cacheKV.val, "");
    setKVItem(e.ttftKV, "-", "", true);
    setClassFlag(e.ttftKV.wrap, "is-hidden", false);
    setKVItem(e.durKV, "-", "", true);
    setClassFlag(e.durKV.wrap, "is-hidden", false);
    setClassFlag(e.durKV.val, "is-live", false);
    setKVItem(e.tpsKV, "-", "", true);
    setClassFlag(e.tpsKV.wrap, "is-hidden", false);
    setClassFlag(e.tpsKV.val, "is-live", false);
    setClassFlag(e.mHair, "is-hidden", false);
    syncMetricsTotals(
      e,
      subOnlyTokens > 0 ? formatTokens(subOnlyTokens) : "-",
      subOnlyTokens > 0 ? tHud("subagentUsageTip", { val: formatTokens(subOnlyTokens) }) : "",
      subOnlyCost > 0 ? formatCost(subOnlyCost) : "-",
      subOnlyCost > 0 ? tHud("subagentCostTip", { val: formatCost(subOnlyCost) }) : ""
    );

    [e.foldSumIO, e.foldSumCache, e.foldSumTtft, e.foldSumDur, e.foldSumTps].forEach(function (cell) {
      setFoldMetricCell(cell, "-", true, false);
    });
    renderSessionAverages(e, 0, 0, 0);
    var subFoldParts = [];
    if (subOnlyTokens > 0) subFoldParts.push(formatTokens(subOnlyTokens));
    if (subOnlyCost > 0) subFoldParts.push(formatCost(subOnlyCost));
    setFoldMetricCell(e.foldSumUsage, subFoldParts.length > 0 ? subFoldParts.join(" · ") : "-", subFoldParts.length === 0, false);

    [e.mxInput, e.mxCache, e.mxOutput, e.mxTtft, e.mxDur, e.mxTps].forEach(function (row) {
      setTraceCell(row.turn, "-", "", "", "");
      setTraceCell(row.sess, "-", "", "", "");
    });
    var noPerfSteps = ctxData ? numVal(pick(ctxData, "steps_count", "stepsCount"), 0) : 0;
    var noPerfText = noPerfSteps > 0 ? formatTurnShortLabel(noPerfSteps) : "";
    setTextIfChanged(e.stepsTail, noPerfText);
    setClassFlag(e.stepsTail, "is-hidden", !noPerfText);
    e.stepsTail.title = noPerfSteps > 0 ? tHud("stepsOnlyTitle", { count: noPerfSteps }) : "";
    var subHeroUsage = subOnlyTokens > 0 ? formatTokens(subOnlyTokens) : "-";
    setTextIfChanged(e.popTotalUsage, subHeroUsage);
    setClassFlag(e.popTotalUsage, "is-muted", subHeroUsage === "-");
    var noPerfHeroSub = noPerfSteps > 0 ? formatStepsLabel(noPerfSteps) : "";
    setTextIfChanged(e.heroUsageSub, noPerfHeroSub);
    setClassFlag(e.heroUsageSub, "is-hidden", !noPerfHeroSub);
    var subHeroCost = subOnlyCost > 0 ? formatCost(subOnlyCost) : "-";
    setTextIfChanged(e.heroSessCost, subHeroCost);
    setClassFlag(e.heroSessCost, "is-muted", subHeroCost === "-");
    setTextIfChanged(e.heroTurnCostSub, "");
    setClassFlag(e.heroTurnCostSub, "is-hidden", true);
    syncCompactModeIfLayoutChanged(e);
  }

  function renderPerformanceMetrics(e, view) {
    var { data, perfData, ctxData, rootSrcKind, rootSrcLabel, subagentsData } = view;
    var quotaBadge = String(pick(perfData, "quota_badge", "quotaBadge") || "").trim();
    var perfStatus = pick(perfData, "status") || "ok";
    var rawPerfSrcLabel = pick(perfData, "source_label", "sourceLabel") || pick(data, "source_label", "sourceLabel") || "";
    var perfSrcLabel = isHiddenOriginLabel(rawPerfSrcLabel) ? "" : (rawPerfSrcLabel || rootSrcLabel || tHud("currentSession"));
    var isStreaming = perfStatus === "streaming";
    var liveStatus = renderPerformanceStatus(e, view, perfStatus, perfSrcLabel, isStreaming);
    var turn = renderTurnTokens(e, perfData, isStreaming);
    var latency = renderTurnLatency(e, perfData, isStreaming, liveStatus);
    var usage = renderUsageTotals(e, perfData, turn);

    renderRoutingTelemetry(e, data, perfData, ctxData, rootSrcKind, quotaBadge);
    renderPoolQuota(e, data);
    renderSubagents(e, subagentsData, data);

    renderFoldSummary(e, turn, latency, usage, Boolean(e.durKV && e.durKV.val && e.durKV.val.classList.contains("is-live")));
    renderTokenTrace(e, perfData, turn, usage.sessTokens, isStreaming);
    renderLatencyTrace(e, perfData, latency, isStreaming, liveStatus);
    renderSessionSummary(e, perfData, ctxData, turn, usage);
    syncCompactModeIfLayoutChanged(e);
  }

  function renderPerformanceStatus(e, view, perfStatus, perfSrcLabel, isStreaming) {
    var { hasCtx, rootSrcKind, rootSrcLabel, activeSubCount, hostRunning, perfData } = view;
    var errHint = pick(perfData, "error_hint", "errorHint") || "";
    var perfActionKind = String(pick(perfData, "action_kind", "actionKind") || "").trim().toLowerCase();
    var perfActionLabel = String(pick(perfData, "action_label", "actionLabel") || "").trim();
    var perfActionTarget = String(pick(perfData, "action_target", "actionTarget") || "").trim();
    var hasAnyLive = isStreaming || activeSubCount > 0 || (hostRunning && !TOP_ALERT_KEYS[perfStatus]);
    setClassFlag(e.hud, "is-streaming", hasAnyLive);
    setClassFlag(e.hud, "is-empty", false);
    setClassFlag(e.top, "is-streaming", hasAnyLive);
    setClassFlag(e.top, "is-empty", false);
    setClassFlag(e.top, "is-quota-only", false);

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
    var chipAlertStatus = isStreaming
      ? (perfActionKind === "retrying" ? "retrying" : perfStatus)
      : ((liveStatus.isSubagentLive || liveStatus.isHostLive) ? "streaming" : perfStatus);
    applyTopStatusDisplay(
      e,
      liveStatus,
      chipAlertStatus,
      errHint || (isStreaming && perfActionTarget ? liveStatus.topText + " · " + perfActionTarget : liveStatus.title),
      hudSourceLabel(perfSrcLabel || rootSrcLabel)
    );
    return liveStatus;
  }
