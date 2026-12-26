  function renderTurnTokens(e, perfData, isStreaming) {
    var inTok = numVal(pick(perfData, "input_tokens", "inputTokens"), 0);
    var outTok = numVal(pick(perfData, "output_tokens", "outputTokens"), 0);
    var cacheRead = numVal(pick(perfData, "cache_read_tokens", "cacheReadTokens"), 0);
    var cacheWrite = numVal(pick(perfData, "cache_write_tokens", "cacheWriteTokens"), 0);
    var reasTok = numVal(pick(perfData, "reasoning_tokens", "reasoningTokens"), 0);

    var promptTotal = inTok + cacheRead + cacheWrite;
    var inTitle = promptTotal > 0 ? tHud("inTitleFmt", { uncached: formatTokens(inTok), cr: formatTokens(cacheRead), cw: formatTokens(cacheWrite) }) : "";
    setKVItem(e.inKV, promptTotal > 0 ? formatTokens(promptTotal) : "-", inTitle, promptTotal <= 0);

    var outTitle = reasTok > 0 ? tHud("outThinking", { val: formatTokens(reasTok) }) : "";
    setKVItem(e.outKV, outTok > 0 ? formatTokens(outTok) : "-", outTitle, outTok <= 0);
    setClassFlag(e.outKV.val, "is-live", isStreaming && outTok > 0);

    var cacheSumText = "-";
    var cacheTip = "";
    var cacheTone = "";
    if (cacheRead > 0 && promptTotal > 0) {
      var hitRate = Math.round((cacheRead / promptTotal) * 100);
      cacheTip = tHud("cacheHitShort", { cr: formatTokens(cacheRead) }) + (cacheWrite > 0 ? tHud("cacheWriteSuffix", { cw: formatTokens(cacheWrite) }) : "");
      cacheSumText = hitRate + "%·" + formatTokens(cacheRead);
      cacheTone = hitRate >= 70 ? "ok" : (hitRate < 30 ? "warn" : "");
      setKVItem(e.cacheKV, cacheSumText, cacheTip, false);
    } else if (cacheWrite > 0) {
      var writeText = tHud("cacheWriteLabel", { val: formatTokens(cacheWrite) });
      cacheTip = tHud("turnCacheWriteTip", { val: formatTokens(cacheWrite) });
      cacheSumText = writeText;
      setKVItem(e.cacheKV, writeText, cacheTip, false);
    } else {
      setKVItem(e.cacheKV, "-", "", true);
    }
    applyQuotaTone(e.cacheKV.val, cacheTone);
    return { inTok, outTok, cacheRead, cacheWrite, reasTok, promptTotal, inTitle, outTitle, cacheSumText, cacheTip };
  }

  function syncMetricsTotals(e, usageDisplay, usageTip, costDisplay, costTip) {
    var hasUsage = Boolean(usageDisplay && usageDisplay !== "-");
    var hasCost = Boolean(costDisplay && costDisplay !== "-");
    setKVItem(e.usageKV, usageDisplay || "-", usageTip || "", !hasUsage);
    setClassFlag(e.usageKV.wrap, "is-hidden", !hasUsage);
    setKVItem(e.costKV, costDisplay || "-", costTip || "", !hasCost);
    setClassFlag(e.costKV.wrap, "is-hidden", !hasCost);
    setClassFlag(e.metricsTotals, "is-hidden", !hasUsage && !hasCost);
  }

  function renderUsageTotals(e, perfData, turn) {
    var { promptTotal, outTok } = turn;
    var estCost = pick(perfData, "estimated_cost_usd", "estimatedCostUsd", "cost_usd", "costUsd");
    var sessCost = pick(perfData, "session_cost_usd", "sessionCostUsd");
    var sessTokens = numVal(pick(perfData, "session_total_tokens", "sessionTotalTokens"), 0);
    var displayUsage = sessTokens > 0 ? sessTokens : (promptTotal + outTok);
    var usageTip = sessTokens > 0 ? tHud("usageSessTip", { val: formatTokens(sessTokens) }) : (displayUsage > 0 ? tHud("usageTurnTip") : "");
    var usageDisplay = displayUsage > 0 ? formatTokens(displayUsage) : "-";

    var estCostNum = estCost !== undefined ? numVal(estCost, 0) : 0;
    var sessCostNum = sessCost !== undefined ? numVal(sessCost, 0) : 0;
    var costDisplay = sessCostNum > 0 ? formatCost(sessCostNum) : (estCostNum > 0 ? formatCost(estCostNum) : "-");
    var costTip = (estCostNum > 0 ? tHud("turnCost", { val: formatCost(estCostNum) }) : "") + (estCostNum > 0 && sessCostNum > 0 ? " · " : "") + (sessCostNum > 0 ? tHud("sessionCost", { val: formatCost(sessCostNum) }) : "");
    syncMetricsTotals(e, usageDisplay, usageTip, costDisplay, costTip);
    return { sessTokens, usageDisplay, costDisplay, estCostNum, sessCostNum };
  }

  function renderTokenTrace(e, perfData, turn, sessTokens, isStreaming) {
    var { inTok, outTok, cacheRead, cacheWrite, reasTok, promptTotal, inTitle, outTitle, cacheTip } = turn;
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
      turnCacheVal = formatTokens(cacheRead);
      turnCacheNote = cacheWrite > 0 ? tHud("cacheHitPctWriteNote", { pct: turnHitPct, cw: formatTokens(cacheWrite) }) : tHud("cacheHitPctNote", { pct: turnHitPct });
      turnCacheTone = "cache";
    } else if (cacheWrite > 0) {
      turnCacheVal = formatTokens(cacheWrite);
      turnCacheNote = tHud("cacheWriteOnlyNote");
    }
    var sessCacheVal = "-";
    var sessCacheNote = "";
    var sessCacheTip = "";
    var sessCacheTone = "";
    if (sessCacheRead > 0) {
      var sessHitRate = sessPromptTotal > 0 ? Math.round((sessCacheRead / sessPromptTotal) * 100) : 0;
      sessCacheVal = formatTokens(sessCacheRead);
      if (sessPromptTotal > 0) {
        sessCacheNote = sessCacheWrite > 0 ? tHud("cacheHitPctWriteNote", { pct: sessHitRate, cw: formatTokens(sessCacheWrite) }) : tHud("cacheHitPctNote", { pct: sessHitRate });
      } else if (sessCacheWrite > 0) {
        sessCacheNote = tHud("cacheWriteNote", { val: formatTokens(sessCacheWrite) });
      }
      sessCacheTip = tHud("cacheHitShort", { cr: formatTokens(sessCacheRead) }) +
        (sessCacheWrite > 0 ? tHud("cacheWriteSuffix", { cw: formatTokens(sessCacheWrite) }) : "") +
        (sessPromptTotal > 0 ? tHud("cacheHitRateSuffix", { pct: sessHitRate }) : "");
      sessCacheTone = "cache";
    } else if (sessCacheWrite > 0) {
      sessCacheVal = formatTokens(sessCacheWrite);
      sessCacheNote = tHud("cacheWriteOnlyNote");
      sessCacheTip = tHud("sessCacheWriteTip", { val: formatTokens(sessCacheWrite) });
    }
    setTraceCell(e.mxCache.turn, turnCacheVal, turnCacheNote, turnCacheTone, cacheTip);
    setTraceCell(e.mxCache.sess, sessCacheVal, sessCacheNote, sessCacheTone, sessCacheTip);

    var turnOutNote = reasTok > 0 ? tHud("thinkNote", { val: formatTokens(reasTok) }) : "";
    var sessOutNote = sessReas > 0 ? tHud("thinkNote", { val: formatTokens(sessReas) }) : "";
    setTraceCell(e.mxOutput.turn, outTok > 0 ? formatTokens(outTok) : "-", turnOutNote, isStreaming && outTok > 0 ? "live" : "", outTitle);
    setTraceCell(e.mxOutput.sess, sessOut > 0 ? formatTokens(sessOut) : "-", sessOutNote, "", sessReas > 0 ? tHud("thinkNote", { val: formatTokens(sessReas) }) : "");
  }

  function setFoldMetricCell(node, text, muted, live) {
    if (!node) return;
    setTextIfChanged(node, text);
    setClassFlag(node, "is-muted", Boolean(muted));
    setClassFlag(node, "is-live", Boolean(live));
  }

  function renderFoldSummary(e, turn, latency, usage, isLiveDur) {
    var { promptTotal, outTok, cacheSumText } = turn;
    var { ttftValid, ttftText, durValid, durText, tpsValid, tpsText } = latency;
    var { usageDisplay, costDisplay } = usage;
    var hasIO = promptTotal > 0 || outTok > 0;
    setFoldMetricCell(e.foldSumIO, hasIO ? (promptTotal > 0 ? formatTokens(promptTotal) : "-") + " / " + (outTok > 0 ? formatTokens(outTok) : "-") : "-", !hasIO, false);
    setFoldMetricCell(e.foldSumCache, cacheSumText || "-", !cacheSumText || cacheSumText === "-", false);
    var ucParts = [];
    if (usageDisplay !== "-") ucParts.push(usageDisplay);
    if (costDisplay !== "-") ucParts.push(costDisplay);
    setFoldMetricCell(e.foldSumUsage, ucParts.length > 0 ? ucParts.join(" · ") : "-", ucParts.length === 0, false);
    setFoldMetricCell(e.foldSumTtft, ttftValid ? ttftText : "-", !ttftValid, false);
    setFoldMetricCell(e.foldSumDur, durValid ? durText : "-", !durValid, Boolean(isLiveDur));
    setFoldMetricCell(e.foldSumTps, tpsValid ? tpsText : "-", !tpsValid, false);
  }

  function renderSessionSummary(e, perfData, ctxData, turn, usage) {
    var { promptTotal, outTok } = turn;
    var { usageDisplay, estCostNum, sessCostNum } = usage;
    var sessSteps = numVal(pick(perfData, "session_steps_count", "sessionStepsCount"), 0);
    var sessReqs = numVal(pick(perfData, "session_request_count", "sessionRequestCount"), 0);
    var ctxSteps = ctxData ? numVal(pick(ctxData, "steps_count", "stepsCount"), 0) : 0;
    var stepsText = "";
    var stepsTitle = "";
    var heroStepsSub = "";
    if (sessSteps > 0 && sessReqs > 0 && sessReqs !== sessSteps) {
      var stText = formatStepsLabel(sessSteps);
      var rqText = formatReqsLabel(sessReqs);
      stepsText = tHud("stepsBoth", { stepsText: formatTurnShortLabel(sessSteps), reqsText: formatReqsShortLabel(sessReqs) });
      stepsTitle = tHud("stepsBothTitle", { stepsText: stText, reqsText: rqText });
      heroStepsSub = stepsText;
    } else if (sessSteps > 0) {
      stepsText = formatTurnShortLabel(sessSteps);
      stepsTitle = tHud("stepsOnlyTitle", { count: sessSteps });
      heroStepsSub = formatStepsLabel(sessSteps);
    } else if (sessReqs > 0) {
      stepsText = formatReqsShortLabel(sessReqs);
      stepsTitle = tHud("reqsOnlyTitle", { count: sessReqs });
      heroStepsSub = stepsText;
    } else if (ctxSteps > 0) {
      stepsText = formatTurnShortLabel(ctxSteps);
      stepsTitle = tHud("stepsOnlyTitle", { count: ctxSteps });
      heroStepsSub = formatStepsLabel(ctxSteps);
    }
    setTextIfChanged(e.stepsTail, stepsText);
    setClassFlag(e.stepsTail, "is-hidden", !stepsText);
    e.stepsTail.title = stepsTitle;
    setTextIfChanged(e.popTotalUsage, usageDisplay);
    setClassFlag(e.popTotalUsage, "is-muted", usageDisplay === "-");
    var heroUsageSubText = heroStepsSub || (promptTotal > 0 ? tHud("turnUsage", { val: formatTokens(promptTotal + outTok) }) : "");
    setTextIfChanged(e.heroUsageSub, heroUsageSubText);
    setClassFlag(e.heroUsageSub, "is-hidden", !heroUsageSubText);
    var heroSessCostVal = sessCostNum > 0 ? formatCost(sessCostNum) : (estCostNum > 0 ? formatCost(estCostNum) : "-");
    setTextIfChanged(e.heroSessCost, heroSessCostVal);
    setClassFlag(e.heroSessCost, "is-muted", heroSessCostVal === "-");
    var hasTurnCost = estCostNum > 0;
    setTextIfChanged(e.heroTurnCostSub, hasTurnCost ? tHud("turnCost", { val: formatCost(estCostNum) }) : "");
    setClassFlag(e.heroTurnCostSub, "is-hidden", !hasTurnCost);
  }
