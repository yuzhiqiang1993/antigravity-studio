  function formatUsageResetDuration(resetAtSeconds) {
    var sec = numVal(resetAtSeconds, 0);
    if (sec <= 0) {
      return "";
    }
    var diffSec = Math.floor(sec - Date.now() / 1000);
    if (diffSec <= 0) {
      return "";
    }
    if (diffSec < 60) {
      return tHud("usageResetsSoon");
    }
    var totalMins = Math.floor(diffSec / 60);
    var days = Math.floor(totalMins / 1440);
    var hours = Math.floor((totalMins % 1440) / 60);
    var mins = totalMins % 60;
    var dur = "";
    if (days > 0) {
      dur = hours > 0 ? tHud("usageDurDayHour", { d: days, h: hours }) : tHud("usageDurDay", { d: days });
    } else if (hours > 0) {
      dur = mins > 0 ? tHud("usageDurHourMin", { h: hours, m: mins }) : tHud("usageDurHour", { h: hours });
    } else {
      dur = tHud("usageDurMin", { m: Math.max(1, mins) });
    }
    return tHud("usageResetsIn", { time: dur });
  }

  function formatUsageResetExactTip(resetAtSeconds) {
    var sec = numVal(resetAtSeconds, 0);
    if (sec <= 0) {
      return "";
    }
    try {
      var target = new Date(sec * 1000);
      if (isNaN(target.getTime())) {
        return "";
      }
      var hh = String(target.getHours()).padStart(2, "0");
      var mm = String(target.getMinutes()).padStart(2, "0");
      var now = new Date();
      var sameDay = target.getFullYear() === now.getFullYear() &&
        target.getMonth() === now.getMonth() &&
        target.getDate() === now.getDate();
      if (sameDay) {
        return tHud("usageResetTodayAt", { time: hh + ":" + mm });
      }
      var md = (target.getMonth() + 1) + "/" + target.getDate();
      return md + " " + hh + ":" + mm;
    } catch (_) {
      return "";
    }
  }

  function formatHudQuotaPercent(pct, exhausted) {
    if (exhausted || !Number.isFinite(pct) || pct <= 0) {
      return "0%";
    }
    if (pct >= 100) {
      return "100%";
    }
    var clamped = Math.min(Math.max(Math.round(pct * 100) / 100, 0.01), 99.99);
    return clamped.toFixed(2) + "%";
  }

  function formatCompactHudQuotaPercent(pct, exhausted) {
    if (exhausted || !Number.isFinite(pct) || pct <= 0) {
      return "0%";
    }
    if (pct >= 100) {
      return "100%";
    }
    if (pct < 10) {
      return Math.max(0.1, Math.round(pct * 10) / 10).toFixed(1) + "%";
    }
    return Math.round(pct) + "%";
  }

  function resolveQuotaNumericTone(pct, exhausted) {
    if (exhausted || !Number.isFinite(pct) || pct <= 5) {
      return "danger";
    }
    if (pct <= 20) {
      return "warn";
    }
    return "ok";
  }

  function parseQuotaWindowData(winData) {
    if (!winData || typeof winData !== "object") {
      return null;
    }
    var exhausted = Boolean(pick(winData, "is_exhausted", "isExhausted"));
    var rawPct = exhausted ? 0 : numVal(pick(winData, "remaining_percent", "remainingPercent"), -1);
    if (rawPct < 0) {
      return null;
    }
    var pct = Math.max(0, Math.min(100, rawPct));
    var resetAt = numVal(pick(winData, "reset_at_seconds", "resetAtSeconds"), 0);
    return {
      pct: pct,
      exhausted: exhausted || pct <= 0,
      resetAt: resetAt,
      tone: resolveQuotaNumericTone(pct, exhausted || pct <= 0),
      compactText: formatCompactHudQuotaPercent(pct, exhausted || pct <= 0),
      exactText: formatHudQuotaPercent(pct, exhausted || pct <= 0)
    };
  }

  function inferQuotaActiveFamily(data, routing, perfData, ctxData, byKey) {
    var quotaData = data ? pick(data, "quota") : null;
    var explicit = String(pick(quotaData, "active_family", "activeFamily") || "").trim().toLowerCase();
    if (explicit && byKey[explicit]) {
      return explicit;
    }
    var modelRaw = String(
      (routing && pick(routing, "runtime_model_id", "runtimeModelId", "upstream_model_id", "upstreamModelId", "requested_model_id", "requestedModelId", "display_model", "displayModel")) ||
      (perfData && pick(perfData, "model_id", "modelId")) ||
      (ctxData && pick(ctxData, "model_id", "modelId", "model_display_name", "modelDisplayName")) ||
      ""
    ).toLowerCase();
    if (modelRaw.indexOf("claude") >= 0 && byKey.claude) {
      return "claude";
    }
    if ((modelRaw.indexOf("gemini") >= 0 || modelRaw.indexOf("gemma") >= 0) && byKey.gemini) {
      return "gemini";
    }
    return byKey.gemini ? "gemini" : (byKey.claude ? "claude" : "");
  }

  function resolveQuotaModelState(data, routing, perfData, ctxData) {
    var quotaData = data ? pick(data, "quota") : null;
    var families = quotaData && Array.isArray(quotaData.families) ? quotaData.families : [];
    var byKey = {};
    for (var i = 0; i < families.length; i++) {
      var item = families[i];
      if (!item || !item.family) {
        continue;
      }
      var key = String(item.family).toLowerCase();
      var fiveHour = parseQuotaWindowData(pick(item, "five_hour", "fiveHour"));
      var weekly = parseQuotaWindowData(pick(item, "weekly"));
      if (fiveHour || weekly) {
        byKey[key] = { family: key, fiveHour: fiveHour, weekly: weekly };
      }
    }
    var isByok = Boolean(routing && pick(routing, "is_official", "isOfficial") === false && pick(routing, "provider_name", "providerName"));
    var activeFamily = isByok ? "" : inferQuotaActiveFamily(data, routing, perfData, ctxData, byKey);
    var activePool = activeFamily ? byKey[activeFamily] : null;
    return {
      hasAny: Boolean(byKey.gemini || byKey.claude),
      isByok: isByok,
      quotaData: quotaData,
      byKey: byKey,
      activeFamily: activeFamily,
      activePool: activePool
    };
  }

  function populateInlineDualQuota(container, poolData, fallbackText, fallbackTone) {
    if (!container) {
      return false;
    }
    while (container.firstChild) {
      container.removeChild(container.firstChild);
    }
    if (!poolData || (!poolData.fiveHour && !poolData.weekly)) {
      if (!fallbackText) {
        return false;
      }
      var single = el("span", "agy-studio-hud-qwin");
      applyQuotaTone(single, fallbackTone);
      single.appendChild(el("span", "agy-studio-hud-qwin-v", fallbackText));
      container.appendChild(single);
      return true;
    }
    var w5 = poolData.fiveHour;
    var ww = poolData.weekly;
    if (w5) {
      var s5 = el("span", "agy-studio-hud-qwin");
      applyQuotaTone(s5, w5.tone);
      s5.appendChild(el("span", "agy-studio-hud-qwin-k", "5h "));
      s5.appendChild(el("span", "agy-studio-hud-qwin-v", w5.compactText));
      container.appendChild(s5);
    }
    if (w5 && ww) {
      container.appendChild(el("span", "agy-studio-hud-qwin-dot", " · "));
    }
    if (ww) {
      var sw = el("span", "agy-studio-hud-qwin");
      applyQuotaTone(sw, ww.tone);
      sw.appendChild(el("span", "agy-studio-hud-qwin-k", tHud("usageWeeklyShort") + " "));
      sw.appendChild(el("span", "agy-studio-hud-qwin-v", ww.compactText));
      container.appendChild(sw);
    }
    return true;
  }

  function syncQuotaMiniBar(track, fill, winData) {
    if (!track || !fill) {
      return;
    }
    if (!winData) {
      setClassFlag(track, "is-hidden", true);
      return;
    }
    setClassFlag(track, "is-hidden", false);
    fill.style.width = Math.max(0, Math.min(100, winData.exhausted ? 0 : winData.pct)).toFixed(1) + "%";
    applyQuotaTone(fill, winData.tone);
  }

  function renderQuotaPopoverWindow(slot, winData) {
    if (!slot || !slot.row) {
      return false;
    }
    if (!winData) {
      setClassFlag(slot.row, "is-hidden", true);
      return false;
    }
    setClassFlag(slot.row, "is-hidden", false);
    setTextIfChanged(slot.pct, winData.exactText);
    applyQuotaTone(slot.pct, winData.tone);
    if (slot.barFill) {
      slot.barFill.style.width = Math.max(0, Math.min(100, winData.exhausted ? 0 : winData.pct)).toFixed(2) + "%";
      applyQuotaTone(slot.barFill, winData.tone);
    }
    var resetText = formatUsageResetDuration(winData.resetAt);
    if (winData.exhausted && resetText) {
      resetText = tHud("usageExhaustedPrefix") + resetText;
    } else if (!resetText && winData.pct >= 100) {
      resetText = tHud("usageFullWindow");
    }
    setTextIfChanged(slot.reset, resetText);
    setClassFlag(slot.reset, "is-hidden", !resetText);
    slot.reset.title = formatUsageResetExactTip(winData.resetAt);
    return true;
  }

  function stopQuotaRefreshTimer() {
    if (state.quotaRefreshTimer) {
      clearInterval(state.quotaRefreshTimer);
      state.quotaRefreshTimer = null;
    }
  }

  function ensureQuotaRefreshTimer() {
    if (state.quotaRefreshTimer || state.unmounted) {
      return;
    }
    state.quotaRefreshTimer = setInterval(function () {
      if (state.unmounted || !state.els || !state.els.quotaPop || !state.els.quotaPop.classList.contains("is-open")) {
        stopQuotaRefreshTimer();
        return;
      }
      if (state.metrics) {
        renderQuotaPopoverContent(state.els, state.metrics, state.lastQuotaState);
      }
    }, 30000);
  }

  function alignQuotaPopover() {
    var els = state.els;
    if (!els || !els.quotaPop || !els.topInner || !els.quotaTrigger) {
      return;
    }
    try {
      var innerRect = els.topInner.getBoundingClientRect();
      var trigRect = els.quotaTrigger.getBoundingClientRect();
      if (innerRect && trigRect && innerRect.width > 0 && trigRect.width > 0) {
        var popW = Math.min(innerRect.width, 332);
        var center = (trigRect.left - innerRect.left) + trigRect.width / 2;
        var clampedLeft = Math.max(0, Math.min(center - popW / 2, Math.max(0, innerRect.width - popW)));
        els.quotaPop.style.left = Math.round(clampedLeft) + "px";
        els.quotaPop.style.right = "auto";
        return;
      }
    } catch (_) {
      // 忽略布局测量异常
    }
    els.quotaPop.style.left = "0px";
    els.quotaPop.style.right = "auto";
  }

  function renderQuotaPopoverContent(e, rootData, qState) {
    if (!e || !e.quotaPop || !e.quotaPools) {
      return;
    }
    if (!qState || !qState.hasAny) {
      setClassFlag(e.quotaPop, "is-open", false);
      setClassFlag(e.quotaTrigger, "is-open", false);
      stopQuotaRefreshTimer();
      return;
    }
    var rawEmail = String(pick(qState.quotaData, "account_email", "accountEmail") || "").trim();
    var isRelayed = Boolean(pick(qState.quotaData, "is_relayed", "isRelayed"));
    var displayEmail = detectHostPrivacyMode(rootData) ? maskHudEmail(rawEmail) : rawEmail;
    var accText = displayEmail ? (isRelayed ? "⇄ " + displayEmail : displayEmail) : "";
    setTextIfChanged(e.quotaPopAcc, accText);
    setClassFlag(e.quotaPopAcc, "is-hidden", !accText);
    e.quotaPopAcc.title = displayEmail && isRelayed ? tHud("usageRelayedTip", { acc: displayEmail }) : displayEmail;

    var order = qState.activeFamily === "claude" ? ["claude", "gemini"] : ["gemini", "claude"];
    for (var i = 0; i < order.length; i++) {
      var key = order[i];
      var poolSlot = e.quotaPools[key];
      if (!poolSlot) {
        continue;
      }
      var poolData = qState.byKey[key];
      var has5h = renderQuotaPopoverWindow(poolSlot.fiveHour, poolData ? poolData.fiveHour : null);
      var hasWk = renderQuotaPopoverWindow(poolSlot.weekly, poolData ? poolData.weekly : null);
      var visible = has5h || hasWk;
      setClassFlag(poolSlot.block, "is-hidden", !visible);
      if (visible) {
        var isActive = qState.activeFamily === key;
        setClassFlag(poolSlot.block, "is-secondary", Boolean(qState.activeFamily && !isActive));
        setClassFlag(poolSlot.activeTag, "is-hidden", !isActive);
      }
    }
    var leadSlot = e.quotaPools[order[0]];
    if (e.quotaPoolsWrap && leadSlot && leadSlot.block && leadSlot.block.parentNode === e.quotaPoolsWrap && e.quotaPoolsWrap.firstChild !== leadSlot.block) {
      e.quotaPoolsWrap.removeChild(leadSlot.block);
      e.quotaPoolsWrap.insertBefore(leadSlot.block, e.quotaPoolsWrap.firstChild);
    }
    var hasPerf = Boolean(rootData && pick(rootData, "source_kind", "sourceKind") !== "empty" && hasSnapshotFields(pick(rootData, "performance", "metrics")));
    setClassFlag(e.quotaJumpBtn, "is-hidden", !hasPerf);
  }

  function renderFoldEarQuota(e, poolData, fallbackText, fallbackTone) {
    if (!e || !e.foldEarQuota) {
      return;
    }
    var earText = "";
    var earTone = "";
    if (poolData && (poolData.fiveHour || poolData.weekly)) {
      var w5 = poolData.fiveHour;
      var ww = poolData.weekly;
      var chosen = null;
      var prefix = "";
      if (w5 && ww) {
        if ((ww.exhausted ? 0 : ww.pct) <= (w5.exhausted ? 0 : w5.pct)) {
          chosen = ww;
          prefix = tHud("usageWeeklyShort") + " ";
        } else {
          chosen = w5;
          prefix = "5h ";
        }
      } else if (ww) {
        chosen = ww;
        prefix = tHud("usageWeeklyShort") + " ";
      } else if (w5) {
        chosen = w5;
        prefix = "5h ";
      }
      if (chosen) {
        earText = prefix + chosen.compactText;
        earTone = chosen.tone;
      }
    } else if (fallbackText) {
      earText = fallbackText;
      earTone = fallbackTone;
    }
    setTextIfChanged(e.foldEarQuota, earText);
    setClassFlag(e.foldEarQuota, "is-hidden", !earText);
    applyQuotaTone(e.foldEarQuota, earTone);
  }

  function renderQuotaTelemetry(e, data, routing, perfData, ctxData, fallbackQuotaText) {
    if (!e || !e.quotaTrigger) {
      return null;
    }
    var qState = resolveQuotaModelState(data, routing, perfData, ctxData);
    state.lastQuotaState = qState;
    var activePool = qState.activePool;
    var fallbackText = qState.isByok ? "" : String(fallbackQuotaText || "").trim();
    var fallbackTone = resolveQuotaTone(fallbackText);

    var showTrigger = Boolean((activePool && (activePool.fiveHour || activePool.weekly)) || fallbackText);
    setClassFlag(e.quotaTrigger, "is-hidden", !showTrigger);
    setClassFlag(e.quotaTrigger, "is-readonly", !qState.hasAny);

    var hasBars = Boolean(activePool && (activePool.fiveHour || activePool.weekly));
    setClassFlag(e.quotaBars, "is-hidden", !hasBars);
    syncQuotaMiniBar(e.qbar5hTrack, e.qbar5hFill, activePool ? activePool.fiveHour : null);
    syncQuotaMiniBar(e.qbarWkTrack, e.qbarWkFill, activePool ? activePool.weekly : null);

    populateInlineDualQuota(e.quotaPill, activePool, fallbackText, fallbackTone);
    setClassFlag(e.quotaPill, "is-hidden", !showTrigger);
    if (activePool) {
      var tipParts = [];
      if (activePool.fiveHour) {
        tipParts.push("5h " + activePool.fiveHour.exactText);
      }
      if (activePool.weekly) {
        tipParts.push(tHud("usageWeeklyLimit") + " " + activePool.weekly.exactText);
      }
      e.quotaTrigger.title = tipParts.join(" · ") + (qState.hasAny ? " · " + tHud("quotaClickTip") : "");
      e.quotaTrigger.setAttribute("aria-label", e.quotaTrigger.title);
    } else {
      e.quotaTrigger.title = fallbackText ? tHud("availableQuotaTip", { val: fallbackText }) : "";
      e.quotaTrigger.setAttribute("aria-label", e.quotaTrigger.title);
    }

    var hasHopQuota = populateInlineDualQuota(e.hopQuotaNode, activePool, fallbackText, fallbackTone);
    setClassFlag(e.hopQuotaNode, "is-hidden", !hasHopQuota);
    setClassFlag(e.hopQuotaNode, "is-clickable", Boolean(hasHopQuota && qState.hasAny));
    var hasFoldQuota = populateInlineDualQuota(e.foldRouteQuota, activePool, fallbackText, fallbackTone);
    setClassFlag(e.foldRouteQuota, "is-hidden", !hasFoldQuota);
    renderFoldEarQuota(e, activePool, fallbackText, fallbackTone);
    renderQuotaPopoverContent(e, data, qState);
    return qState;
  }

  function clearQuotaTelemetry(e) {
    state.lastQuotaState = null;
    stopQuotaRefreshTimer();
    if (!e || !e.quotaTrigger) {
      return;
    }
    setClassFlag(e.quotaTrigger, "is-hidden", true);
    setClassFlag(e.quotaTrigger, "is-open", false);
    setClassFlag(e.quotaBars, "is-hidden", true);
    if (e.quotaPill) {
      while (e.quotaPill.firstChild) {
        e.quotaPill.removeChild(e.quotaPill.firstChild);
      }
      setClassFlag(e.quotaPill, "is-hidden", true);
    }
    if (e.hopQuotaNode) {
      while (e.hopQuotaNode.firstChild) {
        e.hopQuotaNode.removeChild(e.hopQuotaNode.firstChild);
      }
      setClassFlag(e.hopQuotaNode, "is-hidden", true);
      setClassFlag(e.hopQuotaNode, "is-clickable", false);
    }
    if (e.foldRouteQuota) {
      while (e.foldRouteQuota.firstChild) {
        e.foldRouteQuota.removeChild(e.foldRouteQuota.firstChild);
      }
      setClassFlag(e.foldRouteQuota, "is-hidden", true);
    }
    if (e.foldEarQuota) {
      setTextIfChanged(e.foldEarQuota, "");
      setClassFlag(e.foldEarQuota, "is-hidden", true);
    }
    if (e.quotaPop) {
      setClassFlag(e.quotaPop, "is-open", false);
    }
  }
