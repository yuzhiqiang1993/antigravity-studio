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

  function normalizeHudLang(raw) {
    return String(raw || "").trim().toLowerCase().indexOf("en") === 0 ? "en-US" : "zh-CN";
  }

  function readInitialHudLang() {
    try {
      if (typeof window !== "undefined" && window.__studioHudLang) {
        return normalizeHudLang(window.__studioHudLang);
      }
      if (typeof globalThis !== "undefined" && globalThis.__studioHudLang) {
        return normalizeHudLang(globalThis.__studioHudLang);
      }
    } catch (_) {
      // 忽略全局语言读取异常
    }
    return "zh-CN";
  }

  var state = {
    unmounted: false,
    language: readInitialHudLang(),
    i18nBindings: [],
    reqSeq: 0,
    metricsGen: 0,
    lastAppliedAt: 0,
    lastUserActiveAt: Date.now(),
    pollTickCount: 0,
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
    lastNativeCtxVisible: false,
    lastConversationId: "",
    lastHref: window.location.href,
    lastDomCtxWin: "",
    lastModelText: "",
    hudFitTier: 0,
    hudFitInitialized: false,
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
    if (prefix.indexOf("*") >= 0) {
      return value;
    }
    var domain = value.slice(atIndex);
    var visibleLength = prefix.length <= 3 ? 1 : 3;
    return prefix.slice(0, visibleLength) + "***" + domain;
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
      var hidden = !hasImg && text === "Account";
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
    var fiberAnchor = state.observedFooter || (typeof document !== "undefined" ? document.body : null);
    var fromFiber = readHostHideAccountPrefFromFiber(fiberAnchor);
    if (fromFiber !== null) {
      return fromFiber;
    }
    return readHostAccountNavPrivacy();
  }

  function detectTheme() {
    try {
      var root = document.documentElement;
      var body = document.body;
      var cls = ((root && root.className) || "") + " " + ((body && body.className) || "");
      if (/vscode-light|vscode-high-contrast-light|theme-light|\blight\b/i.test(cls) && !/dark/i.test(cls)) {
        return "light";
      }
      if (/vscode-dark|vscode-high-contrast|theme-dark|\bdark\b/i.test(cls)) {
        return "dark";
      }
      var target = body || root;
      if (target && typeof window.getComputedStyle === "function") {
        var bg = window.getComputedStyle(target).backgroundColor || "";
        var m = bg.match(/rgba?\((\d+),\s*(\d+),\s*(\d+)/i);
        if (m) {
          var r = Number(m[1]);
          var g = Number(m[2]);
          var b = Number(m[3]);
          var luminance = (0.299 * r + 0.587 * g + 0.114 * b) / 255;
          if (luminance > 0.6) {
            return "light";
          }
          if (luminance > 0) {
            return "dark";
          }
        }
      }
      if (typeof window.matchMedia === "function" && window.matchMedia("(prefers-color-scheme: light)").matches) {
        return "light";
      }
    } catch (_) {
      // 忽略主题探测异常
    }
    return "dark";
  }

  function readComposerSurface(footer) {
    if (!footer || typeof window.getComputedStyle !== "function") {
      return null;
    }
    try {
      // 从输入区而非卡片外壳取色：IDE 的外壳和输入区可能是不同的表面。
      var node = findComposerInput(footer) || findComposerCard(footer) || footer;
      var foreground = window.getComputedStyle(node).color || "";
      var rgb = [0, 0, 0];
      var alpha = 0;
      for (var depth = 0; node && depth < 32; depth++, node = node.parentElement) {
        var style = window.getComputedStyle(node);
        // 渐变/图片无法用单色准确还原，保留透明底而不是猜一个颜色。
        if (style.backgroundImage && style.backgroundImage !== "none") {
          return null;
        }
        var bg = style.backgroundColor || "transparent";
        if (bg === "transparent") {
          continue;
        }
        var match = bg.match(/^rgba?\(\s*([\d.]+)[,\s]+([\d.]+)[,\s]+([\d.]+)(?:\s*[,/]\s*([\d.]+))?\s*\)$/i);
        if (!match) {
          // Chromium 会保留 oklch / color(srgb) 等计算值，用浏览器转换到 sRGB。
          if (!window.CSS || !window.CSS.supports("color", bg)) {
            return null;
          }
          var canvas = document.createElement("canvas");
          canvas.width = canvas.height = 1;
          var ctx = canvas.getContext("2d", { willReadFrequently: true });
          if (!ctx) {
            return null;
          }
          ctx.fillStyle = bg;
          ctx.fillRect(0, 0, 1, 1);
          var pixel = ctx.getImageData(0, 0, 1, 1).data;
          match = [bg, pixel[0], pixel[1], pixel[2], pixel[3] / 255];
        }
        var layerAlpha = match[4] === undefined ? 1 : Math.min(1, Number(match[4]));
        var weight = (1 - alpha) * layerAlpha;
        for (var channel = 0; channel < 3; channel++) {
          rgb[channel] += Number(match[channel + 1]) * weight;
        }
        alpha += weight;
        if (alpha >= 0.999) {
          rgb = rgb.map(function (value) { return Math.round(value / alpha); });
          return {
            background: "rgb(" + rgb.join(", ") + ")",
            foreground: foreground,
            theme: (0.299 * rgb[0] + 0.587 * rgb[1] + 0.114 * rgb[2]) / 255 > 0.6 ? "light" : "dark"
          };
        }
      }
    } catch (_) {
      // 宿主重建输入区时可能暂时无法读取样式，回退既有主题。
    }
    return null;
  }

  function syncTheme(footer) {
    var surface = readComposerSurface(footer || state.observedFooter);
    var theme = surface ? surface.theme : detectTheme();
    [state.hudEl, state.topEl, state.els && state.els.ctxPop].forEach(function (node) {
      if (!node) {
        return;
      }
      if (node.getAttribute("data-theme") !== theme) {
        node.setAttribute("data-theme", theme);
      }
      setClassFlag(node, "has-host-surface", Boolean(surface));
      var values = {
        "--hud-host-surface": surface ? surface.background : "",
        "--hud-host-fg": surface ? surface.foreground : ""
      };
      Object.keys(values).forEach(function (name) {
        if (node.style.getPropertyValue(name) !== values[name]) {
          if (values[name]) {
            node.style.setProperty(name, values[name]);
          } else {
            node.style.removeProperty(name);
          }
        }
      });
    });
    return theme;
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

  function formatFoldLatencySummary(ttftValid, ttftText, durValid, durText, tpsValid, tpsText) {
    var parts = [];
    if (ttftValid) parts.push(ttftText);
    if (durValid) parts.push(durText);
    if (tpsValid) parts.push(tpsText);
    return parts.length > 0 ? parts.join(" · ") : "-";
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
