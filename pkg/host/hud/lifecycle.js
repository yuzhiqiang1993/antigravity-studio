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
      if (state.els && state.els.ctxPop && state.els.ctxPop.contains(target)) {
        continue;
      }
      if (state.els && state.els.quotaPop && state.els.quotaPop.contains(target)) {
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
      if (conv || (modelChanged && state.metrics && pick(state.metrics, "quota"))) {
        requestMetrics(true);
      }
    }
    var curNativeCtx = hasVisibleNativeContextIndicator(footer);
    if (curNativeCtx !== state.lastNativeCtxVisible) {
      state.lastNativeCtxVisible = curNativeCtx;
      if (footer) {
        updateCompactMode(footer, true);
      }
    }
    var curHostPrivacy = detectHostPrivacyMode(state.metrics);
    if (curHostPrivacy !== state.lastHostPrivacy) {
      state.lastHostPrivacy = curHostPrivacy;
      if (state.metrics) {
        scheduleRenderMetrics(state.metrics);
      }
    }
    var curHostRunning = detectHostComposerRunning(footer);
    if (curHostRunning !== state.lastHostRunning) {
      state.lastHostRunning = curHostRunning;
      if (state.metrics) {
        scheduleRenderMetrics(state.metrics);
      }
      if (conv && !isActivelyStreamingGateway()) {
        scheduleLivePulse(curHostRunning ? 160 : 240);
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
    var winH = typeof window.innerHeight === "number" ? window.innerHeight : 0;
    var heightChanged = winH > 0 && winH !== state.lastWindowHeight;
    state.lastWindowHeight = winH;
    var widthSame = state.resizeObserver && readBoxWidth(state.observedFooter) === state.lastCompactFooterW && state.hudFitInitialized;
    if (widthSame && !heightChanged) {
      return;
    }
    if (!widthSame) {
      updateCompactMode(state.observedFooter);
    }
    if (state.els && state.els.ctxSeg && state.els.ctxSeg.classList.contains("is-open")) {
      alignContextPopover();
    }
    if (state.els && state.els.quotaPop && state.els.quotaPop.classList.contains("is-open")) {
      alignQuotaPopover();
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
    var containers = [els.perfPop, els.subagentPop, els.quotaPop, els.foldPop, els.topTrigger, els.quotaTrigger, els.modelChip, els.metricsRow, els.ctxSeg, els.ctxPop, els.topCtxBtn, els.subagentTrigger, els.foldBtn, els.privacyBtn];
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
    if ((state.hudEl && state.hudEl.contains(ev.target)) || (state.topEl && state.topEl.contains(ev.target)) || (state.els && state.els.ctxPop && state.els.ctxPop.contains(ev.target)) || (state.els && state.els.quotaPop && state.els.quotaPop.contains(ev.target))) {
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
    if (state.themeRafId) {
      if (typeof window.cancelAnimationFrame === "function") {
        window.cancelAnimationFrame(state.themeRafId);
      } else {
        clearTimeout(state.themeRafId);
      }
      state.themeRafId = 0;
      state.themeSyncDirty = false;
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

  function scheduleThemeSync() {
    if (state.unmounted) {
      return;
    }
    if (state.themeRafId) {
      state.themeSyncDirty = true;
      return;
    }
    syncTheme();
    state.themeSyncDirty = false;
    var finishFrame = function () {
      state.themeRafId = 0;
      if (!state.unmounted && state.themeSyncDirty) {
        state.themeSyncDirty = false;
        syncTheme();
      }
    };
    state.themeRafId = typeof window.requestAnimationFrame === "function"
      ? window.requestAnimationFrame(finishFrame)
      : setTimeout(finishFrame, 16);
  }

  function patchHistoryNavigation() {
    if (state.historyPatched || !window.history) {
      return;
    }
    state.historyPatched = true;
    try {
      if (typeof window.history.pushState === "function") {
        state.origPushState = window.history.pushState;
        state.patchedPushState = function () {
          var ret = state.origPushState.apply(window.history, arguments);
          onLocationChanged();
          return ret;
        };
        window.history.pushState = state.patchedPushState;
      }
      if (typeof window.history.replaceState === "function") {
        state.origReplaceState = window.history.replaceState;
        state.patchedReplaceState = function () {
          var ret = state.origReplaceState.apply(window.history, arguments);
          onLocationChanged();
          return ret;
        };
        window.history.replaceState = state.patchedReplaceState;
      }
    } catch (_) {
      // 忽略受限宿主只读 history 属性异常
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
        state.themeObserver = new MutationObserver(scheduleThemeSync);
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

    patchHistoryNavigation();
  }

  function cancelHudTimers() {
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
    stopQuotaRefreshTimer();
    if (typeof clearFoldPopoverTimers === "function") {
      clearFoldPopoverTimers();
    }
    state.suppressFoldHover = false;
    if (state.themeRafId) {
      if (typeof window.cancelAnimationFrame === "function") {
        window.cancelAnimationFrame(state.themeRafId);
      } else {
        clearTimeout(state.themeRafId);
      }
      state.themeRafId = 0;
    }
    state.themeSyncDirty = false;
    state.liveTimerAnchor = null;
    state.liveLatencyBase = null;
    cancelPendingRenderRaf();
  }

  function detachHudObserversAndEvents() {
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
      try {
        if (typeof state.origPushState === "function" && window.history.pushState === state.patchedPushState) {
          window.history.pushState = state.origPushState;
        }
        if (typeof state.origReplaceState === "function" && window.history.replaceState === state.patchedReplaceState) {
          window.history.replaceState = state.origReplaceState;
        }
      } catch (_) {
        // 忽略受限宿主 history 还原异常
      }
      state.origPushState = null;
      state.origReplaceState = null;
      state.patchedPushState = null;
      state.patchedReplaceState = null;
    }
  }

  function studioHudUnmountHandler() {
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
    cancelHudTimers();
    detachHudObserversAndEvents();
    state.pending.forEach(function (entry) {
      clearTimeout(entry.timer);
      entry.reject(new Error(tHud("errHudUnmounted")));
    });
    state.pending.clear();

    removeAllByAttr(HUD_ATTR);
    removeAllByAttr(HUD_TOP_ATTR);
    removeAllByAttr("data-studio-hud-portal");
    cleanupLegacyMarquee();
    removeStyles();
    state.metrics = null;
    state.i18nBindings = [];
    state.lastSubagentRenderKey = "";
    state.lastSubagentStructKey = "";
    state.pendingSubagentRender = null;
    state.lastQuotaState = null;
    state.lastHostRunning = false;
    state.hudFitTier = 0;
    state.hudFitInitialized = false;
    state.hostReservedWidth = 0;
    state.hostReservedSig = "";
    state.hudPieceWidths = null;
    state.lastCompactFooterW = 0;
    state.lastWindowHeight = 0;

    state.lastConversationId = "";
    state.hudEl = null;
    state.topEl = null;
    state.observedFooter = null;
    state.themeInput = null;
    state.els = null;
    if (window.__studioOnBridgeReply === studioOnBridgeReplyHandler) {
      delete window.__studioOnBridgeReply;
    }
    if (window.__studioOnMetricsUpdate === studioOnMetricsUpdateHandler) {
      delete window.__studioOnMetricsUpdate;
    }
    if (window.__studioHudUnmount === studioHudUnmountHandler) {
      delete window.__studioHudUnmount;
    }
  }
  window.__studioHudUnmount = studioHudUnmountHandler;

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
