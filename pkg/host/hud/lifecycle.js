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

  function updateCompactMode(footer) {
    if (!footer) {
      return;
    }
    var w = 0;
    try {
      w = footer.getBoundingClientRect().width || footer.clientWidth || 0;
    } catch (_) {
      w = footer.clientWidth || 0;
    }
    var curNarrow = Boolean(state.hudEl && state.hudEl.classList && state.hudEl.classList.contains("is-narrow"));
    var curCompact = Boolean(state.hudEl && state.hudEl.classList && state.hudEl.classList.contains("is-compact"));
    var isNarrow = w > 0 && (curNarrow ? w < NARROW_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < NARROW_BREAKPOINT);
    var isCompact = w > 0 && (curCompact ? w < COMPACT_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < COMPACT_BREAKPOINT);
    if (state.hudEl) {
      setClassFlag(state.hudEl, "is-narrow", isNarrow);
      setClassFlag(state.hudEl, "is-compact", isCompact);
    }
    if (state.topEl) {
      setClassFlag(state.topEl, "is-narrow", isNarrow);
      setClassFlag(state.topEl, "is-compact", isCompact);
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
    updateCompactMode(footer);
    if (typeof ResizeObserver === "function" && footer) {
      state.resizeObserver = new ResizeObserver(function () {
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
      closeOptimizeLogs();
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
    if (activeConv !== state.lastConversationId || window.location.href !== state.lastHref) closeOptimizeLogs();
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
      closeOptimizeLogs();
      scheduleMount();
      return;
    }
    var href = window.location.href;
    var conv = detectConversationId(footer);
    var domWin = detectDOMContextWindow(footer);
    var modelLabel = detectModelTriggerLabel(footer);
    if (href !== state.lastHref || conv !== state.lastConversationId) {
      closeOptimizeLogs();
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
      state.lastDomCtxWin = domWin;
      state.lastModelText = modelLabel;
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
    if (state.observedFooter) {
      updateCompactMode(state.observedFooter);
    }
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
    var containers = [els.perfPop, els.subagentPop, els.topTrigger, els.metricsRow, els.ctxSeg, els.subagentTrigger, els.optHistoryWrap, els.optBtn];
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
        var hasOpenHistory = state.els && state.els.optHistoryWrap && state.els.optHistoryWrap.classList.contains("is-open");
        if ((state.optimizeByConv.size > 0 || hasOpenHistory) && (window.location.href !== state.lastHref || detectConversationId(state.observedFooter) !== state.lastConversationId)) {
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
    closeOptimizeLogs();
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
    state.optimizeModelName = "";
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
