  function syncTopContextControl(e, visible, pct, pctDisplay, color) {
    if (!e || !e.topCtxBtn) {
      return;
    }
    setClassFlag(e.topCtxBtn, "is-hidden", !visible);
    if (!visible) {
      if (e.topCtxRingFill && e.topCtxCircumference) {
        e.topCtxRingFill.style.strokeDashoffset = e.topCtxCircumference.toFixed(2);
        e.topCtxRingFill.style.stroke = "var(--hud-ring-ok)";
      }
      setTextIfChanged(e.topCtxPct, "--%");
      e.topCtxBtn.style.color = "";
      return;
    }
    if (e.topCtxRingFill && e.topCtxCircumference) {
      e.topCtxRingFill.style.strokeDashoffset = (e.topCtxCircumference * (1 - pct / 100)).toFixed(2);
      e.topCtxRingFill.style.stroke = color;
    }
    setTextIfChanged(e.topCtxPct, pctDisplay);
    e.topCtxBtn.style.color = color === "var(--hud-ring-ok)" ? "" : color;
  }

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

  function renderUsageWindowRow(slot, winData) {
    if (!slot || !slot.row) {
      return false;
    }
    if (!winData || typeof winData !== "object") {
      setClassFlag(slot.row, "is-hidden", true);
      return false;
    }
    var rawPct = numVal(pick(winData, "remaining_percent", "remainingPercent"), -1);
    var exhausted = Boolean(pick(winData, "is_exhausted", "isExhausted"));
    if (exhausted) {
      rawPct = 0;
    }
    if (rawPct < 0) {
      setClassFlag(slot.row, "is-hidden", true);
      return false;
    }
    var pct = Math.max(0, Math.min(100, rawPct));
    var pctStr = formatHudQuotaPercent(pct, exhausted);
    var color = "var(--hud-ring-ok)";
    var tone = "ok";
    if (pct <= 5) {
      color = "var(--hud-ring-danger)";
      tone = "danger";
    } else if (pct <= 20) {
      color = "var(--hud-ring-warn)";
      tone = "warn";
    }

    setClassFlag(slot.row, "is-hidden", false);
    setTextIfChanged(slot.pctText, tHud("usageLeft", { pct: pctStr }));
    applyQuotaTone(slot.pctText, tone);
    if (slot.ringFill && slot.circumference) {
      slot.ringFill.style.strokeDashoffset = (slot.circumference * (1 - pct / 100)).toFixed(2);
      slot.ringFill.style.stroke = color;
    }
    var resetText = formatUsageResetDuration(pick(winData, "reset_at_seconds", "resetAtSeconds"));
    setTextIfChanged(slot.reset, resetText);
    setClassFlag(slot.reset, "is-hidden", !resetText);
    return true;
  }

  function renderContextUsageQuota(e, rootData) {
    if (!e || !e.usageSec || !e.usageFamilies) {
      return;
    }
    var quotaData = rootData ? pick(rootData, "quota") : null;
    var families = quotaData && Array.isArray(quotaData.families) ? quotaData.families : [];
    var byKey = {};
    for (var i = 0; i < families.length; i++) {
      var item = families[i];
      if (!item || !item.family) {
        continue;
      }
      byKey[String(item.family).toLowerCase()] = item;
    }

    var anyVisible = false;
    var order = ["gemini", "claude"];
    for (var j = 0; j < order.length; j++) {
      var key = order[j];
      var blockObj = e.usageFamilies[key];
      if (!blockObj) {
        continue;
      }
      var famData = byKey[key];
      var hasWeekly = renderUsageWindowRow(blockObj.weekly, famData ? pick(famData, "weekly") : null);
      var hasFiveHour = renderUsageWindowRow(blockObj.fiveHour, famData ? pick(famData, "five_hour", "fiveHour") : null);
      var showFam = hasWeekly || hasFiveHour;
      setClassFlag(blockObj.block, "is-hidden", !showFam);
      if (showFam) {
        anyVisible = true;
      }
    }

    setClassFlag(e.usageSec, "is-hidden", !anyVisible);
    if (!anyVisible || !e.usageAccBadge) {
      return;
    }
    var rawEmail = String(pick(quotaData, "account_email", "accountEmail") || "").trim();
    var isRelayed = Boolean(pick(quotaData, "is_relayed", "isRelayed"));
    var displayEmail = detectHostPrivacyMode(rootData) ? maskHudEmail(rawEmail) : rawEmail;
    var badgeText = displayEmail ? (isRelayed ? "⇄ " + displayEmail : displayEmail) : "";
    setTextIfChanged(e.usageAccBadge, badgeText);
    setClassFlag(e.usageAccBadge, "is-hidden", !badgeText);
    e.usageAccBadge.title = displayEmail && isRelayed ? tHud("usageRelayedTip", { acc: displayEmail }) : displayEmail;
  }

  function renderStackedContextBar(e, segments, totalBase, fallbackPct, fallbackColor) {
    if (!e || !e.ctxBarSegsWrap || !e.ctxBarSegs) {
      return;
    }
    var useSegments = Array.isArray(segments) && segments.length > 0 && totalBase > 0;
    setClassFlag(e.ctxBarSegsWrap, "is-hidden", !useSegments);
    setClassFlag(e.ctxBarFill, "is-hidden", useSegments);
    if (!useSegments) {
      e.ctxBarFill.style.width = fallbackPct.toFixed(1) + "%";
      e.ctxBarFill.style.backgroundColor = fallbackColor;
      for (var k = 0; k < e.ctxBarSegs.length; k++) {
        setClassFlag(e.ctxBarSegs[k], "is-hidden", true);
        e.ctxBarSegs[k].style.width = "0%";
      }
      return;
    }
    var remainingPct = 100;
    for (var i = 0; i < e.ctxBarSegs.length; i++) {
      var segNode = e.ctxBarSegs[i];
      var seg = segments[i];
      if (!seg || seg.tokens <= 0 || remainingPct <= 0) {
        setClassFlag(segNode, "is-hidden", true);
        segNode.style.width = "0%";
        continue;
      }
      var share = Math.min(remainingPct, Math.max(0.6, (seg.tokens / totalBase) * 100));
      remainingPct = Math.max(0, remainingPct - share);
      setClassFlag(segNode, "is-hidden", false);
      segNode.style.width = share.toFixed(2) + "%";
      segNode.style.backgroundColor = seg.color;
    }
  }

  function renderContextRing(e, ctxData, perfData, hasCtx, rootSrcLabel, rootData) {
    setClassFlag(e.ctxSeg, "is-hidden", !hasCtx);
    syncHudSepVisibility(e);
    renderContextUsageQuota(e, rootData);
    if (!hasCtx) {
      setClassFlag(e.ctxSeg, "is-open", false);
      syncTopContextControl(e, false, 0, "--%", "var(--hud-ok)");
      e.ringFill.style.strokeDashoffset = e.circumference.toFixed(2);
      e.ringFill.style.stroke = "var(--hud-ok)";
      setTextIfChanged(e.pctLabel, "--%");
      setTextIfChanged(e.capLabel, "");
      setClassFlag(e.capSep, "is-hidden", true);
      setClassFlag(e.capLabel, "is-hidden", true);
      renderStackedContextBar(e, null, 0, 0, "var(--hud-ok)");
      e.ctxBarThreshold.style.display = "none";
      setTextIfChanged(e.ctxPopPct, "--%");
      e.ctxPopPct.style.color = "";
      setTextIfChanged(e.ctxPopRatio, "");
      setClassFlag(e.ctxPopRatio, "is-hidden", true);
      setTextIfChanged(e.ctxModelBadge, "");
      setClassFlag(e.ctxModelBadge, "is-hidden", true);
      setTextIfChanged(e.ctxSourceBadge, "");
      setClassFlag(e.ctxSourceBadge, "is-hidden", true);
      applyAlertStyle(e.ctxSourceBadge, "");
      for (var h = 0; h < e.ctxRowItems.length; h++) {
        setRowItem(e.ctxRowItems[h], false);
      }
      if (e.ctxFreeRow) {
        setClassFlag(e.ctxFreeRow.row, "is-hidden", true);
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
      pct = limit > 0 ? Math.max(0, Math.min(100, numVal(pct, 0))) : 0;

      var earlyPerfStatus = perfData ? (pick(perfData, "status") || "") : "";
      var color = "var(--hud-ring-ok)";
      if (earlyPerfStatus === "context_overflow" || pct >= 95) {
        color = "var(--hud-ring-danger)";
      } else if ((compThreshold > 0 && used >= compThreshold) || pct >= 80) {
        color = "var(--hud-ring-warn)";
      }

      var offset = e.circumference * (1 - pct / 100);
      e.ringFill.style.strokeDashoffset = offset.toFixed(2);
      e.ringFill.style.stroke = color;
      var pctDisplay = limit > 0 ? (pct >= 10 || pct === 0 ? Math.round(pct) : pct.toFixed(1)) + "%" : "--%";
      setTextIfChanged(e.pctLabel, pctDisplay);
      syncTopContextControl(e, true, pct, pctDisplay, color);

      var ctxModel = pick(ctxData, "model_display_name", "modelDisplayName") || pick(ctxData, "model_id", "modelId", "model") || "";
      var ctxSummary = limit > 0 ? formatTokens(used) + "/" + formatTokens(limit) : (used > 0 ? formatTokens(used) : "");
      setTextIfChanged(e.capLabel, ctxSummary);
      setClassFlag(e.capSep, "is-hidden", !ctxSummary);
      setClassFlag(e.capLabel, "is-hidden", !ctxSummary);

      setTextIfChanged(e.ctxPopPct, limit > 0 ? tHud("ctxUsedPct", { pct: pctDisplay }) : pctDisplay);
      e.ctxPopPct.style.color = color === "var(--hud-ring-ok)" ? "" : color;
      var ratioText = limit > 0 ? tHud("ctxRatioTokens", { used: formatTokens(used), limit: formatTokens(limit) }) : (used > 0 ? formatTokens(used) : "");
      setTextIfChanged(e.ctxPopRatio, ratioText);
      setClassFlag(e.ctxPopRatio, "is-hidden", !ratioText);

      if (limit > 0 && compThreshold > 0 && compThreshold < limit && used < compThreshold) {
        e.ctxBarThreshold.style.left = Math.min(99, Math.max(1, (compThreshold / limit) * 100)).toFixed(1) + "%";
        e.ctxBarThreshold.style.display = "block";
        e.ctxBarThreshold.title = tHud("ctxCompactTip", { val: formatTokens(compThreshold) });
      } else {
        e.ctxBarThreshold.style.display = "none";
      }

      var isStreamingCtx = Boolean(perfData && pick(perfData, "status") === "streaming");
      var rawCtxSrc = isStreamingCtx ? (pick(ctxData, "source_label", "sourceLabel") || rootSrcLabel || "") : "";
      var ctxSrcLabel = isStreamingCtx && !isHiddenOriginLabel(rawCtxSrc) ? rawCtxSrc : "";
      setTextIfChanged(e.ctxModelBadge, ctxModel);
      setClassFlag(e.ctxModelBadge, "is-hidden", !ctxModel);
      e.ctxModelBadge.title = ctxModel;
      setTextIfChanged(e.ctxSourceBadge, ctxSrcLabel);
      setClassFlag(e.ctxSourceBadge, "is-hidden", !ctxSrcLabel);
      applyAlertStyle(e.ctxSourceBadge, isStreamingCtx ? "streaming" : "");

      var segments = renderContextRows(e, ctxData, perfData, used, compThreshold, limit, remaining);
      renderStackedContextBar(e, segments, limit, pct, color);
    }
  }

  function renderContextRows(e, ctxData, perfData, used, compThreshold, limit, remaining) {
    var breakdownKind = pick(ctxData, "breakdown_kind", "breakdownKind") || "";
    var items = e.ctxRowItems;
    var isExact = breakdownKind === "gateway_5" || breakdownKind === "conversation_6";
    setClassFlag(e.ctxRows, "is-generic", !isExact);
    for (var m = 0; m < items.length; m++) {
      if (items[m] && items[m].row) {
        setClassFlag(items[m].row, "is-meta", !isExact && m >= 3);
      }
    }
    var segments = null;
    if (breakdownKind === "gateway_5") {
      var sysTok = numVal(pick(ctxData, "system_prompt_tokens", "systemPromptTokens"), 0);
      var toolTok = numVal(pick(ctxData, "tools_tokens", "toolsTokens"), 0);
      var mcpTok = numVal(pick(ctxData, "mcp_tokens", "mcpTokens"), 0);
      var skillTok = numVal(pick(ctxData, "skills_tokens", "skillsTokens"), 0);
      var msgTok = numVal(pick(ctxData, "messages_tokens", "messagesTokens"), 0);
      setRowItem(items[0], true, tHud("ctxDimSystem"), "#4F86F7", formatTokens(sysTok));
      setRowItem(items[1], true, tHud("ctxDimTools"), "#6366F1", formatTokens(toolTok));
      setRowItem(items[2], true, tHud("ctxDimMcp"), "#8B5CF6", formatTokens(mcpTok));
      setRowItem(items[3], true, tHud("ctxDimSkills"), "#0EA5E9", formatTokens(skillTok));
      setRowItem(items[4], true, tHud("ctxDimMessages"), "var(--hud-ctx-msg)", formatTokens(msgTok));
      setRowItem(items[5], false);
      segments = [
        { tokens: sysTok, color: "#4F86F7" },
        { tokens: toolTok, color: "#6366F1" },
        { tokens: mcpTok, color: "#8B5CF6" },
        { tokens: skillTok, color: "#0EA5E9" },
        { tokens: msgTok, color: "var(--hud-ctx-msg)" }
      ];
    } else if (breakdownKind === "conversation_6") {
      var uTok = numVal(pick(ctxData, "user_tokens", "userTokens"), 0);
      var aTok = numVal(pick(ctxData, "assistant_tokens", "assistantTokens"), 0);
      var thTok = numVal(pick(ctxData, "thinking_tokens", "thinkingTokens"), 0);
      var tlTok = numVal(pick(ctxData, "tools_tokens", "toolsTokens", "tool_tokens", "toolTokens"), 0);
      var sTok = numVal(pick(ctxData, "summaries_tokens", "summariesTokens"), 0);
      var attTok = numVal(pick(ctxData, "attachments_tokens", "attachmentsTokens", "attachment_tokens", "attachmentTokens"), 0);
      var attCnt = numVal(pick(ctxData, "attachment_count", "attachmentCount", "attachments_count", "attachmentsCount"), 0);
      setRowItem(items[0], true, tHud("ctxDimUser"), "#4F86F7", formatTokens(uTok));
      setRowItem(items[1], true, tHud("ctxDimAssistant"), "var(--hud-ctx-msg)", formatTokens(aTok));
      setRowItem(items[2], true, tHud("ctxDimThinking"), "#8B5CF6", formatTokens(thTok));
      setRowItem(items[3], true, tHud("ctxDimTools"), "#0EA5E9", formatTokens(tlTok));
      setRowItem(items[4], true, tHud("ctxDimSummaries"), "#6366F1", formatTokens(sTok));
      setRowItem(items[5], true, tHud("ctxDimAttachments"), "#E07A9A", attCnt > 0 ? tHud("ctxAttachments", { count: attCnt, tok: formatTokens(attTok) }) : formatTokens(attTok));
      segments = [
        { tokens: uTok, color: "#4F86F7" },
        { tokens: aTok, color: "var(--hud-ctx-msg)" },
        { tokens: thTok, color: "#8B5CF6" },
        { tokens: tlTok, color: "#0EA5E9" },
        { tokens: sTok, color: "#6366F1" },
        { tokens: attTok, color: "#E07A9A" }
      ];
    } else {
      var stepsCount = numVal(pick(ctxData, "steps_count", "stepsCount"), 0);
      var pUncached = perfData ? numVal(pick(perfData, "input_tokens", "inputTokens"), 0) : 0;
      var pCacheRead = perfData ? numVal(pick(perfData, "cache_read_tokens", "cacheReadTokens"), 0) : 0;
      var pCacheWrite = perfData ? numVal(pick(perfData, "cache_write_tokens", "cacheWriteTokens"), 0) : 0;
      var pInTotal = perfData ? (pUncached + pCacheRead + pCacheWrite) : used;
      var pOutTok = perfData ? numVal(pick(perfData, "output_tokens", "outputTokens"), 0) : 0;
      var pHitPctText = pInTotal > 0 && pCacheRead > 0 ? formatTokens(pCacheRead) + " · " + Math.round((pCacheRead / pInTotal) * 100) + "%" : formatTokens(pCacheRead);
      var hasDetailRows = pCacheRead > 0 || pOutTok > 0 || stepsCount > 0 || compThreshold > 0;
      setRowItem(items[0], pCacheRead > 0, tHud("ctxCacheHit"), "", pHitPctText);
      setRowItem(items[1], pUncached > 0 && pCacheRead > 0, tHud("ctxUncachedInput"), "", formatTokens(pUncached));
      if (!hasDetailRows && used > 0) {
        setRowItem(items[0], true, tHud("ctxInputLevel"), "", formatTokens(used));
      }
      setRowItem(items[2], pOutTok > 0, tHud("ctxTurnOutput"), "", formatTokens(pOutTok));
      setRowItem(items[3], stepsCount > 0, tHud("ctxTurns"), "", formatTurnShortLabel(stepsCount));
      setRowItem(items[4], compThreshold > 0, tHud("ctxCompactLimit"), "", formatTokens(compThreshold));
      setRowItem(items[5], false);
    }
    if (e.ctxFreeRow) {
      var showFree = limit > 0 && remaining !== undefined;
      setClassFlag(e.ctxFreeRow.row, "is-hidden", !showFree);
      if (showFree) {
        setTextIfChanged(e.ctxFreeRow.val, formatTokens(remaining));
      }
    }
    return segments;
  }
