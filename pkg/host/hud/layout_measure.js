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
    "is-hud-clipped"
  ];
  var HUD_HOST_SAFE_MARGIN = 4;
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

  function hasTrimmedTextContent(el) {
    return Boolean(el && typeof el.textContent === "string" && el.textContent.trim().length > 0);
  }

  function readNodeCssMinWidth(el) {
    try {
      if (typeof window.getComputedStyle === "function") {
        var cs = window.getComputedStyle(el);
        return cs ? Math.ceil(parsePx(cs.minWidth)) : 0;
      }
    } catch (_) {
      // 忽略样式读取异常
    }
    return 0;
  }

  function measureFlexChildContentWidth(el, depth) {
    if (!el || isElementOutOfFlowOrHidden(el)) {
      return 0;
    }
    if (!isGrowingFlexNode(el) || depth >= 6) {
      return measureIntrinsicNodeWidth(el, 0);
    }
    if (!el.children || el.children.length === 0) {
      return hasTrimmedTextContent(el) ? measureIntrinsicNodeWidth(el, 0) : readNodeCssMinWidth(el);
    }
    var subPadX = 0;
    var subGap = 0;
    try {
      if (typeof window.getComputedStyle === "function") {
        var scs = window.getComputedStyle(el);
        if (scs) {
          subPadX = parsePx(scs.paddingLeft) + parsePx(scs.paddingRight);
          subGap = parsePx(scs.columnGap || scs.gap);
        }
      }
    } catch (_) {
      // 忽略子容器样式读取异常
    }
    var childSum = 0;
    var visCount = 0;
    for (var j = 0; j < el.children.length; j++) {
      var sub = el.children[j];
      if (isElementOutOfFlowOrHidden(sub)) {
        continue;
      }
      var sw = isGrowingFlexNode(sub) ? measureFlexChildContentWidth(sub, depth + 1) : measureIntrinsicNodeWidth(sub, 0);
      if (sw > 0) {
        childSum += sw;
        visCount += 1;
      }
    }
    if (childSum > 0) {
      return Math.ceil(childSum + subPadX + (visCount > 1 ? subGap * (visCount - 1) : 0));
    }
    return hasTrimmedTextContent(el) ? measureIntrinsicNodeWidth(el, 0) : readNodeCssMinWidth(el);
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
      var sibW = measureFlexChildContentWidth(sib, 0);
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

  function readUnclippedSessionAvgWidth(sessionAvg) {
    if (!sessionAvg || isElementOutOfFlowOrHidden(sessionAvg)) {
      return 0;
    }
    var boxW = readBoxWidth(sessionAvg);
    var scrollW = Number.isFinite(sessionAvg.scrollWidth) ? Math.ceil(sessionAvg.scrollWidth) : 0;
    var gap = 5;
    try {
      if (typeof window.getComputedStyle === "function") {
        var cs = window.getComputedStyle(sessionAvg);
        if (cs) {
          var g = parsePx(cs.columnGap || cs.gap);
          if (g > 0) {
            gap = g;
          }
        }
      }
    } catch (_) {
      // 使用默认间距
    }
    var items = (state.els && state.els.sessionAvgItems) || [];
    var itemSum = 0;
    var visItems = 0;
    for (var i = 0; i < items.length; i++) {
      var wrap = items[i] && items[i].wrap;
      if (!wrap || isElementOutOfFlowOrHidden(wrap)) {
        continue;
      }
      var iw = readBoxWidth(wrap);
      if (iw > 0) {
        itemSum += iw;
        visItems += 1;
      }
    }
    var unclippedByItems = visItems > 0 ? Math.ceil(itemSum + gap * visItems + 1) : 0;
    return Math.max(boxW, scrollW, unclippedByItems);
  }

  function measureHudInlineWidth(hud) {
    if (!hud || isElementOutOfFlowOrHidden(hud)) {
      return 0;
    }
    var padX = 2;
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
    var sessionAvgEl = state.els && state.els.sessionAvg;
    var total = 0;
    var visibleCount = 0;
    var children = hud.children || [];
    for (var i = 0; i < children.length; i++) {
      var ch = children[i];
      if (!ch || (ch.classList && ch.classList.contains("agy-studio-hud-toast")) || isElementOutOfFlowOrHidden(ch)) {
        continue;
      }
      var cw = (sessionAvgEl && ch === sessionAvgEl) ? readUnclippedSessionAvgWidth(ch) : readBoxWidth(ch);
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

  function hasVisibleNativeContextIndicator(footer) {
    if (!footer || typeof footer.querySelector !== "function") {
      return false;
    }
    try {
      var indicator = footer.querySelector('[data-testid="context-usage-indicator"]');
      if (!indicator || isElementOutOfFlowOrHidden(indicator)) {
        return false;
      }
      if (typeof indicator.getBoundingClientRect === "function") {
        var rect = indicator.getBoundingClientRect();
        if (rect && (rect.width <= 0 || rect.height <= 0)) {
          return false;
        }
      }
      return true;
    } catch (_) {
      return false;
    }
  }

  function applyHudFitClasses(hud, activeClasses) {
    if (!hud || !hud.classList) {
      return;
    }
    for (var i = 0; i < HUD_FIT_CLASSES.length; i++) {
      var cls = HUD_FIT_CLASSES[i];
      setClassFlag(hud, cls, activeClasses.indexOf(cls) !== -1);
    }
    if (state.topEl) {
      var footerCtxHidden = Boolean(
        hud.classList.contains("is-native-ctx") ||
        activeClasses.indexOf("is-minimal") !== -1 ||
        activeClasses.indexOf("is-hud-clipped") !== -1
      );
      setClassFlag(state.topEl, "is-footer-ctx-hidden", footerCtxHidden);
    }
  }

  function buildHudFitTiers(hud) {
    var els = state.els || {};
    var hasAvg = Boolean(els.sessionAvg && !els.sessionAvg.classList.contains("is-hidden"));
    var items = els.sessionAvgItems || [];
    var avg0 = Boolean(hasAvg && items[0] && items[0].wrap && !items[0].wrap.classList.contains("is-hidden"));
    var avg1 = Boolean(hasAvg && items[1] && items[1].wrap && !items[1].wrap.classList.contains("is-hidden"));
    var avg2 = Boolean(hasAvg && items[2] && items[2].wrap && !items[2].wrap.classList.contains("is-hidden"));
    var nativeCtx = Boolean(hud && hud.classList && hud.classList.contains("is-native-ctx"));
    var hasCtx = Boolean(!nativeCtx && els.ctxSeg && !els.ctxSeg.classList.contains("is-hidden"));
    var hasCap = Boolean(hasCtx && els.capLabel && !els.capLabel.classList.contains("is-hidden"));
    var hasOpt = Boolean(els.optBtn && !els.optBtn.classList.contains("is-hidden"));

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
      if (hasOpt) {
        tiers.push({ idx: 6, classes: ["is-hide-avg", "is-narrow", "is-compact", "is-minimal"] });
      }
    }
    tiers.push({ idx: 8, classes: ["is-hide-avg", "is-narrow", "is-compact", "is-minimal", "is-hud-clipped"] });
    return tiers;
  }

  function countVisibleHostControls(node) {
    if (!node || typeof node.querySelectorAll !== "function") {
      return 0;
    }
    var count = 0;
    try {
      var nodes = node.querySelectorAll('button, [role="button"], svg');
      for (var i = 0; i < nodes.length; i++) {
        var n = nodes[i];
        if (!n || isElementOutOfFlowOrHidden(n)) {
          continue;
        }
        if (typeof n.getBoundingClientRect === "function") {
          var r = n.getBoundingClientRect();
          if (r && (r.width <= 0 || r.height <= 0)) {
            continue;
          }
        }
        count += 1;
      }
    } catch (_) {
      // 忽略控件计数异常
    }
    return count;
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
    var ctrlCount = 0;
    if (container && container.children) {
      for (var i = 0; i < container.children.length; i++) {
        var sib = container.children[i];
        if (sib && sib !== hud && !isElementOutOfFlowOrHidden(sib)) {
          sibCount += 1;
          ctrlCount += countVisibleHostControls(sib);
        }
      }
    }
    var nativeCtxFlag = hasVisibleNativeContextIndicator(container) ? "1" : "0";
    return modelLabel + "|" + permLabel + "|" + sibCount + "|" + ctrlCount + "|" + nativeCtxFlag;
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
