  function buildFoldControl() {
    // 顶部遥测信息条折叠态右上角展开耳标（用独立 div 包裹同级 foldBtn 与 foldPop，避免点击摘要误触展开）
    var foldWrap = el("div", "agy-studio-hud-fold-wrap");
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

    var foldMetrics = el("div", "agy-studio-hud-fold-metrics");
    var foldSumIO = createFoldSummaryCard("foldIO");
    var foldSumCache = createFoldSummaryCard("foldCache");
    var foldSumUsage = createFoldSummaryCard("foldUsageCost");
    foldSumUsage.row.classList.add("is-end", "is-emphasis");
    foldMetrics.appendChild(foldSumIO.row);
    foldMetrics.appendChild(foldSumCache.row);
    foldMetrics.appendChild(foldSumUsage.row);
    foldPop.appendChild(foldMetrics);

    var foldPerf = el("div", "agy-studio-hud-fold-perf");
    var foldSumTtft = createFoldSummaryCard("statTtft");
    var foldSumDur = createFoldSummaryCard("statDur");
    var foldSumTps = createFoldSummaryCard("statSpeed");
    foldSumTps.row.classList.add("is-end");
    foldPerf.appendChild(foldSumTtft.row);
    foldPerf.appendChild(foldSumDur.row);
    foldPerf.appendChild(foldSumTps.row);
    foldPop.appendChild(foldPerf);

    foldWrap.appendChild(foldBtn);
    foldWrap.appendChild(foldPop);
    return {
      foldWrap, foldPop, foldBtn, foldExpandBtn, foldRouteTop, foldRouteStrat, foldRouteAcc, foldRouteQuota,
      foldRouteModel, foldRouteEmpty, foldSumIO: foldSumIO.val, foldSumCache: foldSumCache.val,
      foldSumUsage: foldSumUsage.val, foldSumTtft: foldSumTtft.val, foldSumDur: foldSumDur.val, foldSumTps: foldSumTps.val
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
      if (state.unmounted || !state.topCollapsed || state.suppressFoldHover || (state.els && state.els.poolAnchor)) {
        return;
      }
      adjustPopoverAlign(foldWrap, foldPop, 356);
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
