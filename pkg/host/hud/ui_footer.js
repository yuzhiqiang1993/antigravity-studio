  function buildContextControl() {
    // 1. 底部原生控件：上下文占用环 + 百分比 · 已用/上限（合并于此）
    var ctxSeg = el("div", "agy-studio-hud-seg is-hidden");
    ctxSeg.setAttribute("tabindex", "0");
    var r = 6;
    var circumference = 2 * Math.PI * r;
    var ringSvg = svgEl("svg", { class: "agy-studio-hud-ring-svg", viewBox: "0 0 16 16", "aria-hidden": "true" });
    var track = svgEl("circle", { class: "agy-studio-hud-ring-track", cx: 8, cy: 8, r: r });
    var fill = svgEl("circle", {
      class: "agy-studio-hud-ring-fill",
      cx: 8,
      cy: 8,
      r: r,
      "stroke-dasharray": circumference.toFixed(2),
      "stroke-dashoffset": circumference.toFixed(2)
    });
    ringSvg.appendChild(track);
    ringSvg.appendChild(fill);
    var pctLabel = el("span", "agy-studio-hud-pct", "--%");
    var capSep = el("span", "agy-studio-hud-cap-sep is-hidden", "·");
    var capLabel = el("span", "agy-studio-hud-cap is-hidden", "");
    ctxSeg.appendChild(ringSvg);
    ctxSeg.appendChild(pctLabel);
    ctxSeg.appendChild(capSep);
    ctxSeg.appendChild(capLabel);

    var ctxPop = el("div", "agy-studio-hud-popover agy-studio-hud-ctx-pop");
    var ctxHead = el("div", "agy-studio-hud-pop-head");
    ctxHead.appendChild(bindI18n(el("span", "", ""), "ctxTitle"));
    var ctxBadges = el("div", "agy-studio-hud-pop-badges");
    var ctxSourceBadge = el("span", "agy-studio-hud-pop-src", tHud("newChat"));
    ctxBadges.appendChild(ctxSourceBadge);
    ctxHead.appendChild(ctxBadges);
    ctxPop.appendChild(ctxHead);

    var ctxMeter = el("div", "agy-studio-hud-ctx-meter");
    var ctxMeterTop = el("div", "agy-studio-hud-ctx-meter-top");
    var ctxModelBadge = el("span", "agy-studio-hud-ctx-model is-hidden", "");
    var ctxPopPct = el("span", "agy-studio-hud-ctx-pct", "--%");
    ctxMeterTop.appendChild(ctxModelBadge);
    ctxMeterTop.appendChild(ctxPopPct);
    var ctxBar = el("div", "agy-studio-hud-bar");
    var ctxBarFill = el("div", "agy-studio-hud-bar-fill");
    var ctxBarThreshold = el("div", "agy-studio-hud-bar-threshold");
    ctxBar.appendChild(ctxBarFill);
    ctxBar.appendChild(ctxBarThreshold);
    ctxMeter.appendChild(ctxMeterTop);
    ctxMeter.appendChild(ctxBar);
    ctxPop.appendChild(ctxMeter);

    var ctxGrid = el("div", "agy-studio-hud-grid3");
    var usedStat = createStatBlock("ctxUsed");
    var limitStat = createStatBlock("ctxLimit");
    var remStat = createStatBlock("ctxRemaining");
    ctxGrid.appendChild(usedStat.box);
    ctxGrid.appendChild(limitStat.box);
    ctxGrid.appendChild(remStat.box);
    ctxPop.appendChild(ctxGrid);

    var ctxSecHead = el("div", "agy-studio-hud-ctx-sec-head");
    ctxSecHead.appendChild(bindI18n(el("span", "", ""), "ctxBreakdown"));
    ctxSecHead.appendChild(bindI18n(el("span", "", ""), "ctxUsageCol"));
    ctxPop.appendChild(ctxSecHead);

    var ctxRows = el("div", "agy-studio-hud-rows");
    var ctxRowItems = [
      createRow("User", "#5b82b8"),
      createRow("Assistant", "#7f76b3"),
      createRow("Thinking", "#b38246"),
      createRow("Tools", "#3a8e7a"),
      createRow("Summaries", "#7e8b9c"),
      createRow("Attachments", "#b36f7b")
    ];
    for (var i = 0; i < ctxRowItems.length; i++) {
      ctxRowItems[i].row.classList.add("is-hidden");
      ctxRows.appendChild(ctxRowItems[i].row);
    }
    ctxPop.appendChild(ctxRows);
    ctxSeg.appendChild(ctxPop);
    return {
      ctxSeg, ctxPop, circumference, ringFill: fill, pctLabel, capSep, capLabel,
      ctxModelBadge, ctxPopPct, ctxSourceBadge, ctxBarFill, ctxBarThreshold,
      usedStat: usedStat.val, limitStat: limitStat.val, remStat: remStat.val, ctxRowItems
    };
  }

  function buildOptimizeControl() {
    // 2. ✦ 增强提示词图标按钮（仅在输入框有值时显示，纯图标 + 悬停提示浮层）
    var optBtn = el("button", "agy-studio-hud-btn is-hidden");
    optBtn.type = "button";
    var initOptTitle = tHud("optIdle");
    var initOptModel = currentOptimizeModelLabel();
    optBtn.setAttribute("aria-label", tHud("optAriaWithModel", { title: initOptTitle, model: initOptModel }));
    var sparkIcon = el("span", "agy-studio-hud-spark");
    var sparkSvg = svgEl("svg", {
      class: "agy-studio-hud-spark-svg",
      width: 13,
      height: 13,
      viewBox: "0 0 24 24",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 1.85,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    setOptimizeIconMode(sparkSvg, "idle");
    sparkIcon.appendChild(sparkSvg);
    optBtn.appendChild(sparkIcon);

    var optTip = el("span", "agy-studio-hud-opt-tip");
    optTip.setAttribute("role", "tooltip");
    var optTipTitle = el("span", "agy-studio-hud-opt-tip-title", initOptTitle);
    var optTipSep = el("span", "agy-studio-hud-opt-tip-sep", "·");
    var optTipModel = el("span", "agy-studio-hud-opt-tip-model", initOptModel);
    optTip.appendChild(optTipTitle);
    optTip.appendChild(optTipSep);
    optTip.appendChild(optTipModel);
    optBtn.appendChild(optTip);
    return {
      optBtn, sparkIcon, sparkSvg, optTip, optTipTitle, optTipSep, optTipModel
    };
  }

  function buildHUD() {
    var hud = el("div", "agy-studio-hud is-empty");
    hud.setAttribute(HUD_ATTR, "1");
    hud.setAttribute("data-theme", detectTheme());

    var context = buildContextControl();
    var optimize = buildOptimizeControl();
    var { ctxSeg, ctxPop } = context;
    var { optBtn, optTip } = optimize;

    var toast = el("div", "agy-studio-hud-toast");

    var sessionAvg = el("span", "agy-studio-hud-session-avg is-hidden");
    sessionAvg.setAttribute("role", "group");
    bindI18n(sessionAvg, "sessionAverages", "aria-label");
    bindI18n(sessionAvg, "sessionAverages", "title");
    var sessionAvgItems = ["statTtft", "statDur", "statSpeed"].map(function (key) {
      var item = createKVItem(key);
      sessionAvg.appendChild(item.wrap);
      return item;
    });

    var hudSep = el("span", "agy-studio-hud-sep is-hidden");
    hud.appendChild(sessionAvg);
    hud.appendChild(ctxSeg);
    hud.appendChild(hudSep);
    hud.appendChild(optBtn);
    hud.appendChild(toast);

    // 点击切换上下文详情弹窗（移除 hover 触发，避免无意识悬浮误触）
    var alignCtx = function () { adjustPopoverAlign(ctxSeg, ctxPop, 340); };
    var alignOptTip = function () { adjustPopoverAlign(optBtn, optTip, 220); };
    bindClickTogglePopover(ctxSeg, ctxPop, ctxSeg, alignCtx);
    optBtn.addEventListener("mouseenter", alignOptTip);
    optBtn.addEventListener("focusin", alignOptTip);
    optBtn.addEventListener("mousedown", function (ev) {
      // 阻止按钮按下抢夺输入框焦点，保持编辑器活动选区与撤销栈连续
      ev.preventDefault();
    });
    optBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      handleOptimizeClick();
    });

    state.els = Object.assign(state.els || {}, { hud, hudSep, sessionAvg, sessionAvgItems }, context, optimize, { toast });
    state.hudEl = hud;
    return hud;
  }
