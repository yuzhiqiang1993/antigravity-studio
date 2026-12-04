  function createUsageWindowRow(labelKey) {
    var row = el("div", "agy-studio-hud-usage-row is-hidden");
    var left = el("div", "agy-studio-hud-usage-row-l");
    var label = bindI18n(el("span", "agy-studio-hud-usage-label", ""), labelKey);
    var reset = el("span", "agy-studio-hud-usage-reset is-hidden", "");
    left.appendChild(label);
    left.appendChild(reset);

    var right = el("div", "agy-studio-hud-usage-row-r");
    var pctText = el("span", "agy-studio-hud-usage-pct", "");
    var ring = createContextRingSvg(6.2, "agy-studio-hud-usage-ring");
    right.appendChild(pctText);
    right.appendChild(ring.ringSvg);

    row.appendChild(left);
    row.appendChild(right);
    return {
      row: row,
      reset: reset,
      pctText: pctText,
      ringFill: ring.fill,
      circumference: ring.circumference
    };
  }

  function createUsageFamilyBlock(familyKey, titleKey) {
    var block = el("div", "agy-studio-hud-usage-family is-hidden");
    block.setAttribute("data-family", familyKey);
    var title = bindI18n(el("div", "agy-studio-hud-usage-family-title", ""), titleKey);
    var weekly = createUsageWindowRow("usageWeeklyLimit");
    var fiveHour = createUsageWindowRow("usageFiveHourLimit");
    block.appendChild(title);
    block.appendChild(weekly.row);
    block.appendChild(fiveHour.row);
    return {
      family: familyKey,
      block: block,
      weekly: weekly,
      fiveHour: fiveHour
    };
  }

  function buildContextControl() {
    // 1. 底部原生控件：上下文占用环 + 百分比 · 已用/上限（合并于此）
    var ctxSeg = el("div", "agy-studio-hud-seg is-hidden");
    ctxSeg.setAttribute("tabindex", "0");
    var ring = createContextRingSvg(6, "agy-studio-hud-ring-svg");
    var circumference = ring.circumference;
    var ringSvg = ring.ringSvg;
    var fill = ring.fill;
    var segText = el("span", "agy-studio-hud-seg-text");
    var pctLabel = el("span", "agy-studio-hud-pct", "--%");
    var capSep = el("span", "agy-studio-hud-cap-sep is-hidden", "·");
    var capLabel = el("span", "agy-studio-hud-cap is-hidden", "");
    segText.appendChild(pctLabel);
    segText.appendChild(capSep);
    segText.appendChild(capLabel);
    ctxSeg.appendChild(ringSvg);
    ctxSeg.appendChild(segText);

    var ctxPop = el("div", "agy-studio-hud-popover agy-studio-hud-ctx-pop");
    var ctxHead = el("div", "agy-studio-hud-pop-head agy-studio-hud-ctx-head");
    ctxHead.appendChild(bindI18n(el("span", "agy-studio-hud-ctx-title", ""), "ctxTitle"));
    var ctxBadges = el("div", "agy-studio-hud-pop-badges");
    var ctxModelBadge = el("span", "agy-studio-hud-ctx-model is-hidden", "");
    var ctxSourceBadge = el("span", "agy-studio-hud-pop-src is-hidden", "");
    ctxBadges.appendChild(ctxModelBadge);
    ctxBadges.appendChild(ctxSourceBadge);
    ctxHead.appendChild(ctxBadges);
    ctxPop.appendChild(ctxHead);

    var ctxMeter = el("div", "agy-studio-hud-ctx-meter");
    var ctxMeterTop = el("div", "agy-studio-hud-ctx-meter-top");
    var ctxPopPct = el("span", "agy-studio-hud-ctx-pct", "--%");
    var ctxPopRatio = el("span", "agy-studio-hud-ctx-ratio is-hidden", "");
    ctxMeterTop.appendChild(ctxPopPct);
    ctxMeterTop.appendChild(ctxPopRatio);

    var ctxBar = el("div", "agy-studio-hud-bar");
    var ctxBarFill = el("div", "agy-studio-hud-bar-fill");
    var ctxBarSegsWrap = el("div", "agy-studio-hud-bar-segs is-hidden");
    var ctxBarSegs = [];
    for (var s = 0; s < 6; s++) {
      var segBar = el("span", "agy-studio-hud-bar-seg is-hidden");
      ctxBarSegsWrap.appendChild(segBar);
      ctxBarSegs.push(segBar);
    }
    var ctxBarThreshold = el("div", "agy-studio-hud-bar-threshold");
    ctxBar.appendChild(ctxBarFill);
    ctxBar.appendChild(ctxBarSegsWrap);
    ctxBar.appendChild(ctxBarThreshold);
    ctxMeter.appendChild(ctxMeterTop);
    ctxMeter.appendChild(ctxBar);
    ctxPop.appendChild(ctxMeter);

    var ctxRows = el("div", "agy-studio-hud-rows");
    var ctxRowItems = [
      createRow("", "#4F86F7"),
      createRow("", "#6366F1"),
      createRow("", "#8B5CF6"),
      createRow("", "#0EA5E9"),
      createRow("", "var(--hud-ctx-msg)"),
      createRow("", "#E07A9A")
    ];
    for (var i = 0; i < ctxRowItems.length; i++) {
      ctxRowItems[i].row.classList.add("is-hidden");
      ctxRows.appendChild(ctxRowItems[i].row);
    }
    var ctxFreeRow = createRow("", "");
    ctxFreeRow.row.classList.add("is-free", "is-hidden");
    bindI18n(ctxFreeRow.label, "ctxFree");
    ctxRows.appendChild(ctxFreeRow.row);
    ctxPop.appendChild(ctxRows);

    var usageSec = el("div", "agy-studio-hud-usage-sec is-hidden");
    var usageHead = el("div", "agy-studio-hud-usage-head");
    usageHead.appendChild(bindI18n(el("span", "agy-studio-hud-usage-title", ""), "usageTitle"));
    var usageAccBadge = el("span", "agy-studio-hud-usage-acc is-hidden", "");
    usageHead.appendChild(usageAccBadge);
    var usageList = el("div", "agy-studio-hud-usage-list");
    var usageGemini = createUsageFamilyBlock("gemini", "usageFamilyGemini");
    var usageClaude = createUsageFamilyBlock("claude", "usageFamilyClaude");
    usageList.appendChild(usageGemini.block);
    usageList.appendChild(usageClaude.block);
    usageSec.appendChild(usageHead);
    usageSec.appendChild(usageList);
    ctxPop.appendChild(usageSec);

    ctxSeg.appendChild(ctxPop);
    return {
      ctxSeg, ctxPop, circumference, ringFill: fill, pctLabel, capSep, capLabel,
      ctxModelBadge, ctxPopPct, ctxPopRatio, ctxSourceBadge,
      ctxBarFill, ctxBarSegsWrap, ctxBarSegs, ctxBarThreshold,
      ctxRows, ctxRowItems, ctxFreeRow,
      usageSec, usageAccBadge, usageFamilies: { gemini: usageGemini, claude: usageClaude }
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
    var alignOptTip = function () { adjustPopoverAlign(optBtn, optTip, 220); };
    bindClickTogglePopover(ctxSeg, ctxPop, ctxSeg, alignContextPopover);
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
