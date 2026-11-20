  function pickVisibleMatch(nodeList) {
    if (!nodeList || nodeList.length === 0) {
      return null;
    }
    for (var i = 0; i < nodeList.length; i++) {
      var node = nodeList[i];
      try {
        var rect = node.getBoundingClientRect();
        if (rect && rect.width > 0 && rect.height > 0) {
          return node;
        }
      } catch (_) {
        // 忽略测量异常
      }
    }
    return nodeList[0];
  }

  function findComposerFooter() {
    var selectors = [
      ".surface-composer-card .agy-composer-footer",
      ".agy-composer-footer",
      '[data-testid="agent-input-box"] [class~="@container/input-footer"]',
      '[class~="@container/input-footer"]'
    ];
    for (var i = 0; i < selectors.length; i++) {
      try {
        var matched = pickVisibleMatch(document.querySelectorAll(selectors[i]));
        if (matched) {
          return matched;
        }
      } catch (_) {
        // 忽略个别宿主不支持的 CSS 选择器语法
      }
    }
    return null;
  }

  function directChildOf(parent, descendant) {
    var cur = descendant;
    while (cur && cur.parentElement && cur.parentElement !== parent) {
      cur = cur.parentElement;
    }
    return cur && cur.parentElement === parent ? cur : null;
  }

  var HUD_FIT_CLASSES = [
    "is-trim-avg-1",
    "is-trim-avg-2",
    "is-hide-avg",
    "is-narrow",
    "is-compact",
    "is-minimal",
    "is-hide-fold",
    "is-hud-clipped"
  ];
  var HUD_HOST_SAFE_MARGIN = 12;
  var HUD_FIT_HYSTERESIS = 16;

  function parsePx(val) {
    var n = parseFloat(val);
    return Number.isFinite(n) ? n : 0;
  }

  function readBoxWidth(el) {
    if (!el) {
      return 0;
    }
    try {
      var rect = el.getBoundingClientRect();
      if (rect && Number.isFinite(rect.width) && rect.width > 0) {
        return rect.width;
      }
    } catch (_) {
      // 忽略测量异常
    }
    return Number.isFinite(el.clientWidth) ? el.clientWidth : 0;
  }

  function isElementOutOfFlowOrHidden(el) {
    if (!el || (el.nodeType !== undefined && el.nodeType !== 1)) {
      return true;
    }
    if (el.classList && (el.classList.contains("is-hidden") || el.classList.contains("hidden"))) {
      return true;
    }
    try {
      if (typeof window.getComputedStyle === "function") {
        var cs = window.getComputedStyle(el);
        if (cs && (cs.display === "none" || cs.position === "absolute" || cs.position === "fixed")) {
          return true;
        }
      }
    } catch (_) {
      // 忽略样式读取异常
    }
    return false;
  }

  // 计算宿主元素未被压缩时的自然宽度，避免 min-w-0 + overflow:hidden 截断后误判所需宽度
  function measureIntrinsicNodeWidth(el, depth) {
    if (!el || isElementOutOfFlowOrHidden(el)) {
      return 0;
    }
    var w = readBoxWidth(el);
    var extraOverflow = 0;
    if (depth < 12) {
      try {
        var cs = typeof window.getComputedStyle === "function" ? window.getComputedStyle(el) : null;
        var cw = Number.isFinite(el.clientWidth) ? el.clientWidth : 0;
        var sw = Number.isFinite(el.scrollWidth) ? el.scrollWidth : 0;
        var isClipped = Boolean(cs && (cs.overflowX === "hidden" || cs.overflow === "hidden" || cs.overflowX === "clip" || cs.overflow === "clip"));
        if (isClipped && sw > cw + 1) {
          extraOverflow = sw - cw;
        } else if (el.children && el.children.length > 0) {
          for (var i = 0; i < el.children.length; i++) {
            var ch = el.children[i];
            if (isElementOutOfFlowOrHidden(ch)) {
              continue;
            }
            var childIntrinsic = measureIntrinsicNodeWidth(ch, depth + 1);
            var childActual = readBoxWidth(ch);
            if (childIntrinsic > childActual + 0.5) {
              extraOverflow += (childIntrinsic - childActual);
            }
          }
        }
      } catch (_) {
        // 忽略测量异常
      }
    }
    return Math.ceil(w + extraOverflow);
  }

  function isGrowingFlexNode(el) {
    if (!el) {
      return false;
    }
    if (el.classList && el.classList.contains("flex-1")) {
      return true;
    }
    try {
      if (typeof window.getComputedStyle === "function") {
        var cs = window.getComputedStyle(el);
        if (cs && parsePx(cs.flexGrow) > 0) {
          return true;
        }
      }
    } catch (_) {
      // 忽略样式读取异常
    }
    return false;
  }

  function measureHostReservedWidth(container, hud) {
    if (!container || !container.children || container.children.length === 0) {
      return 0;
    }
    var padX = 0;
    var gap = 0;
    try {
      if (typeof window.getComputedStyle !== "function") {
        return 0;
      }
      var ccs = window.getComputedStyle(container);
      if (!ccs || typeof ccs.display !== "string" || ccs.display.indexOf("flex") === -1) {
        return 0;
      }
      padX = parsePx(ccs.paddingLeft) + parsePx(ccs.paddingRight);
      gap = parsePx(ccs.columnGap || ccs.gap);
    } catch (_) {
      return 0;
    }

    var siblingsWidth = 0;
    var visibleSiblingCount = 0;
    for (var i = 0; i < container.children.length; i++) {
      var sib = container.children[i];
      if (!sib || sib === hud || isElementOutOfFlowOrHidden(sib)) {
        continue;
      }
      var sibW = 0;
      if (isGrowingFlexNode(sib) && sib.children && sib.children.length > 0) {
        var subPadX = 0;
        var subGap = 0;
        try {
          if (typeof window.getComputedStyle === "function") {
            var scs = window.getComputedStyle(sib);
            if (scs) {
              subPadX = parsePx(scs.paddingLeft) + parsePx(scs.paddingRight);
              subGap = parsePx(scs.columnGap || scs.gap);
            }
          }
        } catch (_) {
          // 忽略子容器样式读取异常
        }
        var subVis = 0;
        for (var j = 0; j < sib.children.length; j++) {
          var sub = sib.children[j];
          if (isElementOutOfFlowOrHidden(sub)) {
            continue;
          }
          var sw = measureIntrinsicNodeWidth(sub, 0);
          if (sw > 0) {
            sibW += sw;
            subVis += 1;
          }
        }
        if (subVis > 1) {
          sibW += subGap * (subVis - 1);
        }
        if (sibW > 0) {
          sibW += subPadX;
        } else {
          sibW = measureIntrinsicNodeWidth(sib, 0);
        }
      } else {
        sibW = measureIntrinsicNodeWidth(sib, 0);
      }
      if (sibW > 0) {
        siblingsWidth += sibW;
        visibleSiblingCount += 1;
      }
    }
    if (siblingsWidth <= 0) {
      return 0;
    }
    return Math.ceil(siblingsWidth + padX + gap * visibleSiblingCount + HUD_HOST_SAFE_MARGIN);
  }

  function measureHudInlineWidth(hud) {
    if (!hud || isElementOutOfFlowOrHidden(hud)) {
      return 0;
    }
    var padX = 4;
    var gap = 2;
    try {
      if (typeof window.getComputedStyle === "function") {
        var cs = window.getComputedStyle(hud);
        if (cs) {
          padX = parsePx(cs.paddingLeft) + parsePx(cs.paddingRight);
          gap = parsePx(cs.columnGap || cs.gap);
        }
      }
    } catch (_) {
      // 使用默认内边距与间距
    }
    var total = 0;
    var visibleCount = 0;
    var children = hud.children || [];
    for (var i = 0; i < children.length; i++) {
      var ch = children[i];
      if (!ch || (ch.classList && ch.classList.contains("agy-studio-hud-toast")) || isElementOutOfFlowOrHidden(ch)) {
        continue;
      }
      var cw = readBoxWidth(ch);
      if (cw <= 0) {
        continue;
      }
      var ml = 0;
      var mr = 0;
      try {
        if (typeof window.getComputedStyle === "function") {
          var ccs = window.getComputedStyle(ch);
          if (ccs) {
            ml = parsePx(ccs.marginLeft);
            mr = parsePx(ccs.marginRight);
          }
        }
      } catch (_) {
        // 忽略边距读取异常
      }
      total += cw + ml + mr;
      visibleCount += 1;
    }
    if (visibleCount > 1) {
      total += gap * (visibleCount - 1);
    }
    return visibleCount > 0 ? Math.ceil(total + padX) : 0;
  }

  function applyHudFitClasses(hud, activeClasses) {
    if (!hud || !hud.classList) {
      return;
    }
    for (var i = 0; i < HUD_FIT_CLASSES.length; i++) {
      var cls = HUD_FIT_CLASSES[i];
      setClassFlag(hud, cls, activeClasses.indexOf(cls) !== -1);
    }
  }

  function buildHudFitTiers(hud) {
    var els = state.els || {};
    var hasAvg = Boolean(els.sessionAvg && !els.sessionAvg.classList.contains("is-hidden"));
    var items = els.sessionAvgItems || [];
    var avg0 = Boolean(hasAvg && items[0] && items[0].wrap && !items[0].wrap.classList.contains("is-hidden"));
    var avg1 = Boolean(hasAvg && items[1] && items[1].wrap && !items[1].wrap.classList.contains("is-hidden"));
    var avg2 = Boolean(hasAvg && items[2] && items[2].wrap && !items[2].wrap.classList.contains("is-hidden"));
    var hasCtx = Boolean(els.ctxSeg && !els.ctxSeg.classList.contains("is-hidden"));
    var hasCap = Boolean(hasCtx && els.capLabel && !els.capLabel.classList.contains("is-hidden"));
    var hasOpt = Boolean(els.optBtn && !els.optBtn.classList.contains("is-hidden"));
    var hasFold = Boolean(els.foldBtn && !hud.classList.contains("is-empty"));

    var tiers = [{ idx: 0, classes: [] }];
    if (hasAvg && avg2 && (avg0 || avg1)) {
      tiers.push({ idx: 1, classes: ["is-trim-avg-1"] });
    }
    if (hasAvg && avg0 && (avg1 || avg2)) {
      tiers.push({ idx: 2, classes: ["is-trim-avg-2"] });
    }
    if (hasAvg) {
      tiers.push({ idx: 3, classes: ["is-hide-avg"] });
    }
    if (hasCap) {
      tiers.push({ idx: 4, classes: ["is-hide-avg", "is-narrow"] });
    }
    if (hasCtx) {
      tiers.push({ idx: 5, classes: ["is-hide-avg", "is-narrow", "is-compact"] });
      tiers.push({ idx: 6, classes: ["is-hide-avg", "is-narrow", "is-compact", "is-minimal"] });
    }
    if (hasOpt && hasFold) {
      tiers.push({ idx: 7, classes: ["is-hide-avg", "is-narrow", "is-compact", "is-minimal", "is-hide-fold"] });
    }
    tiers.push({ idx: 8, classes: ["is-hide-avg", "is-narrow", "is-compact", "is-minimal", "is-hud-clipped"] });
    return tiers;
  }

  function buildHostLayoutSignature(container, hud) {
    var modelLabel = detectModelTriggerLabel(container);
    var permLabel = "";
    try {
      var permBtn = container && typeof container.querySelector === "function"
        ? container.querySelector('button[data-testid="permissions-selector-trigger"]')
        : null;
      if (permBtn && typeof permBtn.textContent === "string") {
        permLabel = permBtn.textContent.trim().slice(0, 40);
      }
    } catch (_) {
      // 忽略权限按钮文本读取异常
    }
    var sibCount = 0;
    if (container && container.children) {
      for (var i = 0; i < container.children.length; i++) {
        var sib = container.children[i];
        if (sib && sib !== hud && !isElementOutOfFlowOrHidden(sib)) {
          sibCount += 1;
        }
      }
    }
    return modelLabel + "|" + permLabel + "|" + sibCount;
  }

  function hasClippedDescendant(el, depth) {
    if (!el || depth > 10 || isElementOutOfFlowOrHidden(el)) {
      return false;
    }
    try {
      var cs = typeof window.getComputedStyle === "function" ? window.getComputedStyle(el) : null;
      var cw = Number.isFinite(el.clientWidth) ? el.clientWidth : 0;
      var sw = Number.isFinite(el.scrollWidth) ? el.scrollWidth : 0;
      if (cs && (cs.overflowX === "hidden" || cs.overflow === "hidden" || cs.overflowX === "clip" || cs.overflow === "clip") && sw > cw + 1) {
        return true;
      }
      if (el.children) {
        for (var i = 0; i < el.children.length; i++) {
          if (hasClippedDescendant(el.children[i], depth + 1)) {
            return true;
          }
        }
      }
    } catch (_) {
      // 忽略探测异常
    }
    return false;
  }

  function isAnyHostSiblingSqueezed(container, hud) {
    if (!container || !container.children) {
      return false;
    }
    for (var i = 0; i < container.children.length; i++) {
      var sib = container.children[i];
      if (!sib || sib === hud || isElementOutOfFlowOrHidden(sib)) {
        continue;
      }
      if (hasClippedDescendant(sib, 0)) {
        return true;
      }
    }
    return false;
  }

  function resolveHostReservedWidth(container, hud, forceRemeasure) {
    var sig = buildHostLayoutSignature(container, hud);
    if (!forceRemeasure && state.hostReservedWidth > 0 && state.hostReservedSig === sig) {
      return state.hostReservedWidth;
    }
    var measured = measureHostReservedWidth(container, hud);
    if (measured > 0 && isAnyHostSiblingSqueezed(container, hud)) {
      // 仅在首次发现宿主已被挤窄时同步测量一次未挤压自然宽度并缓存，拖拽期间绝不反复切换 display:none
      var prevInlineDisplay = (hud.style && hud.style.display) ? hud.style.display : "";
      if (hud.style) {
        hud.style.display = "none";
      }
      var relaxed = measureHostReservedWidth(container, hud);
      if (hud.style) {
        hud.style.display = prevInlineDisplay;
      }
      if (relaxed > measured) {
        measured = relaxed;
      }
    }
    if (measured > 0) {
      state.hostReservedWidth = measured;
      state.hostReservedSig = sig;
    }
    return measured;
  }

  function ensureHudPieceWidths() {
    if (!state.hudPieceWidths) {
      state.hudPieceWidths = {
        avgFull: 0,
        avgTrim1: 0,
        avgTrim2: 0,
        ctxFull: 0,
        ctxNarrow: 0,
        ctxCompact: 0,
        sep: 9,
        opt: 24,
        fold: 34
      };
    }
    return state.hudPieceWidths;
  }

  function readReasonableChildWidth(el, maxW) {
    if (!el || isElementOutOfFlowOrHidden(el)) {
      return 0;
    }
    var w = readBoxWidth(el);
    return (w > 0 && w < maxW) ? Math.ceil(w) : 0;
  }

  function recordVisibleHudPieceWidths(hud, containerW) {
    var pw = ensureHudPieceWidths();
    var els = state.els || {};
    var bound = containerW > 0 ? containerW : 2000;

    if (els.sessionAvg && !hud.classList.contains("is-hide-avg") && !hud.classList.contains("is-narrow") && !hud.classList.contains("is-hud-clipped")) {
      var avgW = readReasonableChildWidth(els.sessionAvg, bound);
      if (avgW > 0) {
        if (hud.classList.contains("is-trim-avg-2")) {
          pw.avgTrim2 = avgW;
        } else if (hud.classList.contains("is-trim-avg-1")) {
          pw.avgTrim1 = avgW;
        } else {
          pw.avgFull = avgW;
          var items = els.sessionAvgItems || [];
          var w0 = items[0] ? readReasonableChildWidth(items[0].wrap, avgW) : 0;
          var w1 = items[1] ? readReasonableChildWidth(items[1].wrap, avgW) : 0;
          if (w0 > 0) {
            pw.avgTrim2 = w0 + 9;
            if (w1 > 0) {
              pw.avgTrim1 = w0 + w1 + 17;
            }
          }
        }
      }
    }

    if (els.ctxSeg && !hud.classList.contains("is-minimal") && !hud.classList.contains("is-hud-clipped")) {
      var ctxW = readReasonableChildWidth(els.ctxSeg, bound);
      if (ctxW > 0) {
        if (hud.classList.contains("is-compact")) {
          pw.ctxCompact = ctxW;
        } else if (hud.classList.contains("is-narrow")) {
          pw.ctxNarrow = ctxW;
        } else {
          pw.ctxFull = ctxW;
          var capW = els.capLabel ? readReasonableChildWidth(els.capLabel, ctxW) : 0;
          var capSepW = els.capSep ? readReasonableChildWidth(els.capSep, ctxW) : 0;
          if (capW > 0 && ctxW - capW - capSepW - 7 >= 36) {
            pw.ctxNarrow = Math.ceil(ctxW - capW - capSepW - 7);
          }
          var pctW = els.pctLabel ? readReasonableChildWidth(els.pctLabel, ctxW) : 0;
          if (pctW > 0 && pw.ctxNarrow > 0 && pw.ctxNarrow - pctW - 4 >= 20) {
            pw.ctxCompact = Math.ceil(pw.ctxNarrow - pctW - 4);
          }
        }
      }
    }

    if (els.optBtn && !hud.classList.contains("is-hud-clipped")) {
      var optW = readReasonableChildWidth(els.optBtn, bound);
      if (optW > 0) {
        pw.opt = optW;
      }
    }
    if (els.foldBtn && !hud.classList.contains("is-hide-fold") && !hud.classList.contains("is-hud-clipped")) {
      var foldW = readReasonableChildWidth(els.foldBtn, bound);
      if (foldW > 0) {
        pw.fold = foldW;
      }
    }
    return pw;
  }

  function estimateHudWidthForTier(tierIdx, hud, pw) {
    if (tierIdx === 8) {
      return 0;
    }
    var els = state.els || {};
    var hasAvg = Boolean(els.sessionAvg && !els.sessionAvg.classList.contains("is-hidden"));
    var hasCtx = Boolean(els.ctxSeg && !els.ctxSeg.classList.contains("is-hidden"));
    var hasOpt = Boolean(els.optBtn && !els.optBtn.classList.contains("is-hidden"));
    var hasFold = Boolean(els.foldBtn && !hud.classList.contains("is-empty"));
    var isCompact = tierIdx >= 5;
    var padX = isCompact ? 0 : 4;
    var gap = isCompact ? 1 : 2;
    var parts = 0;
    var total = 0;

    if (hasAvg && tierIdx < 3) {
      var avgFull = pw.avgFull || 204;
      var avgW = avgFull;
      if (tierIdx === 1) {
        avgW = pw.avgTrim1 || Math.round(avgFull * 0.7);
      } else if (tierIdx === 2) {
        avgW = pw.avgTrim2 || Math.round(avgFull * 0.38);
      }
      total += avgW;
      parts += 1;
    }

    if (hasCtx && tierIdx < 6) {
      var ctxFull = pw.ctxFull || 121;
      var ctxW = ctxFull;
      if (tierIdx === 4) {
        ctxW = pw.ctxNarrow || Math.min(ctxFull, 56);
      } else if (tierIdx === 5) {
        ctxW = pw.ctxCompact || 24;
      }
      total += ctxW;
      parts += 1;
      // ctxSeg 后紧跟 hudSep
      total += isCompact ? 5 : (pw.sep || 9);
      parts += 1;
    }

    if (hasOpt) {
      total += isCompact ? Math.min(pw.opt || 24, 22) : (pw.opt || 24);
      parts += 1;
    }

    if (hasFold && tierIdx !== 7) {
      total += pw.fold || 34;
      parts += 1;
    }

    if (parts === 0) {
      return 0;
    }
    return Math.ceil(total + padX + gap * (parts - 1));
  }

  function updateCompactMode(footer, forceRemeasure) {
    if (!footer) {
      return;
    }
    var w = readBoxWidth(footer);
    state.lastCompactFooterW = w;
    var topCurMedium = Boolean(state.topEl && state.topEl.classList && state.topEl.classList.contains("is-medium"));
    var topCurNarrow = Boolean(state.topEl && state.topEl.classList && state.topEl.classList.contains("is-narrow"));
    var topCurCompact = Boolean(state.topEl && state.topEl.classList && state.topEl.classList.contains("is-compact"));
    var topMedium = w > 0 && (topCurMedium ? w < MEDIUM_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < MEDIUM_BREAKPOINT);
    var topNarrow = w > 0 && (topCurNarrow ? w < NARROW_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < NARROW_BREAKPOINT);
    var topCompact = w > 0 && (topCurCompact ? w < COMPACT_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < COMPACT_BREAKPOINT);
    if (state.topEl) {
      setClassFlag(state.topEl, "is-medium", topMedium);
      setClassFlag(state.topEl, "is-narrow", topNarrow);
      setClassFlag(state.topEl, "is-compact", topCompact);
    }

    var hud = state.hudEl;
    if (!hud || !hud.classList) {
      return;
    }
    var container = (hud.parentElement && readBoxWidth(hud.parentElement) > 0) ? hud.parentElement : footer;
    var containerW = readBoxWidth(container);
    var hostReserved = containerW > 0 ? resolveHostReservedWidth(container, hud, Boolean(forceRemeasure)) : 0;

    if (hostReserved <= 0) {
      // 无真实子元素盒模型宽度（如无头单测环境）时沿用底栏宽度断点
      var curNarrow = hud.classList.contains("is-narrow");
      var curCompact = hud.classList.contains("is-compact");
      var isNarrow = w > 0 && (curNarrow ? w < NARROW_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < NARROW_BREAKPOINT);
      var isCompact = w > 0 && (curCompact ? w < COMPACT_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < COMPACT_BREAKPOINT);
      var fallbackClasses = [];
      if (isNarrow) fallbackClasses.push("is-narrow");
      if (isCompact) fallbackClasses.push("is-compact");
      applyHudFitClasses(hud, fallbackClasses);
      if (hud.style && hud.style.maxWidth) {
        hud.style.maxWidth = "";
      }
      state.hudFitTier = isCompact ? 5 : (isNarrow ? 4 : 0);
      state.hudFitInitialized = true;
      return;
    }

    var pw = recordVisibleHudPieceWidths(hud, containerW);
    var hudBudget = Math.max(0, Math.floor(containerW - hostReserved));
    var prevTier = state.hudFitInitialized ? (state.hudFitTier || 0) : 0;
    var tiers = buildHudFitTiers(hud);

    // 1. 纯数学预算选档（拖拽调整宽度期间零 classList 试探、零 display:none 切换、零布局抖动）
    var chosenPos = tiers.length - 1;
    for (var i = 0; i < tiers.length; i++) {
      var tier = tiers[i];
      if (tier.idx === 8) {
        chosenPos = i;
        break;
      }
      var estW = estimateHudWidthForTier(tier.idx, hud, pw);
      if (estW <= 0) {
        chosenPos = i;
        break;
      }
      var limit = (state.hudFitInitialized && tier.idx < prevTier)
        ? Math.max(0, hudBudget - HUD_FIT_HYSTERESIS)
        : hudBudget;
      if (estW <= limit) {
        chosenPos = i;
        break;
      }
    }

    var chosen = tiers[chosenPos];
    var tierChanged = !state.hudFitInitialized || chosen.idx !== prevTier;
    if (tierChanged) {
      applyHudFitClasses(hud, chosen.classes);
      // 仅在档位真实切换时读取一次实测宽度完成自校准，若略超预算则顺延一档，避免拖拽来回跳变
      while (chosen.idx < 8 && chosenPos + 1 < tiers.length) {
        recordVisibleHudPieceWidths(hud, containerW);
        var actualW = measureHudInlineWidth(hud);
        if (actualW <= 0 || actualW <= hudBudget) {
          break;
        }
        chosenPos += 1;
        chosen = tiers[chosenPos];
        applyHudFitClasses(hud, chosen.classes);
      }
    }

    state.hudFitTier = chosen.idx;
    state.hudFitInitialized = true;
    if (hud.style) {
      var nextMaxW = chosen.idx < 8 ? (hudBudget + "px") : "";
      if (hud.style.maxWidth !== nextMaxW) {
        hud.style.maxWidth = nextMaxW;
      }
    }
  }

  function observeFooterResize(footer) {
    if (state.observedFooter !== footer || !state.themeInput || !state.themeInput.isConnected) {
      observeComposerTheme(footer);
    }
    if (state.observedFooter === footer) {
      updateCompactMode(footer);
      return;
    }
    if (state.resizeObserver) {
      state.resizeObserver.disconnect();
      state.resizeObserver = null;
    }
    state.observedFooter = footer;
    state.hostReservedWidth = 0;
    state.hostReservedSig = "";
    state.hudFitInitialized = false;
    state.hudPieceWidths = null;
    updateCompactMode(footer);
    if (typeof ResizeObserver === "function" && footer) {
      state.resizeObserver = new ResizeObserver(function () {
        if (state.unmounted) {
          return;
        }
        var curW = readBoxWidth(footer);
        if (curW > 0 && curW === state.lastCompactFooterW && state.hudFitInitialized) {
          return;
        }
        updateCompactMode(footer);
      });
      state.resizeObserver.observe(footer);
    }
  }

  function insertHUDIntoFooter(footer, hud) {
    var modelBtn = footer.querySelector('button[data-testid="model-selector-trigger"]');
    var permBtn = footer.querySelector('button[data-testid="permissions-selector-trigger"]');
    var leftGroup = modelBtn ? directChildOf(footer, modelBtn) : null;
    var rightGroup = permBtn ? directChildOf(footer, permBtn) : null;

    if (leftGroup && rightGroup && leftGroup !== rightGroup) {
      footer.insertBefore(hud, rightGroup);
      return;
    }
    if (leftGroup && rightGroup && leftGroup === rightGroup) {
      var permItem = directChildOf(leftGroup, permBtn);
      if (permItem) {
        leftGroup.insertBefore(hud, permItem);
        return;
      }
    }
    if (leftGroup) {
      footer.insertBefore(hud, leftGroup.nextSibling);
      return;
    }
    if (rightGroup) {
      footer.insertBefore(hud, rightGroup);
      return;
    }
    footer.appendChild(hud);
  }

  function removeAllByAttr(attr) {
    var staleList = document.querySelectorAll("[" + attr + '="1"]');
    for (var i = 0; i < staleList.length; i++) {
      if (staleList[i].parentNode) {
        staleList[i].parentNode.removeChild(staleList[i]);
      }
    }
  }

  function findTopAnchor(footer) {
    var card = findComposerCard(footer);
    if (card && card.parentNode) {
      return card;
    }
    return footer && footer.parentNode ? footer : null;
  }

  function insertTopBarAboveComposer(anchor, topBar) {
    if (!anchor || !anchor.parentNode) {
      return false;
    }
    anchor.parentNode.insertBefore(topBar, anchor);
    return true;
  }

  function mountIfNeeded() {
    if (state.unmounted) {
      return;
    }
    ensureStyles();

    var footer = findComposerFooter();
    if (!footer) {
      return;
    }

    var existingHud = footer.querySelector("[" + HUD_ATTR + '="1"]');
    var topAnchor = findTopAnchor(footer);
    var topParent = topAnchor && topAnchor.parentNode ? topAnchor.parentNode : null;

    var hasValidHud = Boolean(existingHud && state.hudEl === existingHud);
    var hasValidTop = Boolean(
      !topParent ||
      (state.topEl && state.topEl.isConnected && state.topEl.parentNode === topParent)
    );

    if (hasValidHud && hasValidTop) {
      applyCollapseState(state.topCollapsed);
      observeFooterResize(footer);
      syncTheme(footer);
      syncOptimizeButtonVisibility(footer);
      checkConversationSwitch();
      return;
    }

    if (!hasValidHud) {
      removeAllByAttr(HUD_ATTR);
      var hud = buildHUD();
      insertHUDIntoFooter(footer, hud);
    }

    if (!hasValidTop) {
      removeAllByAttr(HUD_TOP_ATTR);
      var topBar = buildTopBar();
      insertTopBarAboveComposer(topAnchor, topBar);
    }

    applyCollapseState(state.topCollapsed);
    observeFooterResize(footer);
    syncTheme(footer);
    var activeConv = detectConversationId(footer);
    state.lastHref = window.location.href;
    state.lastConversationId = activeConv;
    state.lastDomCtxWin = detectDOMContextWindow(footer);
    state.lastModelText = detectModelTriggerLabel(footer);
    syncOptimizeBtnForCurrentConv(footer);
    var cachedConv = state.metrics ? sanitizeConvId(pick(state.metrics, "conversation_id", "conversationId") || "") : "";
    if (state.metrics && activeConv && cachedConv === activeConv) {
      renderMetrics(state.metrics);
    } else {
      resetHUDToEmpty(activeConv);
    }
    requestMetrics(true);
  }

  function detectModelTriggerLabel(footer) {
    try {
      var scope = footer || findComposerFooter() || document;
      var btn = scope.querySelector('button[data-testid="model-selector-trigger"]');
      if (!btn && scope !== document) {
        var card = findComposerCard(scope);
        if (card) {
          btn = card.querySelector('button[data-testid="model-selector-trigger"]');
        }
      }
      if (btn && typeof btn.textContent === "string") {
        return btn.textContent.trim().slice(0, 80);
      }
    } catch (_) {
      // 忽略模型标题读取异常
    }
    return "";
  }

  function isActivelyStreamingGateway() {
    return Boolean(
      state.metrics &&
      state.metrics.performance &&
      state.metrics.performance.status === "streaming"
    );
  }

  function scheduleLivePulse(delayMs) {
    if (state.unmounted || state.livePulseTimer) {
      return;
    }
    state.livePulseTimer = setTimeout(function () {
      state.livePulseTimer = null;
      if (!state.unmounted && !document.hidden && detectConversationId() !== "") {
        requestMetrics(true);
      }
    }, delayMs || 280);
  }

  function hasExternalMutation(mutations, inputEl) {
    if (!mutations || mutations.length === 0) {
      return false;
    }
    for (var i = 0; i < mutations.length; i++) {
      var target = mutations[i] && mutations[i].target;
      if (!target) {
        continue;
      }
      if (state.hudEl && state.hudEl.contains(target)) {
        continue;
      }
      if (state.topEl && state.topEl.contains(target)) {
        continue;
      }
      if (inputEl && (target === inputEl || inputEl.contains(target))) {
        continue;
      }
      return true;
    }
    return false;
  }

  function checkConversationSwitch() {
    var footer = findComposerFooter();
    if (footer && state.observedFooter && footer !== state.observedFooter) {
      scheduleMount();
      return;
    }
    var href = window.location.href;
    var conv = detectConversationId(footer);
    var domWin = detectDOMContextWindow(footer);
    var modelLabel = detectModelTriggerLabel(footer);
    if (href !== state.lastHref || conv !== state.lastConversationId) {
      state.lastHref = href;
      state.lastConversationId = conv;
      state.lastDomCtxWin = domWin;
      state.lastModelText = modelLabel;
      state.metricsGen += 1;
      resetHUDToEmpty(conv);
      requestMetrics(true);
      return;
    }
    if (domWin !== state.lastDomCtxWin || modelLabel !== state.lastModelText) {
      var modelChanged = modelLabel !== state.lastModelText;
      state.lastDomCtxWin = domWin;
      state.lastModelText = modelLabel;
      if (modelChanged) {
        updateCompactMode(footer, true);
      }
      if (conv) {
        requestMetrics(true);
      }
    }
    var curHostRunning = detectHostComposerRunning(footer);
    if (curHostRunning !== state.lastHostRunning) {
      state.lastHostRunning = curHostRunning;
      if (state.metrics) {
        scheduleRenderMetrics(state.metrics);
      }
      if (conv && curHostRunning && !isActivelyStreamingGateway()) {
        scheduleLivePulse(160);
      }
    }
  }

  function scheduleMount() {
    if (state.unmounted || state.remountTimer) {
      return;
    }
    state.remountTimer = setTimeout(function () {
      state.remountTimer = null;
      mountIfNeeded();
    }, REMOUNT_DEBOUNCE_MS);
  }

  function onLocationChanged() {
    checkConversationSwitch();
    scheduleMount();
  }

  function onWindowResize() {
    if (!state.observedFooter) {
      return;
    }
    if (state.resizeObserver && readBoxWidth(state.observedFooter) === state.lastCompactFooterW && state.hudFitInitialized) {
      return;
    }
    updateCompactMode(state.observedFooter);
  }

  function onHostWakeRefresh() {
    if (state.unmounted || (typeof document !== "undefined" && document.hidden)) {
      return;
    }
    state.lastUserActiveAt = Date.now();
    checkConversationSwitch();
    if (detectConversationId() !== "") {
      requestMetrics(true);
    }
  }

  function findClickableButton(node) {
    var cur = node;
    while (cur && cur.tagName) {
      if (cur.tagName === "BUTTON" || (typeof cur.getAttribute === "function" && cur.getAttribute("role") === "button")) {
        return cur;
      }
      cur = cur.parentElement;
    }
    return null;
  }

  function scheduleSendRefresh() {
    state.lastUserActiveAt = Date.now();
    if (state.sendTimer) {
      clearTimeout(state.sendTimer);
    }
    state.sendTimer = setTimeout(function () {
      state.sendTimer = null;
      syncOptimizeButtonVisibility(state.observedFooter);
      if (!state.unmounted && !document.hidden && !isActivelyStreamingGateway() && detectConversationId() !== "") {
        requestMetrics(true);
      }
    }, 180);
  }

  function isTargetInsideHudPopover(target) {
    var els = state.els;
    if (!els || !target) {
      return false;
    }
    var containers = [els.perfPop, els.subagentPop, els.topTrigger, els.metricsRow, els.ctxSeg, els.subagentTrigger];
    for (var i = 0; i < containers.length; i += 1) {
      var node = containers[i];
      if (node && typeof node.contains === "function" && node.contains(target)) {
        return true;
      }
    }
    return false;
  }

  function onComposerKeyDown(ev) {
    if (state.unmounted || !ev) {
      return;
    }
    if (ev.key === "Escape") {
      closeAllHudPopovers();
      return;
    }
    if (ev.key !== "Enter" || ev.shiftKey || ev.altKey || ev.ctrlKey || ev.metaKey || ev.isComposing) {
      return;
    }
    var inputEl = findComposerInput();
    if (!inputEl || !ev.target || (ev.target !== inputEl && !inputEl.contains(ev.target))) {
      return;
    }
    scheduleSendRefresh();
  }

  function onComposerPointerClick(ev) {
    if (state.unmounted || !ev || !ev.target) {
      return;
    }
    if (!isTargetInsideHudPopover(ev.target)) {
      closeAllHudPopovers();
    }
    if ((state.hudEl && state.hudEl.contains(ev.target)) || (state.topEl && state.topEl.contains(ev.target))) {
      return;
    }
    var card = findComposerCard(state.observedFooter);
    if (!card || !card.contains(ev.target)) {
      return;
    }
    if (findClickableButton(ev.target)) {
      scheduleSendRefresh();
    }
  }

  function observeComposerTheme(footer) {
    if (!state.themeObserver) {
      return;
    }
    state.themeObserver.disconnect();
    var opts = { attributes: true, attributeFilter: ["class", "style", "data-theme", "data-vscode-theme-id", "data-vscode-theme-kind"] };
    // 仅监听输入区祖先，不监听 HUD 自己，避免样式写入触发反馈循环。
    var node = footer && (findComposerInput(footer) || findComposerCard(footer) || footer);
    state.themeInput = node;
    for (var depth = 0; node && depth < 32; depth++, node = node.parentElement) {
      state.themeObserver.observe(node, opts);
    }
    if (document.documentElement) {
      state.themeObserver.observe(document.documentElement, opts);
    }
    if (document.body) {
      state.themeObserver.observe(document.body, opts);
    }
  }

  function startObserver() {
    if (state.unmounted || state.observer) {
      return;
    }
    var target = document.body || document.documentElement;
    if (!target || typeof MutationObserver !== "function") {
      return;
    }
    state.observer = new MutationObserver(function (mutations) {
      if (state.unmounted) {
        return;
      }
      // 热路径防抖检查：保留 O(1) 节点存活判定，同时捕获无 URL 变化的切换与直连输出变化
      if (state.hudEl && state.hudEl.isConnected && (!state.topEl || state.topEl.isConnected) && state.observedFooter && state.observedFooter.isConnected) {
        if (state.themeInput && !state.themeInput.isConnected) {
          scheduleMount();
          return;
        }
        if (state.optimizeByConv.size > 0 && (window.location.href !== state.lastHref || detectConversationId(state.observedFooter) !== state.lastConversationId)) {
          checkConversationSwitch();
          return;
        }
        syncOptimizeButtonVisibility(state.observedFooter);
        if (window.location.href !== state.lastHref) {
          onLocationChanged();
        } else if (!state.switchTimer) {
          state.switchTimer = setTimeout(function () {
            state.switchTimer = null;
            if (!state.unmounted) {
              checkConversationSwitch();
            }
          }, 50);
        }
        if (state.lastConversationId && !isActivelyStreamingGateway() && hasExternalMutation(mutations, findComposerInput(state.observedFooter))) {
          scheduleLivePulse(280);
        }
        return;
      }
      scheduleMount();
    });
    state.observer.observe(target, { childList: true, subtree: true });

    if (!state.themeObserver && typeof MutationObserver === "function") {
      try {
        state.themeObserver = new MutationObserver(function () {
          if (!state.unmounted) {
            syncTheme();
          }
        });
        observeComposerTheme(state.observedFooter);
      } catch (_) {
        state.themeObserver = null;
      }
    }

    if (!state.eventsBound) {
      state.eventsBound = true;
      window.addEventListener("popstate", onLocationChanged);
      window.addEventListener("hashchange", onLocationChanged);
      window.addEventListener("resize", onWindowResize);
      window.addEventListener("focus", onHostWakeRefresh);
      document.addEventListener("visibilitychange", onHostWakeRefresh);
      document.addEventListener("keydown", onComposerKeyDown, true);
      document.addEventListener("click", onComposerPointerClick, true);
      document.addEventListener("input", onComposerInputEvent, true);
      document.addEventListener("compositionend", onComposerInputEvent, true);
      document.addEventListener("change", onComposerInputEvent, true);
      document.addEventListener("paste", onComposerInputEvent, true);
      document.addEventListener("cut", onComposerInputEvent, true);
    }

    if (!state.pollTimer) {
      state.pollTimer = setInterval(function () {
        if (state.unmounted || (typeof document !== "undefined" && document.hidden)) {
          return;
        }
        checkConversationSwitch();
        state.pollTickCount = (state.pollTickCount + 1) % 3;
        var idleLong = Date.now() - state.lastUserActiveAt > 60000;
        var unfocused = typeof document.hasFocus === "function" && !document.hasFocus();
        if ((idleLong || unfocused) && state.pollTickCount !== 0 && !state.lastHostRunning) {
          return;
        }
        var staleStreaming = isActivelyStreamingGateway() && (Date.now() - (state.lastAppliedAt || 0) > 2200);
        if (detectConversationId() !== "" && (!isActivelyStreamingGateway() || staleStreaming)) {
          requestMetrics(true);
        }
      }, 1200);
    }

    if (!state.historyPatched && window.history) {
      state.historyPatched = true;
      if (typeof window.history.pushState === "function") {
        state.origPushState = window.history.pushState;
        window.history.pushState = function () {
          var ret = state.origPushState.apply(window.history, arguments);
          onLocationChanged();
          return ret;
        };
      }
      if (typeof window.history.replaceState === "function") {
        state.origReplaceState = window.history.replaceState;
        window.history.replaceState = function () {
          var ret = state.origReplaceState.apply(window.history, arguments);
          onLocationChanged();
          return ret;
        };
      }
    }
  }

  window.__studioHudUnmount = function () {
    state.unmounted = true;
    state.metricsGen += 1;
    if (state.optimizeByConv && typeof state.optimizeByConv.forEach === "function") {
      state.optimizeByConv.forEach(function (entry) {
        if (entry) {
          entry.gen += 1;
          entry.optimizing = false;
          entry.activeReqId = "";
          entry.mode = "idle";
          if (entry.resetTimer) {
            clearTimeout(entry.resetTimer);
            entry.resetTimer = null;
          }
        }
      });
      state.optimizeByConv.clear();
    }
    if (state.remountTimer) {
      clearTimeout(state.remountTimer);
      state.remountTimer = null;
    }
    if (state.switchTimer) {
      clearTimeout(state.switchTimer);
      state.switchTimer = null;
    }
    if (state.livePulseTimer) {
      clearTimeout(state.livePulseTimer);
      state.livePulseTimer = null;
    }
    if (state.sendTimer) {
      clearTimeout(state.sendTimer);
      state.sendTimer = null;
    }
    if (state.pollTimer) {
      clearInterval(state.pollTimer);
      state.pollTimer = null;
    }
    if (state.statusTimer) {
      clearTimeout(state.statusTimer);
      state.statusTimer = null;
    }
    if (state.retryBridgeTimer) {
      clearTimeout(state.retryBridgeTimer);
      state.retryBridgeTimer = null;
    }
    if (state.perfPopTimer) {
      clearTimeout(state.perfPopTimer);
      state.perfPopTimer = null;
    }
    stopLiveDurationTimer();
    state.liveTimerAnchor = null;
    state.liveLatencyBase = null;
    if (state.rafId) {
      if (!state.rafFallback && typeof window.cancelAnimationFrame === "function") {
        window.cancelAnimationFrame(state.rafId);
      } else {
        clearTimeout(state.rafId);
      }
      state.rafId = 0;
    }
    state.pendingRenderData = null;
    if (state.observer) {
      state.observer.disconnect();
      state.observer = null;
    }
    if (state.themeObserver) {
      state.themeObserver.disconnect();
      state.themeObserver = null;
    }
    if (state.resizeObserver) {
      state.resizeObserver.disconnect();
      state.resizeObserver = null;
    }
    if (state.eventsBound) {
      state.eventsBound = false;
      window.removeEventListener("popstate", onLocationChanged);
      window.removeEventListener("hashchange", onLocationChanged);
      window.removeEventListener("resize", onWindowResize);
      window.removeEventListener("focus", onHostWakeRefresh);
      document.removeEventListener("visibilitychange", onHostWakeRefresh);
      document.removeEventListener("keydown", onComposerKeyDown, true);
      document.removeEventListener("click", onComposerPointerClick, true);
      document.removeEventListener("input", onComposerInputEvent, true);
      document.removeEventListener("compositionend", onComposerInputEvent, true);
      document.removeEventListener("change", onComposerInputEvent, true);
      document.removeEventListener("paste", onComposerInputEvent, true);
      document.removeEventListener("cut", onComposerInputEvent, true);
    }
    if (state.historyPatched && window.history) {
      state.historyPatched = false;
      if (typeof state.origPushState === "function") {
        window.history.pushState = state.origPushState;
      }
      if (typeof state.origReplaceState === "function") {
        window.history.replaceState = state.origReplaceState;
      }
      state.origPushState = null;
      state.origReplaceState = null;
    }
    state.pending.forEach(function (entry) {
      clearTimeout(entry.timer);
      entry.reject(new Error(tHud("errHudUnmounted")));
    });
    state.pending.clear();

    removeAllByAttr(HUD_ATTR);
    removeAllByAttr(HUD_TOP_ATTR);
    cleanupLegacyMarquee();
    removeStyles();
    state.metrics = null;
    state.i18nBindings = [];
    state.lastSubagentRenderKey = "";
    state.lastHostRunning = false;
    state.hudFitTier = 0;
    state.hudFitInitialized = false;
    state.hostReservedWidth = 0;
    state.hostReservedSig = "";
    state.hudPieceWidths = null;
    state.lastCompactFooterW = 0;

    state.lastConversationId = "";
    state.hudEl = null;
    state.topEl = null;
    state.observedFooter = null;
    state.themeInput = null;
    state.els = null;
  };

  function cleanupLegacyMarquee() {
    removeAllByAttr("data-studio-hud-marquee");
    var stale = document.querySelectorAll('[data-studio-hud-rel="1"], [data-studio-hud-marquee-active="1"]');
    for (var i = 0; i < stale.length; i++) {
      if (typeof stale[i].removeAttribute === "function") {
        stale[i].removeAttribute("data-studio-hud-rel");
        stale[i].removeAttribute("data-studio-hud-marquee-active");
      }
    }
  }

  cleanupLegacyMarquee();
  mountIfNeeded();
  startObserver();
