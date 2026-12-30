  function cancelHudTimers() {
    var timers = ["remountTimer", "switchTimer", "livePulseTimer", "sendTimer", "statusTimer", "retryBridgeTimer", "perfPopTimer"];
    timers.forEach(function (key) {
      if (state[key]) {
        clearTimeout(state[key]);
        state[key] = null;
      }
    });
    if (state.pollTimer) {
      clearInterval(state.pollTimer);
      state.pollTimer = null;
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
      document.removeEventListener("beforeinput", handlePredictionEditEvent, true);
      document.removeEventListener("compositionstart", handlePredictionEditEvent, true);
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
    callOpt("resetPrediction", true);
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
    callOpt("removeOctopus", true);
    callOpt("destroyFileActions");
    if (typeof destroyOptimizePresetPopover === "function") {
      destroyOptimizePresetPopover();
    }
    if (typeof destroySidebarPanel === "function") {
      destroySidebarPanel();
    }
    if (typeof destroyDisplaySettingsPopover === "function") {
      destroyDisplaySettingsPopover();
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
    ingestWindowHudLocaleBundles();
  if (typeof window !== "undefined") {
    window.__studioRegisterHudLocale = registerHudLocaleBundle;
  }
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
    state.lastHudLayoutSig = "";
    state.framePrivacy = null;
    state.themePollTick = 0;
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
    if (window.__studioRegisterHudLocale === registerHudLocaleBundle) {
      delete window.__studioRegisterHudLocale;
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

  ingestWindowHudLocaleBundles();
  if (typeof window !== "undefined") {
    window.__studioRegisterHudLocale = registerHudLocaleBundle;
  }
  cleanupLegacyMarquee();
  mountIfNeeded();
  startObserver();
  callOpt("initFileActions");
