  function createQuotaPopoverWindowRow(labelKey) {
    var row = el("div", "agy-studio-hud-quota-win is-hidden");
    var top = el("div", "agy-studio-hud-quota-win-top");
    var left = el("div", "agy-studio-hud-quota-win-l");
    left.appendChild(bindI18n(el("span", "agy-studio-hud-quota-win-label", ""), labelKey));
    var reset = el("span", "agy-studio-hud-quota-win-reset is-hidden", "");
    left.appendChild(reset);
    var pct = el("span", "agy-studio-hud-quota-win-pct", "");
    top.appendChild(left);
    top.appendChild(pct);
    var bar = el("div", "agy-studio-hud-quota-bar");
    var barFill = el("div", "agy-studio-hud-quota-bar-fill");
    bar.appendChild(barFill);
    row.appendChild(top);
    row.appendChild(bar);
    return { row: row, reset: reset, pct: pct, barFill: barFill };
  }

  function createQuotaPopoverPool(familyKey, titleKey) {
    var block = el("div", "agy-studio-hud-quota-pool is-hidden");
    block.setAttribute("data-family", familyKey);
    var head = el("div", "agy-studio-hud-quota-pool-head");
    head.appendChild(bindI18n(el("span", "agy-studio-hud-quota-pool-name", ""), titleKey));
    var activeTag = bindI18n(el("span", "agy-studio-hud-quota-pool-active is-hidden", ""), "usageActivePool");
    head.appendChild(activeTag);
    var fiveHour = createQuotaPopoverWindowRow("usageFiveHourLimit");
    var weekly = createQuotaPopoverWindowRow("usageWeeklyLimit");
    block.appendChild(head);
    block.appendChild(fiveHour.row);
    block.appendChild(weekly.row);
    return { family: familyKey, block: block, activeTag: activeTag, fiveHour: fiveHour, weekly: weekly };
  }

  function buildQuotaPopover() {
    var quotaPop = el("div", "agy-studio-hud-popover agy-studio-hud-quota-pop");
    quotaPop.setAttribute("role", "dialog");
    var head = el("div", "agy-studio-hud-pop-head agy-studio-hud-quota-head");
    head.appendChild(bindI18n(el("span", "agy-studio-hud-quota-title", ""), "quotaPopTitle"));
    var quotaPopAcc = el("span", "agy-studio-hud-quota-acc is-hidden", "");
    head.appendChild(quotaPopAcc);
    var quotaPoolsWrap = el("div", "agy-studio-hud-quota-pools");
    var gemini = createQuotaPopoverPool("gemini", "usageFamilyGemini");
    var claude = createQuotaPopoverPool("claude", "usageFamilyClaude");
    quotaPoolsWrap.appendChild(gemini.block);
    quotaPoolsWrap.appendChild(claude.block);
    var foot = el("div", "agy-studio-hud-quota-foot");
    foot.appendChild(bindI18n(el("span", "", ""), "quotaPopFoot"));
    var quotaJumpBtn = bindI18n(el("button", "agy-studio-hud-quota-jump is-hidden", ""), "quotaJumpDispatch");
    quotaJumpBtn.type = "button";
    foot.appendChild(quotaJumpBtn);
    quotaPop.appendChild(head);
    quotaPop.appendChild(quotaPoolsWrap);
    quotaPop.appendChild(foot);
    return {
      quotaPop: quotaPop,
      quotaPopAcc: quotaPopAcc,
      quotaPoolsWrap: quotaPoolsWrap,
      quotaPools: { gemini: gemini, claude: claude },
      quotaJumpBtn: quotaJumpBtn
    };
  }

  function buildRouteTrigger() {
    var topTrigger = el("div", "agy-studio-hud-top-trigger");
    topTrigger.setAttribute("tabindex", "0");

    var topSourceChip = el("span", "agy-studio-hud-src-chip");
    var liveDot = el("span", "agy-studio-hud-live-dot");
    var topSourceText = el("span", "agy-studio-hud-src-text", tHud("newChat"));
    topSourceChip.appendChild(liveDot);
    topSourceChip.appendChild(topSourceText);

    var strategyTag = el("span", "agy-studio-hud-strategy-tag is-hidden", "");
    var accountPill = el("span", "agy-studio-hud-account-pill is-hidden");
    var relayMark = el("span", "agy-studio-hud-relay-mark is-hidden", "⇄");
    var accountName = el("span", "agy-studio-hud-account-name is-hidden", "");
    accountPill.appendChild(relayMark);
    accountPill.appendChild(accountName);

    topTrigger.appendChild(topSourceChip);
    topTrigger.appendChild(strategyTag);
    topTrigger.appendChild(accountPill);

    var quotaTrigger = el("button", "agy-studio-hud-quota-trigger is-hidden");
    quotaTrigger.type = "button";
    quotaTrigger.setAttribute("aria-expanded", "false");
    var quotaBars = el("span", "agy-studio-hud-quota-bars is-hidden");
    quotaBars.setAttribute("aria-hidden", "true");
    var qbar5hTrack = el("span", "agy-studio-hud-qbar-track is-hidden");
    var qbar5hFill = el("span", "agy-studio-hud-qbar-fill");
    qbar5hTrack.appendChild(qbar5hFill);
    var qbarWkTrack = el("span", "agy-studio-hud-qbar-track is-hidden");
    var qbarWkFill = el("span", "agy-studio-hud-qbar-fill");
    qbarWkTrack.appendChild(qbarWkFill);
    quotaBars.appendChild(qbar5hTrack);
    quotaBars.appendChild(qbarWkTrack);
    var quotaPill = el("span", "agy-studio-hud-quota-pill agy-studio-hud-quota-pair is-hidden", "");
    quotaTrigger.appendChild(quotaBars);
    quotaTrigger.appendChild(quotaPill);

    var modelArrow = el("span", "agy-studio-hud-arrow-sep is-hidden", "›");
    var modelChip = el("span", "agy-studio-hud-model-chip is-hidden", "");
    modelChip.setAttribute("tabindex", "0");
    return {
      topTrigger, topSourceChip, topSourceText, strategyTag, accountPill, relayMark,
      accountName, quotaTrigger, quotaBars, qbar5hTrack, qbar5hFill, qbarWkTrack, qbarWkFill,
      quotaPill, modelArrow, modelChip
    };
  }

  function buildRoutePopover() {
    var perfPop = el("div", "agy-studio-hud-popover agy-studio-hud-perf-pop");
    var perfHead = el("div", "agy-studio-hud-pop-head agy-studio-hud-perf-head");
    var perfHeadLeft = el("div", "agy-studio-hud-pop-head-l");
    perfHeadLeft.appendChild(bindI18n(el("span", "agy-studio-hud-perf-title", ""), "dispatchAndUsage"));
    var perfHeadRight = el("div", "agy-studio-hud-pop-head-r");
    var perfOriginBadge = el("span", "agy-studio-hud-pop-badge agy-studio-hud-pop-src", tHud("newChat"));
    var perfScopeBadge = el("span", "agy-studio-hud-pop-badge agy-studio-hud-pop-src is-hidden", "");
    perfHeadRight.appendChild(perfOriginBadge);
    perfHeadRight.appendChild(perfScopeBadge);
    perfHead.appendChild(perfHeadLeft);
    perfHead.appendChild(perfHeadRight);
    perfPop.appendChild(perfHead);

    var hopBox = el("div", "agy-studio-hud-hop-box is-hidden");
    var pipeRow = el("div", "agy-studio-hud-pipe-row");
    var pipeLeft = el("div", "agy-studio-hud-pipe-left");
    var hopStratNode = el("span", "agy-studio-hud-hop-node is-strat is-hidden", "");
    var hopAccNode = el("span", "agy-studio-hud-hop-node is-acc is-hidden", "");
    pipeLeft.appendChild(hopStratNode);
    pipeLeft.appendChild(hopAccNode);
    var hopQuotaNode = el("button", "agy-studio-hud-pipe-quota agy-studio-hud-quota-pair is-hidden", "");
    hopQuotaNode.type = "button";
    pipeRow.appendChild(pipeLeft);
    pipeRow.appendChild(hopQuotaNode);

    function appendModelRow(labelKey, valueClass) {
      var row = el("div", "agy-studio-hud-pipe-sub");
      var value = el("span", "agy-studio-hud-hop-node " + valueClass);
      row.appendChild(bindI18n(el("span"), labelKey));
      row.appendChild(value);
      hopBox.appendChild(row);
      return value;
    }

    hopBox.appendChild(pipeRow);
    var hopModelNode = appendModelRow("routeModelLabel", "is-model");
    var hopUpstreamNode = appendModelRow("routeUpstream", "is-upstream");
    var hopResponseNode = appendModelRow("routeResponse", "is-response");
    var hopReason = el("div", "agy-studio-hud-hop-reason is-hidden", "");
    hopBox.appendChild(hopReason);
    return {
      perfPop, perfOriginBadge, perfScopeBadge, hopBox, pipeRow, hopStratNode, hopAccNode,
      hopQuotaNode, hopModelNode, hopUpstreamNode, hopResponseNode, hopReason
    };
  }

  function appendPerformanceDetails(perfPop, hopBox) {
    var softCard = el("div", "agy-studio-hud-soft-card");
    var heroGrid = el("div", "agy-studio-hud-hero-grid");
    var heroUsageCard = el("div", "agy-studio-hud-hero-card");
    heroUsageCard.appendChild(bindI18n(el("span", "agy-studio-hud-hero-k", ""), "totalUsage"));
    var popTotalUsage = el("span", "agy-studio-hud-hero-v is-muted", "-");
    var heroUsageSub = el("span", "agy-studio-hud-hero-sub", "-");
    heroUsageCard.appendChild(popTotalUsage);
    heroUsageCard.appendChild(heroUsageSub);

    var heroCostCard = el("div", "agy-studio-hud-hero-card agy-studio-hud-hero-card-r");
    heroCostCard.appendChild(bindI18n(el("span", "agy-studio-hud-hero-k", ""), "totalCost"));
    var heroSessCost = el("span", "agy-studio-hud-hero-v is-muted", "-");
    var heroTurnCostSub = el("span", "agy-studio-hud-hero-sub", tHud("turnCost", { val: "-" }));
    heroCostCard.appendChild(heroSessCost);
    heroCostCard.appendChild(heroTurnCostSub);

    heroGrid.appendChild(heroUsageCard);
    heroGrid.appendChild(heroCostCard);
    softCard.appendChild(heroGrid);
    if (hopBox) {
      softCard.appendChild(hopBox);
    }
    perfPop.appendChild(softCard);

    var traceMatrix = el("div", "agy-studio-hud-trace-matrix");
    var tmHead = el("div", "agy-studio-hud-tm-head");
    tmHead.appendChild(bindI18n(el("span", "", ""), "tokenBreakdown"));
    tmHead.appendChild(bindI18n(el("span", "agy-studio-hud-tm-head-turn", ""), "colTurn"));
    tmHead.appendChild(bindI18n(el("span", "agy-studio-hud-tm-head-sess", ""), "colSession"));
    traceMatrix.appendChild(tmHead);

    var mxInput = createTraceMatrixRow("kvInput");
    var mxCache = createTraceMatrixRow("kvCache");
    var mxOutput = createTraceMatrixRow("kvOutput");
    traceMatrix.appendChild(mxInput.row);
    traceMatrix.appendChild(mxCache.row);
    traceMatrix.appendChild(mxOutput.row);
    perfPop.appendChild(traceMatrix);

    var perfStrip = el("div", "agy-studio-hud-perf-strip");
    var mxTtft = createPerfStatTile("statTtft");
    var mxDur = createPerfStatTile("statDur");
    var mxTps = createPerfStatTile("statSpeed");
    perfStrip.appendChild(mxTtft.row);
    perfStrip.appendChild(mxDur.row);
    perfStrip.appendChild(mxTps.row);
    perfPop.appendChild(perfStrip);
    return {
      popTotalUsage, heroUsageSub, heroSessCost, heroTurnCostSub, mxInput, mxCache, mxOutput,
      mxTtft, mxDur, mxTps, durRow: mxDur.turn.val
    };
  }

  function buildSubagentControl() {
    var subagentTrigger = el("div", "agy-studio-hud-subagent-trigger is-hidden");
    subagentTrigger.setAttribute("tabindex", "0");
    var subagentLiveDot = el("span", "agy-studio-hud-live-dot is-hidden");
    var subagentCount = el("span", "agy-studio-hud-sa-count is-hidden", "");
    var subagentLabel = el("span", "agy-studio-hud-sa-label", "");
    var subagentMeta = el("span", "agy-studio-hud-sa-meta is-hidden", "");
    subagentTrigger.appendChild(subagentLiveDot);
    subagentTrigger.appendChild(subagentCount);
    subagentTrigger.appendChild(subagentLabel);
    subagentTrigger.appendChild(subagentMeta);

    var subagentPop = el("div", "agy-studio-hud-popover agy-studio-hud-subagent-pop");
    var subagentHead = el("div", "agy-studio-hud-pop-head");
    subagentHead.appendChild(bindI18n(el("span", "", ""), "subagentHead"));
    var subagentPopBadge = el("span", "agy-studio-hud-pop-src", "");
    subagentHead.appendChild(subagentPopBadge);
    var subagentList = el("div", "agy-studio-hud-sa-list");
    var subagentFoot = el("div", "agy-studio-hud-sa-foot is-hidden");
    subagentFoot.appendChild(bindI18n(el("span", "", ""), "subagentFoot"));
    var subagentFootVal = el("strong", "", "-");
    subagentFoot.appendChild(subagentFootVal);
    subagentPop.appendChild(subagentHead);
    subagentPop.appendChild(subagentList);
    subagentPop.appendChild(subagentFoot);
    return {
      subagentTrigger, subagentLiveDot, subagentCount, subagentLabel, subagentMeta,
      subagentPop, subagentPopBadge, subagentList, subagentFoot, subagentFootVal
    };
  }

  function buildTopSummary() {
    var topRight = el("div", "agy-studio-hud-top-right");
    var usageKV = createKVItem("kvUsage", "-");
    usageKV.wrap.classList.add("agy-studio-hud-top-usage");
    var costKV = createKVItem("kvCost", "-");
    costKV.wrap.classList.add("agy-studio-hud-top-cost");
    var privacyBtn = el("button", "agy-studio-hud-privacy-btn");
    privacyBtn.type = "button";
    privacyBtn.setAttribute("aria-pressed", "false");
    var privacySvg = svgEl("svg", {
      width: 12,
      height: 12,
      viewBox: "0 0 24 24",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 1.9,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    privacyBtn.appendChild(privacySvg);

    var topFoldBtn = el("button", "agy-studio-hud-top-fold");
    topFoldBtn.type = "button";
    bindI18n(topFoldBtn, "topFoldTitle", "title");
    var topFoldSvg = svgEl("svg", {
      width: 12,
      height: 12,
      viewBox: "0 0 16 16",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 1.65,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    topFoldSvg.appendChild(svgEl("path", { d: "M4.5 6.25 8 9.75l3.5-3.5" }));
    topFoldBtn.appendChild(topFoldSvg);

    var topActions = el("div", "agy-studio-hud-top-actions");
    topActions.appendChild(privacyBtn);
    topActions.appendChild(topFoldBtn);

    topRight.appendChild(usageKV.wrap);
    topRight.appendChild(costKV.wrap);
    topRight.appendChild(topActions);
    return {
      topRight, privacyBtn, privacySvg, topFoldBtn, usageKV, costKV
    };
  }

  function buildMetricsRow(subagentTrigger) {
    var metricsRow = el("div", "agy-studio-hud-metrics-row");
    metricsRow.setAttribute("tabindex", "0");
    var inKV = createKVItem("kvInput", "-");
    inKV.wrap.classList.add("agy-studio-hud-m-in");
    var outKV = createKVItem("kvOutput", "-");
    outKV.wrap.classList.add("agy-studio-hud-m-out");
    var cacheKV = createKVItem("kvCache", "-");
    cacheKV.wrap.classList.add("agy-studio-hud-m-cache");
    var mHair = el("span", "agy-studio-hud-hair");
    var ttftKV = createKVItem("kvTtft", "-");
    ttftKV.wrap.classList.add("agy-studio-hud-m-ttft");
    var durKV = createKVItem("kvDur", "-");
    durKV.wrap.classList.add("agy-studio-hud-m-dur");
    var tpsKV = createKVItem("kvSpeed", "-");
    tpsKV.wrap.classList.add("agy-studio-hud-m-tps");
    var metricsRight = el("div", "agy-studio-hud-metrics-right");
    var stepsTail = el("span", "agy-studio-hud-metrics-tail is-hidden", "");
    var topCtxBtn = el("button", "agy-studio-hud-top-ctx is-hidden");
    topCtxBtn.type = "button";
    bindI18n(topCtxBtn, "topCtxTitle", "title");
    bindI18n(topCtxBtn, "topCtxTitle", "aria-label");
    var topRing = createContextRingSvg(5.5, "agy-studio-hud-top-ctx-ring");
    var topCtxPct = el("span", "agy-studio-hud-top-ctx-pct", "--%");
    topCtxBtn.appendChild(topRing.ringSvg);
    topCtxBtn.appendChild(topCtxPct);
    metricsRow.appendChild(inKV.wrap);
    metricsRow.appendChild(outKV.wrap);
    metricsRow.appendChild(cacheKV.wrap);
    metricsRow.appendChild(mHair);
    metricsRow.appendChild(ttftKV.wrap);
    metricsRow.appendChild(durKV.wrap);
    metricsRow.appendChild(tpsKV.wrap);
    if (subagentTrigger) {
      metricsRight.appendChild(subagentTrigger);
    }
    metricsRight.appendChild(stepsTail);
    metricsRight.appendChild(topCtxBtn);
    metricsRow.appendChild(metricsRight);
    return {
      metricsRow, mHair, inKV, outKV, cacheKV, ttftKV, durKV, tpsKV, stepsTail,
      topCtxBtn, topCtxRingFill: topRing.fill, topCtxCircumference: topRing.circumference, topCtxPct
    };
  }

  function buildFoldControl() {
    // 顶部遥测信息条折叠态右上角展开耳标（用独立 div 包裹同级 foldBtn 与 foldPop，避免点击摘要误触展开）
    var foldWrap = el("div", "agy-studio-hud-fold-wrap");
    var foldBtn = el("button", "agy-studio-hud-fold-btn");
    foldBtn.type = "button";
    var foldDot = el("span", "agy-studio-hud-fold-dot");
    var foldEarQuota = el("span", "agy-studio-hud-fold-ear-quota is-hidden", "");
    var foldChevron = svgEl("svg", {
      class: "agy-studio-hud-fold-chevron",
      width: 12,
      height: 12,
      viewBox: "0 0 16 16",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 1.65,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    foldChevron.appendChild(svgEl("path", { d: "M4.5 9.75 8 6.25l3.5 3.5" }));
    foldBtn.appendChild(foldDot);
    foldBtn.appendChild(foldEarQuota);
    foldBtn.appendChild(foldChevron);

    var foldPop = el("div", "agy-studio-hud-popover agy-studio-hud-fold-pop align-right");
    var foldPopHead = el("div", "agy-studio-hud-pop-head");
    foldPopHead.appendChild(bindI18n(el("span", "", ""), "foldTitle"));
    var foldExpandBtn = bindI18n(el("button", "agy-studio-hud-fold-expand-btn", ""), "foldClickExpand");
    foldExpandBtn.type = "button";
    foldPopHead.appendChild(foldExpandBtn);
    foldPop.appendChild(foldPopHead);

    var foldRouteCard = el("div", "agy-studio-hud-fold-route");
    var foldRouteTop = el("div", "agy-studio-hud-pipe-row is-hidden");
    var foldRouteTopLeft = el("div", "agy-studio-hud-pipe-left");
    var foldRouteStrat = el("span", "agy-studio-hud-hop-node is-strat is-hidden", "");
    var foldRouteAcc = el("span", "agy-studio-hud-hop-node is-acc is-hidden", "");
    foldRouteTopLeft.appendChild(foldRouteStrat);
    foldRouteTopLeft.appendChild(foldRouteAcc);
    var foldRouteQuota = el("span", "agy-studio-hud-pipe-quota agy-studio-hud-quota-pair is-hidden", "");
    foldRouteTop.appendChild(foldRouteTopLeft);
    foldRouteTop.appendChild(foldRouteQuota);
    var foldRouteModel = el("span", "agy-studio-hud-fold-route-model is-hidden", "");
    var foldRouteEmpty = el("span", "agy-studio-hud-fold-route-empty", "-");
    foldRouteCard.appendChild(foldRouteTop);
    foldRouteCard.appendChild(foldRouteModel);
    foldRouteCard.appendChild(foldRouteEmpty);
    foldPop.appendChild(foldRouteCard);

    var foldGrid2 = el("div", "agy-studio-hud-fold-grid2");
    var foldSumIO = createFoldSummaryCard("foldIO");
    var foldSumCache = createFoldSummaryCard("foldCache");
    var foldSumLatency = createFoldSummaryCard("foldLatency");
    var foldSumUsage = createFoldSummaryCard("foldUsageCost");
    foldGrid2.appendChild(foldSumIO.row);
    foldGrid2.appendChild(foldSumCache.row);
    foldGrid2.appendChild(foldSumLatency.row);
    foldGrid2.appendChild(foldSumUsage.row);
    foldPop.appendChild(foldGrid2);
    foldWrap.appendChild(foldBtn);
    foldWrap.appendChild(foldPop);
    return {
      foldWrap, foldPop, foldBtn, foldExpandBtn, foldEarQuota, foldRouteTop, foldRouteStrat, foldRouteAcc, foldRouteQuota,
      foldRouteModel, foldRouteEmpty, foldSumIO: foldSumIO.val, foldSumCache: foldSumCache.val,
      foldSumLatency: foldSumLatency.val, foldSumUsage: foldSumUsage.val
    };
  }

  function clearFoldPopoverTimers() {
    if (state.foldPopOpenTimer) {
      clearTimeout(state.foldPopOpenTimer);
      state.foldPopOpenTimer = null;
    }
    if (state.foldPopCloseTimer) {
      clearTimeout(state.foldPopCloseTimer);
      state.foldPopCloseTimer = null;
    }
  }

  function closeFoldPopover() {
    clearFoldPopoverTimers();
    if (state.els && state.els.foldPop) {
      state.els.foldPop.classList.remove("is-open");
    }
  }

  function bindFoldPopoverInteractions(foldWrap, foldBtn, foldPop, foldExpandBtn) {
    var openFoldPop = function () {
      if (state.unmounted || !state.topCollapsed || state.suppressFoldHover) {
        return;
      }
      adjustPopoverAlign(foldWrap, foldPop, 380);
      closeAllHudPopovers(foldPop);
      foldPop.classList.add("is-open");
    };
    foldWrap.addEventListener("mouseenter", function () {
      if (state.unmounted || !state.topCollapsed) {
        return;
      }
      if (state.suppressFoldHover) {
        if (Date.now() - (state.collapsedAtMs || 0) < 450) {
          return;
        }
        state.suppressFoldHover = false;
      }
      if (state.foldPopCloseTimer) {
        clearTimeout(state.foldPopCloseTimer);
        state.foldPopCloseTimer = null;
      }
      if (foldPop.classList.contains("is-open") || state.foldPopOpenTimer) {
        return;
      }
      state.foldPopOpenTimer = setTimeout(function () {
        state.foldPopOpenTimer = null;
        openFoldPop();
      }, 280);
    });
    foldWrap.addEventListener("mouseleave", function () {
      if (state.foldPopOpenTimer) {
        clearTimeout(state.foldPopOpenTimer);
        state.foldPopOpenTimer = null;
      }
      state.suppressFoldHover = false;
      if (!foldPop.classList.contains("is-open")) {
        return;
      }
      if (state.foldPopCloseTimer) {
        clearTimeout(state.foldPopCloseTimer);
      }
      state.foldPopCloseTimer = setTimeout(function () {
        state.foldPopCloseTimer = null;
        foldPop.classList.remove("is-open");
      }, 140);
    });
    foldBtn.addEventListener("keyup", function (ev) {
      if (ev && ev.key === "Tab" && state.topCollapsed && !state.suppressFoldHover) {
        openFoldPop();
      }
    });
    var expandFromFold = function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      toggleTopBarCollapse();
    };
    foldBtn.addEventListener("click", expandFromFold);
    if (foldExpandBtn) {
      foldExpandBtn.addEventListener("click", expandFromFold);
    }
  }

  function buildTopBar() {
    var top = el("div", "agy-studio-hud-top is-empty");
    top.setAttribute(HUD_TOP_ATTR, "1");
    top.setAttribute("data-theme", detectTheme());

    var topInner = el("div", "agy-studio-hud-top-inner");
    var routeRow = el("div", "agy-studio-hud-route-row");
    var topLeft = el("div", "agy-studio-hud-top-left");
    var route = buildRouteTrigger();
    var { topTrigger, quotaTrigger, modelArrow, modelChip } = route;
    var popover = buildRoutePopover();
    var { perfPop, hopBox, hopQuotaNode } = popover;
    var details = appendPerformanceDetails(perfPop, hopBox);
    var quota = buildQuotaPopover();
    var { quotaPop, quotaJumpBtn } = quota;
    topLeft.appendChild(topTrigger);
    topLeft.appendChild(quotaTrigger);
    topLeft.appendChild(modelArrow);
    topLeft.appendChild(modelChip);

    var subagents = buildSubagentControl();
    var { subagentTrigger, subagentPop } = subagents;

    var { topRight, privacyBtn, privacySvg, topFoldBtn, usageKV, costKV } = buildTopSummary();
    routeRow.appendChild(topLeft);
    routeRow.appendChild(topRight);

    var metrics = buildMetricsRow(subagentTrigger);
    var { metricsRow } = metrics;

    topInner.appendChild(routeRow);
    topInner.appendChild(metricsRow);
    topInner.appendChild(perfPop);
    topInner.appendChild(quotaPop);
    topInner.appendChild(subagentPop);
    top.appendChild(topInner);

    var fold = buildFoldControl();
    var { foldWrap, foldBtn, foldPop, foldExpandBtn } = fold;
    top.appendChild(foldWrap);

    var alignSubagents = function () {
      if (typeof flushPendingSubagentList === "function") {
        flushPendingSubagentList();
      }
      try {
        var innerRect = topInner.getBoundingClientRect();
        var trigRect = subagentTrigger.getBoundingClientRect();
        if (innerRect && trigRect && innerRect.width > 0 && trigRect.width > 0) {
          var popWidth = Math.min(innerRect.width, 440);
          var offsetLeft = trigRect.right - innerRect.left - popWidth;
          var clampedLeft = Math.max(0, Math.min(offsetLeft, Math.max(0, innerRect.width - popWidth)));
          subagentPop.style.left = Math.round(clampedLeft) + "px";
          subagentPop.style.right = "auto";
        } else {
          subagentPop.style.left = "auto";
          subagentPop.style.right = "0px";
        }
      } catch (_) {
        // 忽略布局测量异常
      }
    };
    var canOpenPerfPopover = function () { return !state.topCollapsed; };
    var canOpenQuotaPopover = function () { return !state.topCollapsed && Boolean(state.lastQuotaState && state.lastQuotaState.hasAny); };
    bindClickTogglePopover(topTrigger, perfPop, perfPop, null, canOpenPerfPopover);
    bindClickTogglePopover(modelChip, perfPop, perfPop, null, canOpenPerfPopover);
    bindClickTogglePopover(metricsRow, perfPop, perfPop, null, canOpenPerfPopover);
    bindClickTogglePopover(quotaTrigger, quotaPop, quotaPop, alignQuotaPopover, canOpenQuotaPopover);
    bindClickTogglePopover(hopQuotaNode, quotaPop, quotaPop, alignQuotaPopover, canOpenQuotaPopover);
    quotaJumpBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      togglePopoverState(null, perfPop, perfPop, null, canOpenPerfPopover);
    });
    bindDeferredContextToggle(metrics.topCtxBtn);
    bindClickTogglePopover(subagentTrigger, subagentPop, subagentPop, alignSubagents);
    privacyBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      toggleHudPrivacy();
    });
    topFoldBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      toggleTopBarCollapse();
    });
    bindFoldPopoverInteractions(foldWrap, foldBtn, foldPop, foldExpandBtn);

    state.els = Object.assign(state.els || {}, { top, topInner, privacyBtn, privacySvg, usageKV, costKV }, route, popover, quota, details, subagents, metrics, fold);
    syncPrivacyButtonState(detectHostPrivacyMode(state.metrics));
    state.topEl = top;
    return top;
  }
