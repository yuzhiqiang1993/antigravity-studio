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
    }, delayMs || LIVE_PULSE_MS);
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
      if (state.octopus && state.octopus.lane.contains(target)) {
        continue;
      }
      if (state.els && state.els.ctxPop && state.els.ctxPop.contains(target)) {
        continue;
      }
      if (state.els && state.els.poolDetails && state.els.poolDetails.pop.contains(target)) continue;
      if (state.sidebarPanel && state.sidebarPanel.root && state.sidebarPanel.root.contains(target)) continue;
      if (state.sidebarLauncher && state.sidebarLauncher.btn && state.sidebarLauncher.btn.contains(target)) continue;
      if (state.displaySettingsPop && state.displaySettingsPop.contains(target)) continue;
      if (state.els && state.els.quotaPop && state.els.quotaPop.contains(target)) {
        continue;
      }
      if (state.optPresetPop && state.optPresetPop.contains(target)) {
        continue;
      }
      if (state.fileMenu && ((state.fileMenu.root && state.fileMenu.root.contains(target)) || (state.fileMenu.toast && state.fileMenu.toast.contains(target)))) {
        continue;
      }
      if (typeof isPredictionGhostNode === "function" && isPredictionGhostNode(target)) {
        continue;
      }
      if (inputEl && (target === inputEl || inputEl.contains(target))) {
        continue;
      }
      return true;
    }
    return false;
  }

  // 面板切换不一定触发 resize。单纯拖动分栏时仍由 ResizeObserver 对齐位置。
  function checkOctopusVisibility() {
    var pet = state.octopus;
    if (!pet || !pet.card.isConnected) return;
    if (pet.lane.hidden) positionOctopus();
    else if (!isOctopusCardVisible(pet.card)) suspendOctopus();
  }

  function checkConversationSwitch() {
    checkOctopusVisibility();
    var footer = findComposerFooter();
    if (footer && state.observedFooter && footer !== state.observedFooter) {
      scheduleMount();
      return;
    }
    var href = window.location.href;
    var conv = detectConversationId(footer);
    var trigger = findModelTrigger(footer);
    var domWin = readModelContextWindow(trigger);
    var modelLabel = readModelTriggerLabel(trigger);
    var convChanged = conv !== state.lastConversationId;
    var routeChangedWithoutConv = !conv && !state.lastConversationId && href !== state.lastHref;
    if (convChanged || routeChangedWithoutConv) {
      state.lastHref = href;
      state.lastConversationId = conv;
      state.lastDomCtxWin = domWin;
      state.lastModelText = modelLabel;
      state.metricsGen += 1;
      resetHUDToEmpty(conv);
      requestMetrics(true);
      return;
    }
    if (href !== state.lastHref) {
      state.lastHref = href;
    }
    if (domWin !== state.lastDomCtxWin || modelLabel !== state.lastModelText) {
      var modelChanged = modelLabel !== state.lastModelText;
      state.lastDomCtxWin = domWin;
      state.lastModelText = modelLabel;
      if (modelChanged) {
        updateCompactMode(footer, true);
      }
      if (conv || (modelChanged && state.metrics && pick(state.metrics, "quota", "pool_quota", "poolQuota"))) {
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
    checkHostRunning(footer, conv);
    if (typeof syncSidebarOnDomChange === "function") syncSidebarOnDomChange();
  }

  function checkHostRunning(footer, conv) {
    var curHostRunning = detectHostComposerRunning(footer);
    if (curHostRunning !== state.lastHostRunning) {
      state.lastHostRunning = curHostRunning;
      if (curHostRunning && conv && typeof notePredictionHostRunning === "function") {
        notePredictionHostRunning(conv);
      }
      if (state.metrics) {
        scheduleRenderMetrics(state.metrics);
      }
      if (conv && !curHostRunning && (state.octopus || prediction.enabled !== false)) {
        // 停止按钮消失意味着宿主本轮刚结束，立即核对末帧并触发预测，避免等待轮询或流式快照过期。
        requestMetrics(true);
      } else if (conv && !isActivelyStreamingGateway()) {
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
      if (state.octopus) {
        positionOctopus();
      }
    }
    if (state.els && state.els.ctxSeg && state.els.ctxSeg.classList.contains("is-open")) {
      alignContextPopover();
    }
    if (state.els && state.els.quotaPop && state.els.quotaPop.classList.contains("is-open")) {
      alignQuotaPopover();
    }
    if (state.metrics && typeof renderPoolQuota === "function") {
      renderPoolQuota(state.els, state.metrics);
    }
    repositionTopPopover(state.openHudPopover);
    alignPoolDetails(state.els);
    if (typeof alignSidebarLauncher === "function") alignSidebarLauncher();
    if (typeof alignDisplaySettingsPopover === "function") alignDisplaySettingsPopover();
    if (state.optPresetPop && state.optPresetPop.classList.contains("is-open") && typeof repositionOptimizePresetPopover === "function") {
      repositionOptimizePresetPopover();
    }
  }

  function onHostWakeRefresh() {
    if (state.unmounted || document.hidden) {
      removeOctopus();
      return;
    }
    state.lastUserActiveAt = Date.now();
    syncTheme();
    checkConversationSwitch();
    if (typeof syncCachedPredictionDisplay === "function") {
      syncCachedPredictionDisplay();
    }
    if (state.octopusMode || detectConversationId() !== "") {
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
    if (els.poolDetails && els.poolDetails.pop.contains(target)) return true;
    if (state.sidebarPanel && state.sidebarPanel.root && state.sidebarPanel.root.contains(target)) return true;
    if (state.displaySettingsPop && state.displaySettingsPop.contains(target)) return true;
    var containers = [els.perfPop, els.subagentPop, els.quotaPop, els.foldPop, els.topTrigger, els.quotaTrigger, els.modelChip, els.metricsRow, els.ctxSeg, els.ctxPop, els.topCtxBtn, els.subagentTrigger, els.foldBtn, els.privacyBtn, els.optMenuBtn, state.optPresetPop];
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
    if (handlePredictionKey(ev)) return;
    if (ev.key === "Escape") {
      closeAllHudPopovers();
      if (state.octopus && state.octopus.lane.hidden) scheduleComposerFrame();
      return;
    }
    if (typeof handleOptimizeShortcutKeyDown === "function" && handleOptimizeShortcutKeyDown(ev)) {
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
      // 全屏按钮可能只改变相邻面板的样式，等宿主处理完点击再检查遮挡。
      if (state.octopus) scheduleComposerFrame();
      return;
    }
    var clickedBtn = findClickableButton(ev.target);
    if (clickedBtn) {
      if (typeof isPredictionSendButton === "function" && isPredictionSendButton(clickedBtn) && hasComposerInputText(findComposerInput(state.observedFooter))) {
        notePredictionSend();
      }
      scheduleSendRefresh();
    }
  }

  function isOwnHudStyleMutation(mutations) {
    if (!mutations || mutations.length === 0) {
      return false;
    }
    for (var i = 0; i < mutations.length; i++) {
      var m = mutations[i];
      var t = m && m.target;
      if (t && t.id === STYLE_ID) {
        continue;
      }
      if (t === document.head && m.type === "childList") {
        var added = m.addedNodes || [];
        var removed = m.removedNodes || [];
        var touchedOther = false;
        for (var a = 0; a < added.length; a++) {
          if (added[a] && added[a].id !== STYLE_ID) touchedOther = true;
        }
        for (var r = 0; r < removed.length; r++) {
          if (removed[r] && removed[r].id !== STYLE_ID) touchedOther = true;
        }
        if (!touchedOther) {
          continue;
        }
      }
      return false;
    }
    return true;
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
    var opts = { attributes: true, attributeFilter: ["class", "style", "hidden", "inert", "aria-hidden", "data-theme", "data-color-scheme", "data-vscode-theme-id", "data-vscode-theme-kind"] };
    // 仅监听输入区祖先与 head 外部样式表变更，不监听 HUD 自己，避免样式写入触发反馈循环。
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
    if (document.head) {
      state.themeObserver.observe(document.head, { childList: true, subtree: true, characterData: true });
    }
  }

  function scheduleThemeSync(mutations) {
    if (state.unmounted || isOwnHudStyleMutation(mutations)) {
      return;
    }
    if (state.themeRafId) {
      state.themeSyncDirty = true;
      return;
    }
    syncTheme();
    state.themeSyncDirty = false;
    scheduleComposerFrame();
  }

  function scheduleComposerFrame() {
    if (state.themeRafId) return;
    var finishFrame = function () {
      state.themeRafId = 0;
      if (state.unmounted) return;
      checkOctopusVisibility();
      if (state.themeSyncDirty) {
        state.themeSyncDirty = false;
        syncTheme();
      }
    };
    state.themeRafId = typeof window.requestAnimationFrame === "function"
      ? window.requestAnimationFrame(finishFrame)
      : setTimeout(finishFrame, 16);
  }

  function wrapHistoryMethod(original) {
    // 宿主可能在 HUD 之后再包装 history。卸载后旧包装仍需能透传原方法。
    return function () {
      var result = original.apply(window.history, arguments);
      if (!state.unmounted) onLocationChanged();
      return result;
    };
  }

  function patchHistoryNavigation() {
    if (state.historyPatched || !window.history) return;
    state.historyPatched = true;
    try {
      if (typeof window.history.pushState === "function") {
        state.origPushState = window.history.pushState;
        state.patchedPushState = wrapHistoryMethod(state.origPushState);
        window.history.pushState = state.patchedPushState;
      }
      if (typeof window.history.replaceState === "function") {
        state.origReplaceState = window.history.replaceState;
        state.patchedReplaceState = wrapHistoryMethod(state.origReplaceState);
        window.history.replaceState = state.patchedReplaceState;
      }
    } catch (_) {
      // 受限宿主可能禁止替换 history。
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
      if (typeof syncPredictionOnDomMutation === "function") syncPredictionOnDomMutation();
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
        // 自身文本更新不触发布局读取。混合批次与地址变化仍要检查宿主。
        if (window.location.href === state.lastHref && !hasExternalMutation(mutations, null)) return;
        var input = findComposerInput(state.observedFooter);
        syncOptimizeButtonVisibility(state.observedFooter, input);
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
        if (state.lastConversationId && !isActivelyStreamingGateway() && hasExternalMutation(mutations, input)) {
          scheduleLivePulse();
        }
        return;
      }
      suspendOctopus();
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
      document.addEventListener("beforeinput", onPredictionEdit, true);
      document.addEventListener("compositionstart", onPredictionEdit, true);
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
        syncTheme();
        checkConversationSwitch();
        state.pollTickCount = (state.pollTickCount + 1) % IDLE_POLL_STRIDE;
        var idleLong = Date.now() - state.lastUserActiveAt > USER_IDLE_MS;
        var unfocused = typeof document.hasFocus === "function" && !document.hasFocus();
        if ((idleLong || unfocused) && state.pollTickCount !== 0 && !state.lastHostRunning) {
          return;
        }
        var staleStreaming = isActivelyStreamingGateway() && (Date.now() - (state.lastAppliedAt || 0) > STREAM_STALE_MS);
        if (detectConversationId() !== "" && (!isActivelyStreamingGateway() || staleStreaming)) {
          requestMetrics(true);
        }
      }, METRICS_POLL_MS);
    }

    patchHistoryNavigation();
  }
