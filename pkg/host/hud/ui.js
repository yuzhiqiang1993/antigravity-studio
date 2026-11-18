  function ensureStyles() {
    if (document.getElementById(STYLE_ID)) {
      return;
    }
    try {
      var styleEl = document.createElement("style");
      styleEl.id = STYLE_ID;
      styleEl.textContent = CSS_TEXT;
      (document.head || document.documentElement).appendChild(styleEl);
      return;
    } catch (_) {
      // 若页面开启了极端严格 CSP 拦截 style.textContent，回退使用 Constructable Stylesheets
    }
    try {
      if (typeof CSSStyleSheet === "function" && Array.isArray(document.adoptedStyleSheets)) {
        var sheet = new CSSStyleSheet();
        sheet.replaceSync(CSS_TEXT);
        document.adoptedStyleSheets = document.adoptedStyleSheets.concat([sheet]);
        state.styleSheet = sheet;
      }
    } catch (_) {
      // 忽略样式回退错误
    }
  }

  function removeStyles() {
    var existing = document.getElementById(STYLE_ID);
    if (existing && existing.parentNode) {
      existing.parentNode.removeChild(existing);
    }
    if (state.styleSheet && Array.isArray(document.adoptedStyleSheets)) {
      document.adoptedStyleSheets = document.adoptedStyleSheets.filter(function (s) {
        return s !== state.styleSheet;
      });
      state.styleSheet = null;
    }
  }

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) {
      node.className = className;
    }
    if (text !== undefined && text !== null) {
      node.textContent = String(text);
    }
    return node;
  }

  function svgEl(tag, attrs) {
    var node = document.createElementNS("http://www.w3.org/2000/svg", tag);
    if (attrs) {
      Object.keys(attrs).forEach(function (k) {
        node.setAttribute(k, String(attrs[k]));
      });
    }
    return node;
  }

  function createStatBlock(labelKey) {
    var box = el("div", "agy-studio-hud-stat");
    var label = bindI18n(el("div", "agy-studio-hud-stat-label", ""), labelKey);
    var val = el("div", "agy-studio-hud-stat-val", "-");
    box.appendChild(label);
    box.appendChild(val);
    return { box: box, val: val };
  }

  function createRow(labelText, dotColor) {
    var row = el("div", "agy-studio-hud-row");
    var left = el("span", "agy-studio-hud-row-left");
    var dot = el("span", "agy-studio-hud-dot");
    dot.style.backgroundColor = dotColor || "#94a3b8";
    left.appendChild(dot);
    var label = el("span", "", labelText);
    left.appendChild(label);
    var val = el("span", "agy-studio-hud-row-val", "-");
    row.appendChild(left);
    row.appendChild(val);
    return { row: row, dot: dot, label: label, val: val };
  }

  function setRowItem(item, visible, labelText, dotColor, valText) {
    if (!item || !item.row) {
      return;
    }
    setClassFlag(item.row, "is-hidden", !visible);
    if (!visible) {
      return;
    }
    if (item.label && labelText !== undefined) {
      setTextIfChanged(item.label, labelText);
    }
    if (item.dot && dotColor && item.dot.style.backgroundColor !== dotColor) {
      item.dot.style.backgroundColor = dotColor;
    }
    if (item.val && valText !== undefined) {
      setTextIfChanged(item.val, valText);
    }
  }

  function createKVItem(labelKey, initialVal) {
    var wrap = el("span", "agy-studio-hud-kv");
    var k = bindI18n(el("span", "agy-studio-hud-k", ""), labelKey);
    var v = el("span", "agy-studio-hud-v is-muted", initialVal || "-");
    wrap.appendChild(k);
    wrap.appendChild(v);
    return { wrap: wrap, key: k, val: v };
  }

  function setKVItem(item, val, titleText, muted) {
    if (!item || !item.val) {
      return;
    }
    var text = val !== undefined && val !== null && val !== "" ? String(val) : "-";
    setTextIfChanged(item.val, text);
    setClassFlag(item.val, "is-muted", muted !== undefined ? Boolean(muted) : text === "-");
    if (titleText !== undefined) {
      item.wrap.title = titleText || "";
    }
  }

  function createFoldSummaryCard(labelKey) {
    var card = el("div", "agy-studio-hud-fold-card");
    var label = bindI18n(el("span", "agy-studio-hud-fold-card-k", ""), labelKey);
    var val = el("strong", "agy-studio-hud-fold-card-v", "-");
    card.appendChild(label);
    card.appendChild(val);
    return { row: card, val: val };
  }

  function createModelChainRow(labelKey) {
    var row = el("div", "agy-studio-hud-mc-row is-hidden");
    var k = bindI18n(el("span", "agy-studio-hud-mc-k", ""), labelKey);
    var v = el("span", "agy-studio-hud-mc-v", "");
    row.appendChild(k);
    row.appendChild(v);
    return { row: row, val: v };
  }

  function setModelChainRow(item, visible, text) {
    if (!item || !item.row) {
      return;
    }
    setClassFlag(item.row, "is-hidden", !visible);
    if (visible && item.val) {
      setTextIfChanged(item.val, text);
      item.val.title = text;
    }
  }

  function createTraceMatrixRow(labelKey) {
    var row = el("div", "agy-studio-hud-tm-row");
    var label = bindI18n(el("span", "agy-studio-hud-tm-label", ""), labelKey);
    var turnCell = el("div", "agy-studio-hud-tm-cell");
    var turnVal = el("span", "agy-studio-hud-tm-val is-muted", "-");
    var turnNote = el("span", "agy-studio-hud-tm-note is-hidden", "");
    turnCell.appendChild(turnVal);
    turnCell.appendChild(turnNote);

    var sessCell = el("div", "agy-studio-hud-tm-cell");
    var sessVal = el("span", "agy-studio-hud-tm-val is-muted", "-");
    var sessNote = el("span", "agy-studio-hud-tm-note is-hidden", "");
    sessCell.appendChild(sessVal);
    sessCell.appendChild(sessNote);

    row.appendChild(label);
    row.appendChild(turnCell);
    row.appendChild(sessCell);
    return {
      row: row,
      label: label,
      turn: { cell: turnCell, val: turnVal, note: turnNote },
      sess: { cell: sessCell, val: sessVal, note: sessNote }
    };
  }

  function createPerfStatTile(labelKey) {
    var tile = el("div", "agy-studio-hud-ps-cell");
    var label = bindI18n(el("span", "agy-studio-hud-ps-label", ""), labelKey);
    var turnVal = el("span", "agy-studio-hud-ps-val is-muted", "-");
    var avgRow = el("div", "agy-studio-hud-ps-avg");
    avgRow.appendChild(bindI18n(el("span", "", ""), "statAvg"));
    var sessVal = el("span", "agy-studio-hud-ps-avg-val is-muted", "-");
    avgRow.appendChild(sessVal);
    tile.appendChild(label);
    tile.appendChild(turnVal);
    tile.appendChild(avgRow);
    return {
      row: tile,
      label: label,
      turn: { cell: tile, val: turnVal, note: null },
      sess: { cell: avgRow, val: sessVal, note: null }
    };
  }

  function setTraceCell(cell, valText, noteText, tone, titleText) {
    if (!cell || !cell.val) {
      return;
    }
    var txt = valText !== undefined && valText !== null && valText !== "" ? String(valText) : "-";
    setTextIfChanged(cell.val, txt);
    setClassFlag(cell.val, "is-muted", txt === "-");
    setClassFlag(cell.val, "is-cache", tone === "cache" && txt !== "-");
    setClassFlag(cell.val, "is-cost", tone === "cost" && txt !== "-");
    setClassFlag(cell.val, "is-live", tone === "live" && txt !== "-");
    if (cell.note) {
      var note = noteText ? String(noteText) : "";
      setTextIfChanged(cell.note, note);
      setClassFlag(cell.note, "is-hidden", !note);
    }
    if (titleText !== undefined) {
      cell.cell.title = titleText || "";
    }
  }

  function formatConciseDecisionReason(reason, carrierText) {
    if (!reason) {
      return "";
    }
    var out = String(reason).trim();
    if (carrierText) {
      out = out.replace(": " + carrierText, "").replace("：" + carrierText, "").trim();
      if (out === "沿用当前会话绑定账号") {
        out = "沿用绑定账号";
      } else if (out === "Reused session account") {
        out = "Reused account";
      }
    }
    return out;
  }

  function stripModelPrefixFE(raw) {
    var s = String(raw || "").trim();
    if (!s) {
      return "";
    }
    var idx = s.lastIndexOf("/models/");
    if (idx >= 0) {
      s = s.slice(idx + 8);
    }
    return s.replace(/^(official-variant:|official-binding:|variant:|binding:|catalog:|runtime:|models\/)/, "").trim();
  }

  function closeAllHudPopovers(exceptOwner) {
    var els = state.els;
    if (!els) {
      return;
    }
    if (els.optHistoryWrap && els.optHistoryWrap !== exceptOwner) {
      closeOptimizeLogs();
    }
    if (els.perfPop && els.perfPop !== exceptOwner) {
      els.perfPop.classList.remove("is-open");
    }
    if (els.ctxSeg && els.ctxSeg !== exceptOwner) {
      els.ctxSeg.classList.remove("is-open");
    }
    if (els.subagentPop && els.subagentPop !== exceptOwner) {
      els.subagentPop.classList.remove("is-open");
    }
  }

  function bindClickTogglePopover(triggerEl, popEl, ownerEl, alignFn, canOpenFn) {
    if (!triggerEl || !ownerEl) {
      return;
    }
    var toggle = function (ev) {
      if (popEl && ev && ev.target && typeof popEl.contains === "function" && popEl.contains(ev.target)) {
        return;
      }
      if (ev) {
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      }
      if (ownerEl.classList.contains("is-open")) {
        ownerEl.classList.remove("is-open");
        return;
      }
      if (canOpenFn && !canOpenFn()) {
        return;
      }
      closeAllHudPopovers(ownerEl);
      if (typeof alignFn === "function") {
        alignFn();
      }
      ownerEl.classList.add("is-open");
    };
    triggerEl.addEventListener("click", toggle);
    triggerEl.addEventListener("keydown", function (ev) {
      if (!ev || (ev.key !== "Enter" && ev.key !== " ")) {
        return;
      }
      if (ev.target && ev.target !== triggerEl) {
        return;
      }
      toggle(ev);
    });
  }

  function applyCollapseState(collapsed) {
    var next = Boolean(collapsed);
    if (next && !state.topCollapsed) {
      closeAllHudPopovers();
    }
    state.topCollapsed = next;
    if (state.topEl) {
      setClassFlag(state.topEl, "is-collapsed", next);
      state.topEl.setAttribute("aria-hidden", next ? "true" : "false");
    }
    if (state.hudEl) {
      setClassFlag(state.hudEl, "is-collapsed", next);
    }
    if (state.els && state.els.foldBtn) {
      setClassFlag(state.els.foldBtn, "is-expanded", !next);
      state.els.foldBtn.setAttribute("aria-expanded", next ? "false" : "true");
      state.els.foldBtn.title = tHud(next ? "foldExpandTitle" : "foldCollapseTitle");
    }
  }

  function toggleTopBarCollapse() {
    var next = !state.topCollapsed;
    writeCollapsedPref(next);
    applyCollapseState(next);
  }

  function setOptimizeIconMode(svgNode, mode) {
    if (!svgNode) {
      return;
    }
    var nextMode = mode || "idle";
    if (svgNode.__hudMode === nextMode) {
      return;
    }
    svgNode.__hudMode = nextMode;
    while (svgNode.firstChild) {
      svgNode.removeChild(svgNode.firstChild);
    }
    if (nextMode === "loading") {
      svgNode.appendChild(svgEl("path", { d: "M21 12a9 9 0 1 1-6.219-8.56", "stroke-width": 2.1 }));
      return;
    }
    if (nextMode === "success") {
      svgNode.appendChild(svgEl("path", { d: "M20 6 9 17l-5-5", "stroke-width": 2.2 }));
      return;
    }
    svgNode.appendChild(svgEl("path", {
      d: "M9.937 15.5A2 2 0 0 0 8.5 14.063l-6.135-1.582a.5.5 0 0 1 0-.962L8.5 9.936A2 2 0 0 0 9.937 8.5l1.582-6.135a.5.5 0 0 1 .963 0L14.063 8.5A2 2 0 0 0 15.5 9.937l6.135 1.581a.5.5 0 0 1 0 .964L15.5 14.063a2 2 0 0 0-1.437 1.437l-1.582 6.135a.5.5 0 0 1-.963 0z"
    }));
    svgNode.appendChild(svgEl("path", { d: "M20 3v4" }));
    svgNode.appendChild(svgEl("path", { d: "M22 5h-4" }));
    svgNode.appendChild(svgEl("path", { d: "M4 17v2" }));
    svgNode.appendChild(svgEl("path", { d: "M5 18H3" }));
  }

  function buildHUD() {
    var hud = el("div", "agy-studio-hud");
    hud.setAttribute(HUD_ATTR, "1");
    hud.setAttribute("data-theme", detectTheme());

    // 1. 底部原生控件：上下文占用环 + 百分比 · 已用/上限（合并于此）
    var ctxSeg = el("div", "agy-studio-hud-seg");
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

    // 2. ✦ 增强提示词图标按钮（仅在输入框有值时显示，纯图标 + 悬停提示浮层）
    var optBtn = el("button", "agy-studio-hud-btn is-hidden");
    optBtn.type = "button";
    var initOptTitle = tHud("optIdle");
    var initOptModel = tHud("optDefaultModel");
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

    var optHistoryWrap = el("div", "agy-studio-hud-history");
    var optHistoryBtn = bindI18n(el("button", "agy-studio-hud-history-btn"), "optHistory", "aria-label");
    bindI18n(optHistoryBtn, "optHistory", "title");
    optHistoryBtn.type = "button";
    optHistoryBtn.setAttribute("aria-expanded", "false");
    optHistoryBtn.setAttribute("aria-controls", "agy-studio-hud-opt-history");
    var historyIcon = svgEl("svg", { width: 13, height: 13, viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", "stroke-width": 1.7, "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true" });
    historyIcon.appendChild(svgEl("path", { d: "M3 11a9 9 0 1 1 2.6 7M3 4v7h7M12 7v5l3 2" }));
    optHistoryBtn.appendChild(historyIcon);
    var optHistoryPop = bindI18n(el("div", "agy-studio-hud-popover agy-studio-hud-history-pop"), "optHistory", "aria-label");
    optHistoryPop.id = "agy-studio-hud-opt-history";
    optHistoryPop.setAttribute("role", "region");
    optHistoryPop.appendChild(bindI18n(el("div", "agy-studio-hud-pop-head"), "optHistory"));
    optHistoryPop.appendChild(bindI18n(el("div", "agy-studio-hud-history-scope"), "optHistoryScope"));
    var optHistoryNotice = el("div", "agy-studio-hud-history-notice is-hidden");
    var optHistoryList = el("div", "agy-studio-hud-history-list");
    optHistoryList.setAttribute("role", "list");
    optHistoryList.setAttribute("aria-live", "polite");
    optHistoryPop.appendChild(optHistoryNotice);
    optHistoryPop.appendChild(optHistoryList);
    optHistoryWrap.appendChild(optHistoryBtn);
    optHistoryWrap.appendChild(optHistoryPop);
    optHistoryBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      toggleOptimizeLogs();
    });

    // 3. 顶部遥测信息条折叠/展开开关（位于右侧，收放时前序控件水平位置保持静止）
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
      "stroke-width": 1.7,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    foldChevron.appendChild(svgEl("path", { d: "M4 6l4 4 4-4" }));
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

    var toast = el("div", "agy-studio-hud-toast");

    var hudSep = el("span", "agy-studio-hud-sep");
    hud.appendChild(ctxSeg);
    hud.appendChild(hudSep);
    hud.appendChild(optBtn);
    hud.appendChild(optHistoryWrap);
    hud.appendChild(foldBtn);
    hud.appendChild(toast);

    // 点击切换上下文详情弹窗（移除 hover 触发，避免无意识悬浮误触）
    var alignCtx = function () { adjustPopoverAlign(ctxSeg, ctxPop, 340); };
    var alignOptTip = function () { adjustPopoverAlign(optBtn, optTip, 220); };
    var alignFold = function () { adjustPopoverAlign(foldBtn, foldPop, 380); };
    bindClickTogglePopover(ctxSeg, ctxPop, ctxSeg, alignCtx);
    optBtn.addEventListener("mouseenter", alignOptTip);
    optBtn.addEventListener("focusin", alignOptTip);
    foldBtn.addEventListener("mouseenter", alignFold);
    foldBtn.addEventListener("focusin", alignFold);
    foldBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      toggleTopBarCollapse();
    });
    optBtn.addEventListener("mousedown", function (ev) {
      // 阻止按钮按下抢夺输入框焦点，保持编辑器活动选区与撤销栈连续
      ev.preventDefault();
    });
    optBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers(state.els.optHistoryWrap);
      handleOptimizeClick();
    });

    state.els = Object.assign(state.els || {}, {
      hud: hud,
      ctxSeg: ctxSeg,
      ctxPop: ctxPop,
      circumference: circumference,
      ringFill: fill,
      pctLabel: pctLabel,
      capSep: capSep,
      capLabel: capLabel,
      ctxModelBadge: ctxModelBadge,
      ctxPopPct: ctxPopPct,
      ctxSourceBadge: ctxSourceBadge,
      ctxBarFill: ctxBarFill,
      ctxBarThreshold: ctxBarThreshold,
      usedStat: usedStat.val,
      limitStat: limitStat.val,
      remStat: remStat.val,
      ctxRowItems: ctxRowItems,
      optBtn: optBtn,
      optHistoryWrap: optHistoryWrap,
      optHistoryBtn: optHistoryBtn,
      optHistoryPop: optHistoryPop,
      optHistoryList: optHistoryList,
      optHistoryNotice: optHistoryNotice,
      sparkIcon: sparkIcon,
      sparkSvg: sparkSvg,
      optTip: optTip,
      optTipTitle: optTipTitle,
      optTipSep: optTipSep,
      optTipModel: optTipModel,
      foldBtn: foldBtn,
      foldRouteTop: foldRouteTop,
      foldRouteStrat: foldRouteStrat,
      foldRouteAcc: foldRouteAcc,
      foldRouteQuota: foldRouteQuota,
      foldRouteModel: foldRouteModel,
      foldRouteEmpty: foldRouteEmpty,
      foldSumIO: foldSumIO.val,
      foldSumCache: foldSumCache.val,
      foldSumLatency: foldSumLatency.val,
      foldSumUsage: foldSumUsage.val,
      toast: toast
    });
    state.hudEl = hud;
    return hud;
  }

  function buildTopBar() {
    var top = el("div", "agy-studio-hud-top is-empty");
    top.setAttribute(HUD_TOP_ATTR, "1");
    top.setAttribute("data-theme", detectTheme());

    var topInner = el("div", "agy-studio-hud-top-inner");
    var routeRow = el("div", "agy-studio-hud-route-row");
    var topLeft = el("div", "agy-studio-hud-top-left");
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
    perfPop.appendChild(hopBox);

    var heroGrid = el("div", "agy-studio-hud-hero-grid");
    var heroUsageCard = el("div", "agy-studio-hud-hero-card");
    heroUsageCard.appendChild(bindI18n(el("span", "agy-studio-hud-hero-k", ""), "totalUsage"));
    var popTotalUsage = el("span", "agy-studio-hud-hero-v is-muted", "-");
    var heroUsageSub = el("span", "agy-studio-hud-hero-sub", "-");
    heroUsageCard.appendChild(popTotalUsage);
    heroUsageCard.appendChild(heroUsageSub);

    var heroCostCard = el("div", "agy-studio-hud-hero-card");
    heroCostCard.appendChild(bindI18n(el("span", "agy-studio-hud-hero-k", ""), "totalCost"));
    var heroSessCost = el("span", "agy-studio-hud-hero-v is-muted", "-");
    var heroTurnCostSub = el("span", "agy-studio-hud-hero-sub", tHud("turnCost", { val: "-" }));
    heroCostCard.appendChild(heroSessCost);
    heroCostCard.appendChild(heroTurnCostSub);

    heroGrid.appendChild(heroUsageCard);
    heroGrid.appendChild(heroCostCard);
    perfPop.appendChild(heroGrid);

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
    topLeft.appendChild(topTrigger);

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
    topLeft.appendChild(subagentTrigger);

    var topRight = el("div", "agy-studio-hud-top-right");
    var usageKV = createKVItem("kvUsage", "-");
    var costKV = createKVItem("kvCost", "-");
    var topFoldBtn = el("button", "agy-studio-hud-top-fold");
    topFoldBtn.type = "button";
    bindI18n(topFoldBtn, "topFoldTitle", "title");
    var topFoldSvg = svgEl("svg", {
      width: 12,
      height: 12,
      viewBox: "0 0 16 16",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 1.7,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    topFoldSvg.appendChild(svgEl("path", { d: "M4 4.5h8" }));
    topFoldSvg.appendChild(svgEl("path", { d: "M5 10.5L8 7.5l3 3" }));
    topFoldBtn.appendChild(topFoldSvg);

    topRight.appendChild(usageKV.wrap);
    topRight.appendChild(costKV.wrap);
    topRight.appendChild(topFoldBtn);

    routeRow.appendChild(topLeft);
    routeRow.appendChild(topRight);

    var metricsRow = el("div", "agy-studio-hud-metrics-row");
    metricsRow.setAttribute("tabindex", "0");
    var inKV = createKVItem("kvInput", "-");
    var outKV = createKVItem("kvOutput", "-");
    var cacheKV = createKVItem("kvCache", "-");
    var ttftKV = createKVItem("kvTtft", "-");
    var durKV = createKVItem("kvDur", "-");
    var tpsKV = createKVItem("kvSpeed", "-");
    var stepsTail = el("span", "agy-studio-hud-metrics-tail is-hidden", "");
    metricsRow.appendChild(inKV.wrap);
    metricsRow.appendChild(outKV.wrap);
    metricsRow.appendChild(cacheKV.wrap);
    metricsRow.appendChild(el("span", "agy-studio-hud-hair"));
    metricsRow.appendChild(ttftKV.wrap);
    metricsRow.appendChild(durKV.wrap);
    metricsRow.appendChild(tpsKV.wrap);
    metricsRow.appendChild(stepsTail);

    topInner.appendChild(routeRow);
    topInner.appendChild(metricsRow);
    topInner.appendChild(perfPop);
    topInner.appendChild(subagentPop);
    top.appendChild(topInner);

    var alignSubagents = function () {
      try {
        var innerRect = topInner.getBoundingClientRect();
        var trigRect = subagentTrigger.getBoundingClientRect();
        if (innerRect && trigRect && innerRect.width > 0) {
          var popWidth = Math.min(innerRect.width, 372);
          var offsetLeft = trigRect.left - innerRect.left;
          var clampedLeft = Math.max(0, Math.min(offsetLeft, Math.max(0, innerRect.width - popWidth)));
          subagentPop.style.left = Math.round(clampedLeft) + "px";
          subagentPop.style.right = "auto";
        }
      } catch (_) {
        // 忽略布局测量异常
      }
    };
    var canOpenPerfPopover = function () { return !state.topCollapsed; };
    bindClickTogglePopover(topTrigger, perfPop, perfPop, null, canOpenPerfPopover);
    bindClickTogglePopover(metricsRow, perfPop, perfPop, null, canOpenPerfPopover);
    bindClickTogglePopover(subagentTrigger, subagentPop, subagentPop, alignSubagents);
    topFoldBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      toggleTopBarCollapse();
    });

    state.els = Object.assign(state.els || {}, {
      top: top,
      topInner: topInner,
      topTrigger: topTrigger,
      perfPop: perfPop,
      subagentPop: subagentPop,
      metricsRow: metricsRow,
      topSourceChip: topSourceChip,
      topSourceText: topSourceText,
      strategyTag: strategyTag,
      accountPill: accountPill,
      relayMark: relayMark,
      accountName: accountName,
      quotaPill: quotaPill,
      modelArrow: modelArrow,
      modelChip: modelChip,
      hopBox: hopBox,
      pipeRow: pipeRow,
      hopStratNode: hopStratNode,
      hopAccNode: hopAccNode,
      hopQuotaNode: hopQuotaNode,
      pipeSub: pipeSub,
      hopModelNode: hopModelNode,
      pipeShortReason: pipeShortReason,
      hopReason: hopReason,
      modelChainBox: modelChainBox,
      mcReqRow: mcReqRow,
      mcRunRow: mcRunRow,
      mcUpRow: mcUpRow,
      mcRespRow: mcRespRow,
      inKV: inKV,
      outKV: outKV,
      cacheKV: cacheKV,
      ttftKV: ttftKV,
      durKV: durKV,
      tpsKV: tpsKV,
      usageKV: usageKV,
      costKV: costKV,
      perfOriginBadge: perfOriginBadge,
      perfScopeBadge: perfScopeBadge,
      subagentTrigger: subagentTrigger,
      subagentLiveDot: subagentLiveDot,
      subagentCount: subagentCount,
      subagentLabel: subagentLabel,
      subagentMeta: subagentMeta,
      subagentPop: subagentPop,
      subagentPopBadge: subagentPopBadge,
      subagentList: subagentList,
      subagentFoot: subagentFoot,
      subagentFootVal: subagentFootVal,
      mxInput: mxInput,
      mxCache: mxCache,
      mxOutput: mxOutput,
      mxTtft: mxTtft,
      mxDur: mxDur,
      mxTps: mxTps,
      durRow: mxDur.turn.val,
      stepsTail: stepsTail,
      popTotalUsage: popTotalUsage,
      heroUsageSub: heroUsageSub,
      heroSessCost: heroSessCost,
      heroTurnCostSub: heroTurnCostSub
    });
    state.topEl = top;
    return top;
  }

  function adjustPopoverAlign(triggerEl, popEl, minWidthPx) {
    try {
      var rect = triggerEl.getBoundingClientRect();
      var vw = window.innerWidth || document.documentElement.clientWidth || 800;
      var cardEl = (state.observedFooter && findComposerCard(state.observedFooter)) ||
        (typeof triggerEl.closest === "function" ? triggerEl.closest(".surface-composer-card, [data-testid='agent-input-box']") : null);
      var cardRect = cardEl && typeof cardEl.getBoundingClientRect === "function" ? cardEl.getBoundingClientRect() : null;
      var boundLeft = (cardRect && cardRect.width > 0) ? Math.max(0, cardRect.left + 6) : 8;
      var boundRight = (cardRect && cardRect.width > 0) ? Math.min(vw - 8, cardRect.right - 6) : (vw - 8);
      var maxAllowedWidth = Math.max(220, Math.floor(boundRight - boundLeft));
      var needed = Math.min(minWidthPx || 280, maxAllowedWidth);
      popEl.style.maxWidth = maxAllowedWidth + "px";

      var spaceRight = boundRight - rect.left;
      var spaceLeft = rect.right - boundLeft;
      if (spaceRight < needed && spaceLeft >= spaceRight) {
        popEl.classList.add("align-right");
        var overflowLeft = (rect.right - needed) - boundLeft;
        if (overflowLeft < 0) {
          popEl.style.right = Math.round(overflowLeft) + "px";
          popEl.style.left = "auto";
        } else {
          popEl.style.right = "";
          popEl.style.left = "";
        }
      } else {
        popEl.classList.remove("align-right");
        var overflowRight = (rect.left + needed) - boundRight;
        if (overflowRight > 0) {
          popEl.style.left = Math.round(-overflowRight) + "px";
          popEl.style.right = "auto";
        } else {
          popEl.style.left = "";
          popEl.style.right = "";
        }
      }
    } catch (_) {
      // 忽略布局测量异常
    }
  }

  function showToast(msg, durationMs) {
    if (!state.els || !state.els.toast) {
      return;
    }
    var t = state.els.toast;
    t.textContent = msg;
    t.classList.add("is-visible");
    if (state.statusTimer) {
      clearTimeout(state.statusTimer);
    }
    state.statusTimer = setTimeout(function () {
      if (state.els && state.els.toast) {
        state.els.toast.classList.remove("is-visible");
      }
    }, durationMs || 2600);
  }

