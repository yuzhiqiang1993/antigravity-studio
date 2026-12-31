  var MODEL_TRIGGER_SELECTOR = 'button[data-testid="model-selector-trigger"]';
  var PERMISSION_TRIGGER_SELECTOR = 'button[data-testid="permissions-selector-trigger"]';
  var COMPOSER_CARD_SELECTOR = '.surface-composer-card, [data-testid="agent-input-box"]';
  var HUD_ATTR = "data-studio-hud";
  var HUD_TOP_ATTR = "data-studio-hud-top";
  var STYLE_ID = "agy-studio-hud-style";
  var COLLAPSE_STORAGE_KEY = "agy_studio_hud_top_collapsed";
  var PRIVACY_STORAGE_KEY = "agy_studio_hud_privacy";
  var COMPACT_BREAKPOINT = 380;
  var NARROW_BREAKPOINT = 520;
  var MEDIUM_BREAKPOINT = 680;
  var BREAKPOINT_HYSTERESIS = 16;
  var REMOUNT_DEBOUNCE_MS = 24;
  var EDIT_SELECTION_SETTLE_MS = 16;
  var EDIT_COMMIT_SETTLE_MS = 24;
  var LIVE_PULSE_MS = 280;
  var METRICS_POLL_MS = 1200;
  var STREAM_STALE_MS = 2200;
  var USER_IDLE_MS = 60000;
  var IDLE_POLL_STRIDE = 3;

  function readCollapsedPref() {
    try {
      if (typeof window !== "undefined" && window.localStorage) {
        var raw = window.localStorage.getItem(COLLAPSE_STORAGE_KEY);
        return raw === "1" || raw === "true";
      }
    } catch (_) {
      // 忽略受限环境 localStorage 读取异常，默认展开
    }
    return false;
  }

  function writeCollapsedPref(collapsed) {
    try {
      if (typeof window !== "undefined" && window.localStorage) {
        window.localStorage.setItem(COLLAPSE_STORAGE_KEY, collapsed ? "1" : "0");
      }
    } catch (_) {
      // 忽略写入异常
    }
  }

  function readPrivacyPref() {
    try {
      if (typeof window !== "undefined" && window.localStorage) {
        var raw = window.localStorage.getItem(PRIVACY_STORAGE_KEY);
        if (raw === "1" || raw === "true") return true;
        if (raw === "0" || raw === "false") return false;
      }
    } catch (_) {
      // 忽略受限环境 localStorage 读取异常，回退跟随宿主偏好
    }
    return null;
  }

  function writePrivacyPref(enabled) {
    try {
      if (typeof window !== "undefined" && window.localStorage) {
        window.localStorage.setItem(PRIVACY_STORAGE_KEY, enabled ? "1" : "0");
      }
    } catch (_) {
      // 忽略写入异常
    }
  }

  // 若存在旧版实例，先执行幂等卸载清理，保证热重载无残留监听与 DOM
  if (typeof window.__studioHudUnmount === "function") {
    try {
      window.__studioHudUnmount();
    } catch (_) {
      // 忽略旧实例卸载异常
    }
  }

  var state = {
    unmounted: false,
    language: readInitialHudLang(),
    i18nBindings: [],
    reqSeq: 0,
    metricsGen: 0,
    appearanceGen: 0,
    octopusMode: "",
    octopusThemeKey: "",
    composerPet: null,
    petHash: "",
    petLocale: "",
    reduceMotion: false,
    octopus: null,
    octopusProgress: null,
    fileActionsEnabled: true,
    fileActionsPlatform: "",
    fileMenu: null,
    lastAppliedAt: 0,
    lastUserActiveAt: Date.now(),
    pollTickCount: 0,
    themePollTick: 0,
    pending: new Map(),
    metrics: null,
    lastSubagentRenderKey: "",
    lastSubagentStructKey: "",
    pendingSubagentRender: null,
    lastQuotaState: null,
    quotaRefreshTimer: null,
    lastHostRunning: false,
    lastHostPrivacy: false,
    manualPrivacy: readPrivacyPref(),
    cachedAccountNavPrivacy: null,
    framePrivacy: null,
    lastNativeCtxVisible: false,
    lastConversationId: "",
    lastHref: window.location.href,
    lastDomCtxWin: "",
    lastModelText: "",
    hudFitTier: 0,
    hudFitInitialized: false,
    lastHudLayoutSig: "",
    hostReservedWidth: 0,
    hostReservedSig: "",
    hudPieceWidths: null,
    lastCompactFooterW: 0,
    lastWindowHeight: typeof window !== "undefined" ? (window.innerHeight || 0) : 0,
    topCollapsed: readCollapsedPref(),
    optimizeByConv: new Map(),
    remountTimer: null,
    switchTimer: null,
    livePulseTimer: null,
    sendTimer: null,
    pollTimer: null,
    statusTimer: null,
    retryBridgeTimer: null,
    perfPopTimer: null,
    foldPopOpenTimer: null,
    foldPopCloseTimer: null,
    suppressFoldHover: false,
    collapsedAtMs: 0,
    liveDurationTimer: null,
    liveTimerAnchor: null,
    liveLatencyBase: null,
    rafId: 0,
    rafFallback: false,
    themeRafId: 0,
    themeSyncDirty: false,
    pendingRenderData: null,
    observer: null,
    themeObserver: null,
    themeInput: null,
    resizeObserver: null,
    observedFooter: null,
    hudEl: null,
    topEl: null,
    styleSheet: null,
    els: null,
    eventsBound: false,
    historyPatched: false,
    origPushState: null,
    origReplaceState: null,
    patchedPushState: null,
    patchedReplaceState: null
  };


  var HUD_EMAIL_RE = /[A-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Z0-9-]+(?:\.[A-Z0-9-]+)+/gi;

  function maskHudEmail(email) {
    var value = String(email === undefined || email === null ? "" : email).trim();
    if (!value) {
      return "";
    }
    var atIndex = value.indexOf("@");
    if (atIndex <= 0) {
      return value;
    }
    var prefix = value.slice(0, atIndex);
    if (prefix.indexOf("***") >= 0) {
      return value;
    }
    // 与 Studio 的 kit.MaskEmail 一致，保留用于区分账号的尾号。
    var name = Array.from(prefix);
    var n = name.length;
    var head = n >= 10 ? 4 : n >= 7 ? 3 : Math.min(2, Math.floor(n / 2));
    var tail = n >= 10 ? 3 : Math.min(2, Math.floor((n - 1) / 2));
    return name.slice(0, head).join("") + "***" + name.slice(n - tail).join("") + value.slice(atIndex);
  }

  function maskHudTextEmails(text, enabled) {
    if (!enabled || !text) {
      return text;
    }
    return String(text).replace(HUD_EMAIL_RE, function (matched) {
      return maskHudEmail(matched);
    });
  }

  function readHostHideAccountPrefFromFiber(anchorNode) {
    if (!anchorNode || typeof Object.keys !== "function") {
      return null;
    }
    try {
      var keys = Object.keys(anchorNode);
      var fiberKey = "";
      for (var i = 0; i < keys.length; i += 1) {
        if (keys[i].indexOf("__reactFiber$") === 0) {
          fiberKey = keys[i];
          break;
        }
      }
      if (!fiberKey) {
        return null;
      }
      var cur = anchorNode[fiberKey];
      for (var depth = 0; cur && depth < 96; depth += 1, cur = cur.return) {
        var props = cur.memoizedProps;
        var val = props && props.value;
        if (!val || typeof val !== "object") {
          continue;
        }
        var prefState = typeof val.getState === "function" ? val.getState() : val;
        if (prefState && typeof prefState.getPrefValue === "function") {
          var pref = prefState.getPrefValue("hideAccountInfo");
          if (typeof pref === "boolean") {
            return pref;
          }
          if (pref === "true" || pref === "false") {
            return pref === "true";
          }
          return false;
        }
      }
    } catch (_) {
      // 忽略宿主 Fiber 读取异常
    }
    return null;
  }

  function readHostAccountNavPrivacy() {
    if (typeof document === "undefined" || typeof document.querySelector !== "function") {
      return state.cachedAccountNavPrivacy === true;
    }
    try {
      var navBtn = document.querySelector('[data-testid="settings-nav-item-Account"]');
      if (!navBtn) {
        return state.cachedAccountNavPrivacy === true;
      }
      var hasImg = typeof navBtn.querySelector === "function" && Boolean(navBtn.querySelector("img"));
      var text = typeof navBtn.textContent === "string" ? navBtn.textContent.trim() : "";
      var hasEmail = text.indexOf("@") >= 0;
      var hidden = !hasImg && !hasEmail && /^(?:account|账号|帳號|アカウント|계정|cuenta|conta|akun|tài khoản|аккаунт)$/i.test(text);
      state.cachedAccountNavPrivacy = hidden;
      return hidden;
    } catch (_) {
      return state.cachedAccountNavPrivacy === true;
    }
  }

  function detectHostPrivacyMode(data) {
    if (typeof state.manualPrivacy === "boolean") {
      return state.manualPrivacy;
    }
    var explicit = data ? pick(data, "privacy_mode", "privacyMode") : undefined;
    if (typeof explicit === "boolean") {
      return explicit;
    }
    if (typeof state.framePrivacy === "boolean") {
      return state.framePrivacy;
    }
    var fiberAnchor = state.observedFooter || (typeof document !== "undefined" ? document.body : null);
    var fromFiber = readHostHideAccountPrefFromFiber(fiberAnchor);
    if (fromFiber !== null) {
      return fromFiber;
    }
    return readHostAccountNavPrivacy();
  }

  function pick(obj) {
    if (!obj || typeof obj !== "object") {
      return undefined;
    }
    for (var i = 1; i < arguments.length; i++) {
      var k = arguments[i];
      if (Object.prototype.hasOwnProperty.call(obj, k) && obj[k] !== undefined && obj[k] !== null) {
        return obj[k];
      }
    }
    return undefined;
  }

  function numVal(v, fallback) {
    var n = Number(v);
    return Number.isFinite(n) ? n : fallback;
  }

  function formatTokens(n) {
    var v = Math.max(0, numVal(n, 0));
    if (v >= 1000000) {
      return (v / 1000000).toFixed(v >= 10000000 ? 1 : 2).replace(/\.0+$/, "") + "M";
    }
    if (v >= 1000) {
      return (v / 1000).toFixed(v >= 100000 ? 0 : 1).replace(/\.0$/, "") + "K";
    }
    return String(Math.round(v));
  }

  function formatCost(usd) {
    var v = Math.max(0, numVal(usd, 0));
    return "$" + v.toFixed(2);
  }

  function formatDurationMs(ms) {
    var v = Math.max(0, numVal(ms, 0));
    if (v <= 0) {
      return "-";
    }
    if (v >= 60000) {
      var totalSeconds = Math.round(v / 1000);
      return Math.floor(totalSeconds / 60) + "m " + (totalSeconds % 60) + "s";
    }
    if (v >= 1000) {
      return (v / 1000).toFixed(2) + " s";
    }
    return Math.round(v) + " ms";
  }

  function formatCompactTps(tps) {
    return (tps >= 100 ? Math.round(tps) : tps.toFixed(1)) + " t/s";
  }

  function formatCompactLatency(ms) {
    var v = Math.max(0, numVal(ms, 0));
    if (v <= 0) {
      return "--";
    }
    if (v >= 60000) {
      return (v / 60000).toFixed(1) + "m";
    }
    if (v >= 1000) {
      return (v / 1000).toFixed(2) + "s";
    }
    return Math.round(v) + "ms";
  }

  function formatLiveDurationCompact(ms) {
    var v = Math.max(0, numVal(ms, 0));
    if (v >= 60000) {
      var mins = Math.floor(v / 60000);
      var secs = Math.floor((v % 60000) / 1000);
      return mins + "m" + (secs < 10 ? "0" : "") + secs + "s";
    }
    return (v / 1000).toFixed(2) + "s";
  }

  function formatLiveDurationPopover(ms) {
    var v = Math.max(0, numVal(ms, 0));
    if (v >= 60000) {
      var mins = Math.floor(v / 60000);
      var secs = Math.floor((v % 60000) / 1000);
      return mins + "m " + secs + "s";
    }
    return (v / 1000).toFixed(2) + " s";
  }

  function setTextIfChanged(node, text) {
    if (!node) {
      return;
    }
    var next = text === undefined || text === null ? "" : String(text);
    if (node.textContent !== next) {
      node.textContent = next;
    }
  }

  function setClassFlag(node, className, active) {
    if (!node || !node.classList) {
      return;
    }
    if (active) {
      node.classList.add(className);
    } else {
      node.classList.remove(className);
    }
  }

  function hasHiddenClass(node) {
    return Boolean(node && node.classList && (node.classList.contains("is-hidden") || node.classList.contains("hidden")));
  }

  var optHud = Object.create(null);

  function callOpt(name, a, b, c) {
    var fn = optHud[name];
    return typeof fn === "function" ? fn(a, b, c) : undefined;
  }

  function isHudOwnNode(target) {
    if (!target) {
      return false;
    }
    if ((state.hudEl && state.hudEl.contains(target)) || (state.topEl && state.topEl.contains(target))) {
      return true;
    }
    if (state.octopus && state.octopus.lane && state.octopus.lane.contains(target)) {
      return true;
    }
    var els = state.els;
    if (els) {
      if ((els.ctxPop && els.ctxPop.contains(target)) || (els.quotaPop && els.quotaPop.contains(target))) {
        return true;
      }
      if (els.poolDetails && els.poolDetails.pop && els.poolDetails.pop.contains(target)) {
        return true;
      }
    }
    if (state.sidebarPanel && state.sidebarPanel.root && state.sidebarPanel.root.contains(target)) {
      return true;
    }
    if (state.sidebarLauncher && state.sidebarLauncher.btn && state.sidebarLauncher.btn.contains(target)) {
      return true;
    }
    if (state.displaySettingsPop && state.displaySettingsPop.contains(target)) {
      return true;
    }
    if (state.optPresetPop && state.optPresetPop.contains(target)) {
      return true;
    }
    if (state.fileMenu && ((state.fileMenu.root && state.fileMenu.root.contains(target)) || (state.fileMenu.toast && state.fileMenu.toast.contains(target)))) {
      return true;
    }
    if (callOpt("isPredictionGhostNode", target)) {
      return true;
    }
    return false;
  }
