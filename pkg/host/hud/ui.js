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

  function createContextRingSvg(r, svgClass) {
    var circumference = 2 * Math.PI * r;
    var ringSvg = svgEl("svg", { class: svgClass || "agy-studio-hud-ring-svg", viewBox: "0 0 16 16", "aria-hidden": "true" });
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
    return { ringSvg: ringSvg, fill: fill, circumference: circumference };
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

  function togglePopoverState(ev, popEl, ownerEl, alignFn, canOpenFn) {
    if (!ownerEl || (popEl && ev && ev.target && typeof popEl.contains === "function" && popEl.contains(ev.target))) {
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
  }

  function bindPopoverActivation(triggerEl, handler) {
    if (!triggerEl) {
      return;
    }
    triggerEl.addEventListener("click", handler);
    triggerEl.addEventListener("keydown", function (ev) {
      if (!ev || (ev.key !== "Enter" && ev.key !== " ") || (ev.target && ev.target !== triggerEl)) {
        return;
      }
      handler(ev);
    });
  }

  function bindClickTogglePopover(triggerEl, popEl, ownerEl, alignFn, canOpenFn) {
    if (!triggerEl || !ownerEl) {
      return;
    }
    bindPopoverActivation(triggerEl, function (ev) {
      togglePopoverState(ev, popEl, ownerEl, alignFn, canOpenFn);
    });
  }

  function bindDeferredContextToggle(triggerEl) {
    bindPopoverActivation(triggerEl, function (ev) {
      var els = state.els;
      if (!els || !els.ctxSeg || !els.ctxPop) {
        return;
      }
      togglePopoverState(ev, els.ctxPop, els.ctxSeg, alignContextPopover);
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
    if (state.observedFooter) {
      updateCompactMode(state.observedFooter);
    }
  }

  function syncHudSepVisibility(els) {
    var e = els || state.els;
    if (!e || !e.hudSep || !e.ctxSeg || !e.optBtn) {
      return;
    }
    var showSep = !e.ctxSeg.classList.contains("is-hidden") && !e.optBtn.classList.contains("is-hidden");
    setClassFlag(e.hudSep, "is-hidden", !showSep);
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

  function resolveComposerTopAnchor(triggerEl) {
    var topEl = state.topEl;
    if (topEl && !topEl.classList.contains("is-empty") && !topEl.classList.contains("is-collapsed") && typeof topEl.getBoundingClientRect === "function") {
      var topRect = topEl.getBoundingClientRect();
      if (topRect && topRect.height > 0) {
        return topRect;
      }
    }
    var cardEl = (state.observedFooter && findComposerCard(state.observedFooter)) ||
      (triggerEl && typeof triggerEl.closest === "function" ? triggerEl.closest(".surface-composer-card, [data-testid='agent-input-box']") : null);
    return cardEl && typeof cardEl.getBoundingClientRect === "function" ? cardEl.getBoundingClientRect() : null;
  }

  function alignContextPopover() {
    var els = state.els;
    if (!els || !els.ctxSeg || !els.ctxPop) {
      return;
    }
    var ctxSeg = els.ctxSeg;
    var ctxPop = els.ctxPop;
    try {
      var anchorRect = resolveComposerTopAnchor(ctxSeg);
      var hud = state.hudEl;
      var fixedFallback = Boolean(hud && (hud.classList.contains("is-minimal") || hud.classList.contains("is-hud-clipped") || hud.classList.contains("is-native-ctx")));
      if (fixedFallback && anchorRect && anchorRect.height > 0) {
        var vw = window.innerWidth || document.documentElement.clientWidth || 800;
        var vh = window.innerHeight || document.documentElement.clientHeight || 700;
        var width = Math.min(336, Math.max(240, Math.floor(anchorRect.width || (vw - 20))), vw - 16);
        var left = Math.max(8, Math.min(Math.round(anchorRect.left + (anchorRect.width - width) / 2), vw - width - 8));
        var bottom = Math.max(8, Math.round(vh - anchorRect.top + 7));
        ctxPop.classList.add("is-fixed-anchor");
        ctxPop.style.setProperty("--hud-ctx-fixed-left", left + "px");
        ctxPop.style.setProperty("--hud-ctx-fixed-bottom", bottom + "px");
        ctxPop.style.setProperty("--hud-ctx-fixed-w", width + "px");
        return;
      }
      ctxPop.classList.remove("is-fixed-anchor");
      adjustPopoverAlign(ctxSeg, ctxPop, 340);
      var trigRect = typeof ctxSeg.getBoundingClientRect === "function" ? ctxSeg.getBoundingClientRect() : null;
      if (anchorRect && anchorRect.height > 0 && trigRect && trigRect.height > 0 && trigRect.top > anchorRect.top) {
        var desiredLift = Math.max(10, Math.round(trigRect.top - anchorRect.top + 7));
        var popH = typeof ctxPop.offsetHeight === "number" && ctxPop.offsetHeight > 40 ? ctxPop.offsetHeight : 300;
        var maxLift = Math.max(10, Math.floor(trigRect.top - popH - 8));
        var lift = trigRect.top - popH - 8 >= 0 ? Math.min(desiredLift, maxLift) : desiredLift;
        ctxPop.style.setProperty("--hud-ctx-lift", lift + "px");
      } else {
        ctxPop.style.removeProperty("--hud-ctx-lift");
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
