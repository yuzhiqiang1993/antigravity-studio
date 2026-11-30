  function buildRouteTrigger() {
    var topTrigger = el("div", "agy-studio-hud-top-trigger");
    topTrigger.setAttribute("tabindex", "0");

    var topSourceChip = el("span", "agy-studio-hud-src-chip");
    var liveDot = el("span", "agy-studio-hud-live-dot");
    var topSourceText = el("span", "", tHud("newChat"));
    topSourceChip.appendChild(liveDot);
    topSourceChip.appendChild(topSourceText);

    var strategyTag = el("span", "agy-studio-hud-strategy-tag is-hidden", "");
    var accountPill = el("span", "agy-studio-hud-account-pill is-hidden");
    var relayMark = el("span", "agy-studio-hud-relay-mark is-hidden", "⇄");
    var accountName = el("span", "agy-studio-hud-account-name is-hidden", "");
    var quotaPill = el("span", "agy-studio-hud-quota-pill is-hidden", "");
    accountPill.appendChild(relayMark);
    accountPill.appendChild(accountName);
    accountPill.appendChild(quotaPill);

    var modelArrow = el("span", "agy-studio-hud-arrow-sep is-hidden", "›");
    var modelChip = el("span", "agy-studio-hud-model-chip is-hidden", "");

    topTrigger.appendChild(topSourceChip);
    topTrigger.appendChild(strategyTag);
    topTrigger.appendChild(accountPill);
    topTrigger.appendChild(modelArrow);
    topTrigger.appendChild(modelChip);
    return {
      topTrigger, topSourceChip, topSourceText, strategyTag, accountPill, relayMark,
      accountName, quotaPill, modelArrow, modelChip
    };
  }

  function buildRoutePopover() {
    var perfPop = el("div", "agy-studio-hud-popover agy-studio-hud-perf-pop");
    var perfHead = el("div", "agy-studio-hud-pop-head");
    var perfHeadLeft = el("div", "agy-studio-hud-pop-head-l");
    perfHeadLeft.appendChild(bindI18n(el("span", "", ""), "dispatchAndUsage"));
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
    var hopQuotaNode = el("span", "agy-studio-hud-pipe-quota is-hidden", "");
    pipeRow.appendChild(pipeLeft);
    pipeRow.appendChild(hopQuotaNode);

    var pipeSub = el("div", "agy-studio-hud-pipe-sub is-hidden");
    var pipeShortReason = el("span", "agy-studio-hud-pipe-short-reason is-hidden", "");
    var hopModelNode = el("span", "agy-studio-hud-hop-node is-mono is-hidden", "");
    pipeSub.appendChild(pipeShortReason);
    pipeSub.appendChild(hopModelNode);

    var hopReason = el("div", "agy-studio-hud-hop-reason is-hidden", "");
    var modelChainBox = el("div", "agy-studio-hud-model-chain is-hidden");
    var mcReqRow = createModelChainRow("chainReq");
    var mcRunRow = createModelChainRow("chainRun");
    var mcUpRow = createModelChainRow("chainUp");
    var mcRespRow = createModelChainRow("chainResp");
    modelChainBox.appendChild(mcReqRow.row);
    modelChainBox.appendChild(mcRunRow.row);
    modelChainBox.appendChild(mcUpRow.row);
    modelChainBox.appendChild(mcRespRow.row);

    hopBox.appendChild(pipeRow);
    hopBox.appendChild(hopReason);
    hopBox.appendChild(pipeSub);
    hopBox.appendChild(modelChainBox);
    return {
      perfPop, perfOriginBadge, perfScopeBadge, hopBox, pipeRow, hopStratNode, hopAccNode,
      hopQuotaNode, pipeSub, hopModelNode, pipeShortReason, hopReason, modelChainBox,
      mcReqRow, mcRunRow, mcUpRow, mcRespRow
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
      softCard.appendChild(el("div", "agy-studio-hud-soft-divider"));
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

    topRight.appendChild(usageKV.wrap);
    topRight.appendChild(costKV.wrap);
    topRight.appendChild(topFoldBtn);
    return {
      topRight, topFoldBtn, usageKV, costKV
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
    // 顶部遥测信息条折叠态右上角展开耳标（与顶条收起按钮原地对应，带运行态圆点与悬停摘要浮层）
    var foldBtn = el("button", "agy-studio-hud-fold-btn");
    foldBtn.type = "button";
    var foldDot = el("span", "agy-studio-hud-fold-dot");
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
    foldBtn.appendChild(foldChevron);

    var foldPop = el("div", "agy-studio-hud-popover agy-studio-hud-fold-pop align-right");
    var foldPopHead = el("div", "agy-studio-hud-pop-head");
    foldPopHead.appendChild(bindI18n(el("span", "", ""), "foldTitle"));
    var foldPopSub = bindI18n(el("span", "agy-studio-hud-fold-tip", ""), "foldClickExpand");
    foldPopHead.appendChild(foldPopSub);
    foldPop.appendChild(foldPopHead);

    var foldRouteCard = el("div", "agy-studio-hud-fold-route");
    var foldRouteTop = el("div", "agy-studio-hud-pipe-row is-hidden");
    var foldRouteTopLeft = el("div", "agy-studio-hud-pipe-left");
    var foldRouteStrat = el("span", "agy-studio-hud-hop-node is-strat is-hidden", "");
    var foldRouteAcc = el("span", "agy-studio-hud-hop-node is-acc is-hidden", "");
    foldRouteTopLeft.appendChild(foldRouteStrat);
    foldRouteTopLeft.appendChild(foldRouteAcc);
    var foldRouteQuota = el("span", "agy-studio-hud-pipe-quota is-hidden", "");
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
    foldBtn.appendChild(foldPop);
    return {
      foldPop, foldBtn, foldRouteTop, foldRouteStrat, foldRouteAcc, foldRouteQuota,
      foldRouteModel, foldRouteEmpty, foldSumIO: foldSumIO.val, foldSumCache: foldSumCache.val,
      foldSumLatency: foldSumLatency.val, foldSumUsage: foldSumUsage.val
    };
  }

  function buildTopBar() {
    var top = el("div", "agy-studio-hud-top is-empty");
    top.setAttribute(HUD_TOP_ATTR, "1");
    top.setAttribute("data-theme", detectTheme());

    var topInner = el("div", "agy-studio-hud-top-inner");
    var routeRow = el("div", "agy-studio-hud-route-row");
    var topLeft = el("div", "agy-studio-hud-top-left");
    var route = buildRouteTrigger();
    var { topTrigger } = route;
    var popover = buildRoutePopover();
    var { perfPop, hopBox } = popover;
    var details = appendPerformanceDetails(perfPop, hopBox);
    topLeft.appendChild(topTrigger);

    var subagents = buildSubagentControl();
    var { subagentTrigger, subagentPop } = subagents;

    var { topRight, topFoldBtn, usageKV, costKV } = buildTopSummary();
    routeRow.appendChild(topLeft);
    routeRow.appendChild(topRight);

    var metrics = buildMetricsRow(subagentTrigger);
    var { metricsRow } = metrics;

    topInner.appendChild(routeRow);
    topInner.appendChild(metricsRow);
    topInner.appendChild(perfPop);
    topInner.appendChild(subagentPop);
    top.appendChild(topInner);

    var fold = buildFoldControl();
    var { foldBtn, foldPop } = fold;
    top.appendChild(foldBtn);

    var alignSubagents = function () {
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
    bindClickTogglePopover(topTrigger, perfPop, perfPop, null, canOpenPerfPopover);
    bindClickTogglePopover(metricsRow, perfPop, perfPop, null, canOpenPerfPopover);
    bindDeferredContextToggle(metrics.topCtxBtn);
    bindClickTogglePopover(subagentTrigger, subagentPop, subagentPop, alignSubagents);
    topFoldBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      toggleTopBarCollapse();
    });
    var alignFold = function () { adjustPopoverAlign(foldBtn, foldPop, 380); };
    foldBtn.addEventListener("mouseenter", alignFold);
    foldBtn.addEventListener("focusin", alignFold);
    foldBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      toggleTopBarCollapse();
    });

    state.els = Object.assign(state.els || {}, { top, topInner, usageKV, costKV }, route, popover, details, subagents, metrics, fold);
    state.topEl = top;
    return top;
  }
