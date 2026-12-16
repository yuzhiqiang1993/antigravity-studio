  function buildHudTurnTpsTip(tpsNum, tpsFallback, tpsEstimated, genDurMs, e2eTpsNum) {
    if (tpsFallback) {
      return tHud("tpsAvgTip", { val: (tpsEstimated ? "≈" : "") + tpsNum.toFixed(1) });
    }
    var tip = tHud(tpsEstimated ? "tpsEstTip" : "tpsTip", { val: tpsNum.toFixed(1) });
    if (genDurMs > 0) {
      tip += tHud("tpsWindowSuffix", { win: (genDurMs / 1000).toFixed(3) + "s" });
    }
    if (e2eTpsNum > 0) {
      tip += tHud("tpsE2eSuffix", { e2e: e2eTpsNum.toFixed(1) });
    }
    return tip;
  }

  function buildHudSessionTpsTip(avgTpsNum, sessEst, exactP50, exactN, estP50, estN) {
    if (avgTpsNum <= 0) return "";
    if (exactN > 0 && estN > 0 && exactP50 > 0 && estP50 > 0) {
      return tHud("sessP50BothTip", {
        exact: exactP50.toFixed(1),
        en: exactN,
        est: estP50.toFixed(1),
        esn: estN
      });
    }
    if (exactN > 0 && exactP50 > 0) {
      return tHud("sessP50ExactTip", { val: exactP50.toFixed(1), n: exactN });
    }
    if (estN > 0 && estP50 > 0) {
      return tHud("sessP50EstTip", { val: estP50.toFixed(1), n: estN });
    }
    return tHud("sessAvgTpsTip", { val: (sessEst ? "≈" : "") + avgTpsNum.toFixed(1) });
  }

  function renderTurnLatency(e, perfData, isStreaming, liveStatus) {
    var ttft = pick(perfData, "first_token_ms", "firstTokenMs", "ttft_ms", "ttftMs");
    var ttftFallback = Boolean(pick(perfData, "first_token_fallback_used", "firstTokenFallbackUsed"));
    var tps = pick(perfData, "tokens_per_second", "tokensPerSecond", "tps");
    var tpsFallback = Boolean(pick(perfData, "tps_fallback_used", "tpsFallbackUsed"));
    var tpsEstimated = Boolean(pick(perfData, "tps_estimated", "tpsEstimated"));
    var genDurMs = numVal(pick(perfData, "generation_duration_ms", "generationDurationMs"), 0);
    var e2eTpsNum = numVal(pick(perfData, "end_to_end_tokens_per_second", "endToEndTokensPerSecond"), 0);
    var dur = pick(perfData, "duration_ms", "durationMs", "latency_ms", "latencyMs");
    var durFallback = Boolean(pick(perfData, "duration_fallback_used", "durationFallbackUsed"));
    var tpsValid = tps !== undefined && numVal(tps, 0) > 0;
    var ttftValid = ttft !== undefined && numVal(ttft, 0) > 0;
    var durValid = dur !== undefined && numVal(dur, 0) > 0;
    var tpsNum = numVal(tps, 0);
    var ttftNum = numVal(ttft, 0);
    var durNum = numVal(dur, 0);

    if (isStreaming && ttftFallback) {
      ttftValid = false;
      ttftFallback = false;
    }
    var ttftText = ttftValid ? (ttftFallback ? "~" : "") + formatCompactLatency(ttftNum) : "-";
    var tpsPrefix = tpsFallback ? "~" : (tpsEstimated ? "≈" : "");
    var tpsText = tpsValid ? tpsPrefix + formatCompactTps(tpsNum) : "-";
    var tpsTipText = tpsValid ? buildHudTurnTpsTip(tpsNum, tpsFallback, tpsEstimated, genDurMs, e2eTpsNum) : "";
    setKVItem(e.ttftKV, ttftText, ttftValid ? tHud(ttftFallback ? "ttftAvgTip" : "ttftTip", { val: formatDurationMs(ttftNum) }) : "", !ttftValid);
    setKVItem(e.tpsKV, tpsText, tpsTipText, !tpsValid);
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
    return {
      ttftValid, ttftFallback, ttftNum, ttftText, durValid, durFallback, durNum, durText,
      durRowText, tpsValid, tpsFallback, tpsEstimated, tpsNum, tpsText, tpsTipText
    };
  }

  function renderLatencyTrace(e, perfData, latency, isStreaming, liveStatus) {
    var { ttftValid, ttftFallback, ttftNum, durFallback, durValid, durNum, durRowText, tpsFallback, tpsEstimated, tpsValid, tpsNum, tpsTipText } = latency;
    var avgTtftNum = numVal(pick(perfData, "session_avg_first_token_ms", "sessionAvgFirstTokenMs"), 0);
    var avgDurNum = numVal(pick(perfData, "session_avg_duration_ms", "sessionAvgDurationMs"), 0);
    var avgTpsNum = numVal(pick(perfData, "session_avg_tokens_per_second", "sessionAvgTokensPerSecond"), 0);
    var sessTpsEst = Boolean(pick(perfData, "session_tps_estimated", "sessionTpsEstimated"));
    var exactP50 = numVal(pick(perfData, "session_exact_p50_tps", "sessionExactP50Tps"), 0);
    var exactN = numVal(pick(perfData, "session_exact_tps_samples", "sessionExactTpsSamples"), 0);
    var estP50 = numVal(pick(perfData, "session_estimated_p50_tps", "sessionEstimatedP50Tps"), 0);
    var estN = numVal(pick(perfData, "session_estimated_tps_samples", "sessionEstimatedTpsSamples"), 0);
    var sessTpsTip = buildHudSessionTpsTip(avgTpsNum, sessTpsEst, exactP50, exactN, estP50, estN);
    // 底栏只展示显式的会话汇总值，不使用下方详情里的旧版回退值。
    renderSessionAverages(e, avgTtftNum, avgDurNum, avgTpsNum, sessTpsEst, sessTpsTip);

    if (avgTtftNum <= 0 && ttftFallback && ttftValid) avgTtftNum = ttftNum;
    setTraceCell(e.mxTtft.turn, (ttftValid && !ttftFallback) ? formatDurationMs(ttftNum) : "-", "", "", (ttftValid && !ttftFallback) ? tHud("ttftTip", { val: formatDurationMs(ttftNum) }) : "");
    setTraceCell(e.mxTtft.sess, avgTtftNum > 0 ? formatDurationMs(avgTtftNum) : "-", "", "", avgTtftNum > 0 ? tHud("sessAvgTtftTip", { val: formatDurationMs(avgTtftNum) }) : "");

    if (avgDurNum <= 0 && !isStreaming && durFallback && durValid) avgDurNum = durNum;
    var isLiveDur = isStreaming || liveStatus.isHostLive;
    var durTurnDisplay = (durValid && !durFallback) ? formatDurationMs(durNum) : "-";
    if (isLiveDur && durRowText !== "-") durTurnDisplay = durRowText;
    var durTurnTip = isLiveDur
      ? (durTurnDisplay !== "-" ? tHud("liveElapsed", { val: durTurnDisplay }) : "")
      : ((durValid && !durFallback) ? tHud("durTip", { val: formatDurationMs(durNum) }) : "");
    setTraceCell(e.mxDur.turn, durTurnDisplay, "", isLiveDur ? "live" : "", durTurnTip);
    setTraceCell(e.mxDur.sess, avgDurNum > 0 ? formatDurationMs(avgDurNum) : "-", "", "", avgDurNum > 0 ? tHud("sessAvgDurTip", { val: formatDurationMs(avgDurNum) }) : "");

    if (avgTpsNum <= 0 && tpsFallback && tpsValid) {
      avgTpsNum = tpsNum;
      sessTpsEst = tpsEstimated;
      sessTpsTip = buildHudSessionTpsTip(avgTpsNum, sessTpsEst, exactP50, exactN, estP50, estN);
    }
    var turnTpsCell = (tpsValid && !tpsFallback) ? (tpsEstimated ? "≈" : "") + tpsNum.toFixed(1) + " t/s" : "-";
    var sessTpsCell = avgTpsNum > 0 ? (sessTpsEst ? "≈" : "") + avgTpsNum.toFixed(1) + " t/s" : "-";
    setTraceCell(e.mxTps.turn, turnTpsCell, "", isStreaming && tpsValid && !tpsFallback ? "live" : "", (tpsValid && !tpsFallback) ? tpsTipText : "");
    setTraceCell(e.mxTps.sess, sessTpsCell, "", "", avgTpsNum > 0 ? sessTpsTip : "");

    // 空闲态当底栏已显示显式会话均值时，顶眉第 2 行不再重复呈现降级兜底的 ~TTFT/~耗时/~速率。
    var hideIdleTtft = !isStreaming && !liveStatus.isHostLive && ttftFallback && avgTtftNum > 0;
    var hideIdleDur = !isStreaming && !liveStatus.isHostLive && durFallback && avgDurNum > 0;
    var hideIdleTps = !isStreaming && !liveStatus.isHostLive && tpsFallback && avgTpsNum > 0;
    setClassFlag(e.ttftKV.wrap, "is-hidden", hideIdleTtft);
    setClassFlag(e.durKV.wrap, "is-hidden", hideIdleDur);
    setClassFlag(e.tpsKV.wrap, "is-hidden", hideIdleTps);
    setClassFlag(e.mHair, "is-hidden", hideIdleTtft && hideIdleDur && hideIdleTps);
  }
