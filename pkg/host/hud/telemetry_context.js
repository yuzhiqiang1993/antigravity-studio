  function syncTopContextControl(e, visible, pct, pctDisplay, color) {
    if (!e || !e.topCtxBtn) {
      return;
    }
    setClassFlag(e.topCtxBtn, "is-hidden", !visible);
    if (!visible) {
      if (e.topCtxRingFill && e.topCtxCircumference) {
        e.topCtxRingFill.style.strokeDashoffset = e.topCtxCircumference.toFixed(2);
        e.topCtxRingFill.style.stroke = "var(--hud-ok)";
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
    e.topCtxBtn.style.color = color === "var(--hud-ok)" ? "" : color;
  }

  function renderContextRing(e, ctxData, perfData, hasCtx, rootSrcLabel) {
    setClassFlag(e.ctxSeg, "is-hidden", !hasCtx);
    syncHudSepVisibility(e);
    if (!hasCtx) {
      setClassFlag(e.ctxSeg, "is-open", false);
      syncTopContextControl(e, false, 0, "--%", "var(--hud-ok)");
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
      var cleanEmptySrc = isHiddenOriginLabel(rootSrcLabel) ? "" : (rootSrcLabel || tHud("newChat"));
      setTextIfChanged(e.ctxSourceBadge, cleanEmptySrc);
      setClassFlag(e.ctxSourceBadge, "is-hidden", !cleanEmptySrc);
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
      syncTopContextControl(e, true, pct, pctDisplay, color);

      var ctxModel = pick(ctxData, "model_id", "modelId", "model") || "";
      var rawCtxSrc = pick(ctxData, "source_label", "sourceLabel") || rootSrcLabel || "";
      var ctxSrcLabel = isHiddenOriginLabel(rawCtxSrc) ? "" : (rawCtxSrc || tHud("boundLabel"));
      var ctxSummary = limit > 0 ? formatTokens(used) + "/" + formatTokens(limit) : (used > 0 ? formatTokens(used) : "");
      setTextIfChanged(e.capLabel, ctxSummary);
      setClassFlag(e.capSep, "is-hidden", !ctxSummary);
      setClassFlag(e.capLabel, "is-hidden", !ctxSummary);

      e.ctxBarFill.style.width = pct.toFixed(1) + "%";
      e.ctxBarFill.style.backgroundColor = color;
      setTextIfChanged(e.ctxPopPct, pctDisplay);
      e.ctxPopPct.style.color = color === "var(--hud-ok)" ? "" : color;

      if (limit > 0 && compThreshold > 0 && compThreshold < limit && used < compThreshold) {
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
      setClassFlag(e.ctxSourceBadge, "is-hidden", !ctxSrcLabel);
      applyAlertStyle(e.ctxSourceBadge, perfData && pick(perfData, "status") === "streaming" ? "streaming" : "");
      setTextIfChanged(e.usedStat, used > 0 ? formatTokens(used) : "-");
      setTextIfChanged(e.limitStat, limit > 0 ? formatTokens(limit) : "-");
      setTextIfChanged(e.remStat, remaining !== undefined && limit > 0 ? formatTokens(remaining) : "-");

      renderContextRows(e, ctxData, perfData, used, compThreshold);
    }
  }

  function renderContextRows(e, ctxData, perfData, used, compThreshold) {
    var breakdownKind = pick(ctxData, "breakdown_kind", "breakdownKind") || "";
    var items = e.ctxRowItems;
    var isExact = breakdownKind === "gateway_5" || breakdownKind === "conversation_6";
    setClassFlag(e.ctxRows, "is-generic", !isExact);
    for (var m = 0; m < items.length; m++) {
      if (items[m] && items[m].row) {
        setClassFlag(items[m].row, "is-meta", !isExact && m >= 3);
      }
    }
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
  }
