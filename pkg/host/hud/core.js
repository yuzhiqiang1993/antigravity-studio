  var HUD_ATTR = "data-studio-hud";
  var HUD_TOP_ATTR = "data-studio-hud-top";
  var STYLE_ID = "agy-studio-hud-style";
  var COLLAPSE_STORAGE_KEY = "agy_studio_hud_top_collapsed";
  var COMPACT_BREAKPOINT = 380;
  var NARROW_BREAKPOINT = 520;
  var MEDIUM_BREAKPOINT = 680;
  var BREAKPOINT_HYSTERESIS = 16;
  var REMOUNT_DEBOUNCE_MS = 24;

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
    lastHostRunning: false,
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
    liveDurationTimer: null,
    liveTimerAnchor: null,
    liveLatencyBase: null,
    rafId: 0,
    rafFallback: false,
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
    origReplaceState: null
  };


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
    [state.hudEl, state.topEl].forEach(function (node) {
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
    if (v === 0) {
      return "$0.00";
    }
    if (v >= 0.01) {
      return "$" + v.toFixed(3).replace(/0$/, "");
    }
    return "$" + v.toFixed(4);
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

  function isPlaceholderConvId(raw) {
    if (!raw || typeof raw !== "string") {
      return false;
    }
    var lower = raw.trim().toLowerCase();
    return lower === "" ||
      lower === "conversation" ||
      lower === "new" ||
      lower === "new-chat" ||
      lower === "new_chat" ||
      lower === "default" ||
      lower === "placeholder" ||
      lower === "null" ||
      lower === "undefined";
  }

  function sanitizeConvId(raw) {
    if (typeof raw !== "string") {
      return "";
    }
    var v = raw.trim();
    if (!v || isPlaceholderConvId(v)) {
      return "";
    }
    if (v.length > 128 || v.indexOf("..") >= 0 || !/^[A-Za-z0-9._:-]+$/.test(v)) {
      return "";
    }
    return v;
  }

  function extractIdFromPropsObj(props) {
    if (!props || typeof props !== "object") {
      return "";
    }
    var direct = sanitizeConvId(
      props.cascadeId ||
      props.conversationId ||
      props.sessionId ||
      props["data-cascade-id"] ||
      props["data-conversation-id"] ||
      ""
    );
    if (direct) {
      return direct;
    }
    if (props.cascade && typeof props.cascade === "object") {
      var fromCascade = sanitizeConvId(props.cascade.cascadeId || props.cascade.conversationId || props.cascade.id || "");
      if (fromCascade) {
        return fromCascade;
      }
    }
    var containers = [props.cascadeContext, props.data, props.value];
    for (var i = 0; i < containers.length; i++) {
      var c = containers[i];
      if (!c || typeof c !== "object") {
        continue;
      }
      var fromCtx = sanitizeConvId(c.cascadeId || c.conversationId || c.sessionId || "");
      if (fromCtx) {
        return fromCtx;
      }
      if (c.cascadeContext && typeof c.cascadeContext === "object") {
        var deepCtx = sanitizeConvId(c.cascadeContext.cascadeId || c.cascadeContext.conversationId || "");
        if (deepCtx) {
          return deepCtx;
        }
      }
    }
    return "";
  }

  function hasOwnProp(obj, key) {
    return Boolean(obj && Object.prototype.hasOwnProperty.call(obj, key));
  }

  function isExplicitBlankFiberProps(props) {
    if (!props || typeof props !== "object") {
      return false;
    }
    if (props.inExistingConversation === false || props.draftScopeKey === "__home__") {
      return true;
    }
    var hasConvKey = hasOwnProp(props, "cascadeId") || hasOwnProp(props, "conversationId");
    if (hasConvKey) {
      var rawCascade = hasOwnProp(props, "cascadeId") ? props.cascadeId : undefined;
      var rawConv = hasOwnProp(props, "conversationId") ? props.conversationId : undefined;
      var hasValidCascade = typeof rawCascade === "string" && sanitizeConvId(rawCascade) !== "";
      var hasValidConv = typeof rawConv === "string" && sanitizeConvId(rawConv) !== "";
      if (!hasValidCascade && !hasValidConv) {
        var cascadeBlank = !hasOwnProp(props, "cascadeId") || rawCascade == null || (typeof rawCascade === "string" && (rawCascade.trim() === "" || isPlaceholderConvId(rawCascade)));
        var convBlank = !hasOwnProp(props, "conversationId") || rawConv == null || (typeof rawConv === "string" && (rawConv.trim() === "" || isPlaceholderConvId(rawConv)));
        if (cascadeBlank && convBlank) {
          return true;
        }
      }
    }
    return false;
  }

  function isHomeNewChatView(footer) {
    if (!footer || typeof footer.closest !== "function") {
      return false;
    }
    if (footer.closest('.agy-home, [data-testid="home-view"], [data-testid="new-chat-view"]')) {
      return true;
    }
    var convView = footer.closest('[data-testid="conversation-view"], [data-testid="subagent-tab-conversation"], [data-testid="side-question-tab-conversation"]');
    if (!convView) {
      var dropScope = footer.closest("[data-media-drop-scope]");
      if (dropScope && typeof dropScope.querySelector === "function" && dropScope.querySelector('[data-testid="home-greeting"]')) {
        return true;
      }
    }
    return false;
  }

  function inspectReactFiberConversation(footer) {
    try {
      var card = findComposerCard(footer);
      var input = findComposerInput(footer);
      var anchors = [];
      if (input) anchors.push(input);
      if (card && card !== input) anchors.push(card);
      if (footer && footer !== card) anchors.push(footer);

      for (var a = 0; a < anchors.length; a++) {
        var elNode = anchors[a];
        for (var depth = 0; elNode && depth < 12; depth++) {
          var keys = Object.keys(elNode);
          for (var k = 0; k < keys.length; k++) {
            var key = keys[k];
            if (key.indexOf("__reactProps$") === 0) {
              var rp = elNode[key];
              if (isExplicitBlankFiberProps(rp)) {
                return { id: "", explicitBlank: true };
              }
              var foundProps = extractIdFromPropsObj(rp);
              if (foundProps) {
                return { id: foundProps, explicitBlank: false };
              }
            } else if (key.indexOf("__reactFiber$") === 0 || key.indexOf("__reactInternalInstance$") === 0) {
              var fiber = elNode[key];
              for (var hops = 0; fiber && hops < 24; hops++) {
                if (isExplicitBlankFiberProps(fiber.memoizedProps) || isExplicitBlankFiberProps(fiber.pendingProps)) {
                  return { id: "", explicitBlank: true };
                }
                var fromMemo = extractIdFromPropsObj(fiber.memoizedProps);
                if (fromMemo) {
                  return { id: fromMemo, explicitBlank: false };
                }
                var fromPend = extractIdFromPropsObj(fiber.pendingProps);
                if (fromPend) {
                  return { id: fromPend, explicitBlank: false };
                }
                fiber = fiber.return;
              }
            }
          }
          elNode = elNode.parentElement;
        }
      }
    } catch (_) {
      // 忽略 React 内部属性访问异常
    }
    return { id: "", explicitBlank: false };
  }

  function detectDOMContextWindow(footer) {
    try {
      var scope = footer || findComposerFooter() || document;
      var btn = scope.querySelector('button[data-testid="model-selector-trigger"]');
      if (!btn && scope !== document) {
        var card = findComposerCard(scope);
        if (card) {
          btn = card.querySelector('button[data-testid="model-selector-trigger"]');
        }
      }
      if (!btn) {
        return "";
      }
      var raw = (btn.getAttribute("data-context-window") || "").trim();
      if (/^\d+(?:\.\d+)?\s*[kKmM]$/.test(raw)) {
        return raw;
      }
    } catch (_) {
      // 忽略模型容量属性读取异常
    }
    return "";
  }

  function detectConversationId(footer) {
    try {
      var localFooter = footer || findComposerFooter();

      // P0: 明确的新会话主页视图（如 .agy-home / home-greeting），禁止向外层 Fiber、URL 或侧边栏借用旧会话 ID
      if (isHomeNewChatView(localFooter)) {
        return "";
      }

      // P1: 从当前 Composer 局部 DOM 节点沿 React Fiber / Props 向上提取真实的 cascadeId；
      // 若 Composer 自身已显式声明无会话（如 inExistingConversation=false 或 cascadeId=undefined），立即停止，不向外层 Layout 穿刺。
      var fiberResult = inspectReactFiberConversation(localFooter);
      if (fiberResult.id) {
        return fiberResult.id;
      }
      if (fiberResult.explicitBlank) {
        return "";
      }

      // P2: 严格以当前 Footer 的祖先视图查找会话属性，严禁全局抓取侧边栏或隐藏页签
      var explicitBlankContainer = false;
      if (localFooter && typeof localFooter.closest === "function") {
        var container = localFooter.closest('[data-testid="conversation-view"], [data-testid="subagent-tab-conversation"], [data-testid="side-question-tab-conversation"]');
        if (container) {
          var rawContainerId = container.getAttribute("data-cascade-id") || container.getAttribute("data-conversation-id") || container.getAttribute("data-session-id") || "";
          var trimmedContainerId = rawContainerId.trim();
          if (trimmedContainerId !== "" && isPlaceholderConvId(trimmedContainerId)) {
            return "";
          }
          var cleanContainerId = sanitizeConvId(rawContainerId);
          if (cleanContainerId) {
            return cleanContainerId;
          }
          // 已位于会话视图内但未绑定有效 ID，禁止回退到 P4 侧边栏的旧选中行
          explicitBlankContainer = true;
        }
        var ancestorWithId = localFooter.closest("[data-cascade-id], [data-conversation-id], [data-session-id]");
        if (ancestorWithId) {
          var rawAncestorId = ancestorWithId.getAttribute("data-cascade-id") || ancestorWithId.getAttribute("data-conversation-id") || ancestorWithId.getAttribute("data-session-id") || "";
          var cleanAncestorId = sanitizeConvId(rawAncestorId);
          if (cleanAncestorId) {
            return cleanAncestorId;
          }
        }
      }

      // P3: 当前路由 URL 参数与 UUID 路径
      var search = new URLSearchParams(window.location.search || "");
      var keys = ["conversationId", "conversation_id", "sessionId", "session_id", "cascadeId", "id"];
      for (var i = 0; i < keys.length; i++) {
        var v = sanitizeConvId(search.get(keys[i]) || "");
        if (v) {
          return v;
        }
      }
      var hash = window.location.hash || "";
      var qIdx = hash.indexOf("?");
      if (qIdx >= 0) {
        var hSearch = new URLSearchParams(hash.slice(qIdx + 1));
        for (var j = 0; j < keys.length; j++) {
          var hv = sanitizeConvId(hSearch.get(keys[j]) || "");
          if (hv) {
            return hv;
          }
        }
      }
      var full = (window.location.pathname || "") + " " + hash;
      var uuidMatch = full.match(/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i);
      if (uuidMatch) {
        var urlUuid = sanitizeConvId(uuidMatch[0]);
        if (urlUuid) {
          return urlUuid;
        }
      }

      // P4: 若当前并非明确的新建空白占位符，仅当侧边栏存在唯一选中行时再兜底匹配
      if (!explicitBlankContainer) {
        var selectedRows = document.querySelectorAll('[data-testid="conversation-row-sidebar"][data-selected="true"][data-cascade-id]');
        if (selectedRows && selectedRows.length === 1) {
          var rowId = sanitizeConvId(selectedRows[0].getAttribute("data-cascade-id") || "");
          if (rowId) {
            return rowId;
          }
        }
      }
    } catch (_) {
      // 忽略会话 ID 探测异常
    }
    return "";
  }

  var HUD_I18N = {
    "zh-CN": {
      newChat: "新会话",
      syncing: "同步中",
      idle: "空闲中",
      idleFrom: "空闲中 · 来源 {src}",
      running: "运行中",
      runningFrom: "运行中 · 来源 {src}",
      runningFallback: "当前会话正在执行步骤",
      replying: "生成回复",
      inProgressTitle: "{label}（进行中）",
      boundLabel: "已绑定",
      currentSession: "当前会话",
      contextSafeSuffix: "（上下文安全，已保留上轮有效水位）",
      alertContextOverflow: "上下文超限",
      alertQuotaExhausted: "配额耗尽",
      alertRateLimited: "限流 (429)",
      alertAuthError: "鉴权失败",
      alertServiceUnavailable: "上游繁忙",
      alertNetworkError: "网络中断",
      alertCanceled: "已取消",
      alertRetrying: "重试中",
      alertError: "最近异常",
      ctxTitle: "上下文窗口占用",
      ctxUsed: "已用上下文",
      ctxLimit: "窗口上限",
      ctxRemaining: "可用余量",
      ctxBreakdown: "构成明细",
      ctxUsageCol: "占用",
      ctxCompactTip: "压缩阈值 {val}",
      ctxAttachments: "{count} 个 ({tok})",
      ctxInputLevel: "输入水位",
      ctxCacheHit: "缓存命中",
      ctxTurnOutput: "本轮输出",
      ctxTurns: "交互轮次",
      ctxCompactLimit: "压缩阈值",
      turnShortSingle: "{count} 轮",
      turnShortPlural: "{count} 轮",
      foldExpandTitle: "展开顶部实时生成与用量信息条",
      foldCollapseTitle: "收起顶部实时生成与用量信息条",
      foldTitle: "实时生成与用量摘要",
      foldClickExpand: "点击展开",
      foldIO: "输入 / 输出",
      foldCache: "缓存命中",
      foldLatency: "首字 / 耗时 / 速率",
      foldUsageCost: "会话累计 / 费用",
      topFoldTitle: "收起顶部实时信息条",
      dispatchAndUsage: "调度与用量",
      chainReq: "请求模型",
      chainRun: "运行变体",
      chainUp: "上游实际",
      chainResp: "上游响应",
      chainReqTip: "请求 {model}",
      chainRunTip: "变体 {model}",
      chainUpTip: "上游 {model}",
      chainRespTip: "响应 {model}",
      upstreamModelTip: "上游实际模型: {model}",
      relayAccountTip: "宿主账号 {host} ⇄ 实际承接 {acc}",
      availableQuotaTip: "可用额度 {val}",
      totalUsage: "总用量",
      totalCost: "累计费用",
      turnCost: "本轮 {val}",
      turnUsage: "本轮 {val}",
      sessionCost: "会话累计 {val}",
      tokenBreakdown: "Token 明细",
      colTurn: "本轮",
      colSession: "会话累计",
      kvUsage: "用量",
      kvCost: "费用",
      kvInput: "输入",
      kvOutput: "输出",
      kvCache: "缓存",
      kvTtft: "TTFT",
      kvDur: "耗时",
      kvSpeed: "速率",
      statTtft: "首字",
      statDur: "耗时",
      statSpeed: "速率",
      statAvg: "均值",
      sessionAverages: "当前会话均值",
      subagentHead: "所属子代理",
      subagentFoot: "活跃子代理消耗",
      subagentRunning: "子代理运行中",
      subagentParallel: "{count} 代理并行",
      subagentLiveTitle: "{label}（当前主会话挂起等待协作结果）",
      subagentPillSingle: "{count} 个子代理",
      subagentPillPlural: "{count} 个子代理",
      subagentTriggerTitle: "{count} 个子代理运行中，点击查看实时详情",
      subagentActiveBadge: "{count} 运行中",
      subagentDefaultName: "子代理",
      subagentStandbyDone: "待命 / 已完成",
      subagentUsageTip: "子代理累计消耗 {val} Tokens",
      subagentCostTip: "子代理累计费用 {val}",
      liveElapsed: "已耗时 {val}",
      inTitleFmt: "未缓存 {uncached} · 缓存读取 {cr} · 缓存写入 {cw}",
      uncachedNote: "未缓存 {val}",
      outThinking: "含思考 {val}",
      thinkNote: "思考 {val}",
      cacheHitShort: "命中 {cr}",
      cacheWriteSuffix: " / 写入 {cw}",
      cacheWriteLabel: "写 {val}",
      cacheReadShort: "读 {val}",
      cacheWriteNote: "写入 {val}",
      cacheHitRateSuffix: " · 命中率 {pct}%",
      turnCacheWriteTip: "本轮写入缓存 {val}",
      sessCacheWriteTip: "累计写入缓存 {val}",
      ttftAvgTip: "当前会话平均首字延迟 {val}",
      ttftTip: "首字延迟 {val}",
      sessAvgTtftTip: "会话平均首字 {val}",
      tpsAvgTip: "当前步暂无数据，显示会话平均速率 {val} tok/s",
      tpsTip: "输出速率 {val} tok/s",
      sessAvgTpsTip: "会话平均速率 {val} tok/s",
      durAvgSuffix: " (会话均值)",
      durAvgTip: "当前会话平均耗时 {val}",
      durTip: "总耗时 {val}",
      sessAvgDurTip: "会话平均耗时 {val}",
      usageSessTip: "本会话累计消耗 {val} Tokens",
      usageTurnTip: "本轮实时 Tokens",
      stepsBoth: "{stepsText} · {reqsText}",
      stepsBothTitle: "你发起了 {steps} 轮对话，后台共调用模型 {reqs} 次",
      stepsSingle: "{count} 轮对话",
      stepsPlural: "{count} 轮对话",
      reqsSingle: "{count} 次模型调用",
      reqsPlural: "{count} 次模型调用",
      reqsShortSingle: "{count} 次调用",
      reqsShortPlural: "{count} 次调用",
      stepsOnlyTitle: "当前会话共发起 {count} 轮对话",
      reqsOnlyTitle: "当前会话共调用模型 {count} 次",
      optDefaultMode: "跟随默认轻量模型",
      optLoading: "正在优化 · 点击停止",
      optSuccess: "提示词已优化",
      optError: "优化失败，点击重试",
      optIdle: "优化提示词",
      optAriaWithModel: "{title}（{model}）",
      optStopped: "已停止提示词增强",
      optEmptyInput: "请先输入需要增强的提示词",
      optEmptyResult: "未返回有效的优化结果",
      optInputCleared: "输入框已清空，已跳过回填",
      optInputChanged: "输入内容已变更，已保留当前输入",
      optCopiedFallback: "未能自动写入输入框，已复制优化结果",
      optWriteFailed: "未能自动写入输入框，请重试",
      optAlreadyClear: "提示词已足够清晰",
      optDone: "提示词已增强",
      optFailed: "提示词增强失败",
      optTimeout: "提示词优化超时（60 秒），请检查 Studio 连接或稍后重试",
      errHudUnmounted: "HUD 已卸载",
      errBridgeNotReady: "Studio Bridge 未就绪",
      errBridgeTimeout: "请求 Studio 后端超时",
      errParseReply: "解析后端响应失败: {err}",
      errRequestFailed: "Studio 请求处理失败"
    },
    "en-US": {
      newChat: "New Chat",
      syncing: "Syncing",
      idle: "Idle",
      idleFrom: "Idle · {src}",
      running: "Running",
      runningFrom: "Running · {src}",
      runningFallback: "Session is executing a step",
      replying: "Replying",
      inProgressTitle: "{label} (in progress)",
      boundLabel: "Bound",
      currentSession: "Current Chat",
      contextSafeSuffix: " (context preserved from last valid turn)",
      alertContextOverflow: "Context Limit",
      alertQuotaExhausted: "Quota Exhausted",
      alertRateLimited: "Rate Limited (429)",
      alertAuthError: "Auth Failed",
      alertServiceUnavailable: "Upstream Busy",
      alertNetworkError: "Network Error",
      alertCanceled: "Canceled",
      alertRetrying: "Retrying",
      alertError: "Recent Error",
      ctxTitle: "Context Window",
      ctxUsed: "Used",
      ctxLimit: "Limit",
      ctxRemaining: "Remaining",
      ctxBreakdown: "Breakdown",
      ctxUsageCol: "Tokens",
      ctxCompactTip: "Compact threshold {val}",
      ctxAttachments: "{count} ({tok})",
      ctxInputLevel: "Input Level",
      ctxCacheHit: "Cache Hit",
      ctxTurnOutput: "Turn Output",
      ctxTurns: "Turns",
      ctxCompactLimit: "Compact Limit",
      turnShortSingle: "{count} turn",
      turnShortPlural: "{count} turns",
      foldExpandTitle: "Expand top live telemetry bar",
      foldCollapseTitle: "Collapse top live telemetry bar",
      foldTitle: "Live Generation & Usage",
      foldClickExpand: "Click to expand",
      foldIO: "In / Out",
      foldCache: "Cache Hit",
      foldLatency: "TTFT / Dur / Speed",
      foldUsageCost: "Total / Cost",
      topFoldTitle: "Collapse top bar",
      dispatchAndUsage: "Dispatch & Usage",
      chainReq: "Requested",
      chainRun: "Variant",
      chainUp: "Upstream",
      chainResp: "Response",
      chainReqTip: "Req {model}",
      chainRunTip: "Var {model}",
      chainUpTip: "Up {model}",
      chainRespTip: "Resp {model}",
      upstreamModelTip: "Upstream model: {model}",
      relayAccountTip: "Host {host} ⇄ Served by {acc}",
      availableQuotaTip: "Quota {val}",
      totalUsage: "Total Usage",
      totalCost: "Total Cost",
      turnCost: "Turn {val}",
      turnUsage: "Turn {val}",
      sessionCost: "Session {val}",
      tokenBreakdown: "Token Breakdown",
      colTurn: "Turn",
      colSession: "Session",
      kvUsage: "Usage",
      kvCost: "Cost",
      kvInput: "Input",
      kvOutput: "Output",
      kvCache: "Cache",
      kvTtft: "TTFT",
      kvDur: "Duration",
      kvSpeed: "Speed",
      statTtft: "TTFT",
      statDur: "Duration",
      statSpeed: "Speed",
      statAvg: "Avg",
      sessionAverages: "Current session averages",
      subagentHead: "Subagents",
      subagentFoot: "Active Subagents",
      subagentRunning: "Subagent Running",
      subagentParallel: "{count} Agents",
      subagentLiveTitle: "{label} (waiting for subagent result)",
      subagentPillSingle: "{count} Subagent",
      subagentPillPlural: "{count} Subagents",
      subagentTriggerTitle: "{count} subagent(s) running, click for details",
      subagentActiveBadge: "{count} Running",
      subagentDefaultName: "Subagent",
      subagentStandbyDone: "Standby / Done",
      subagentUsageTip: "Subagents used {val} tokens",
      subagentCostTip: "Subagents cost {val}",
      liveElapsed: "Elapsed {val}",
      inTitleFmt: "Uncached {uncached} · Cache read {cr} · Cache write {cw}",
      uncachedNote: "Uncached {val}",
      outThinking: "Incl. thinking {val}",
      thinkNote: "Think {val}",
      cacheHitShort: "Hit {cr}",
      cacheWriteSuffix: " / Write {cw}",
      cacheWriteLabel: "W {val}",
      cacheReadShort: "R {val}",
      cacheWriteNote: "Write {val}",
      cacheHitRateSuffix: " · Hit rate {pct}%",
      turnCacheWriteTip: "Turn cache write {val}",
      sessCacheWriteTip: "Session cache write {val}",
      ttftAvgTip: "Session avg TTFT {val}",
      ttftTip: "TTFT {val}",
      sessAvgTtftTip: "Session avg TTFT {val}",
      tpsAvgTip: "No turn data, session avg speed {val} tok/s",
      tpsTip: "Output speed {val} tok/s",
      sessAvgTpsTip: "Session avg speed {val} tok/s",
      durAvgSuffix: " (session avg)",
      durAvgTip: "Session avg duration {val}",
      durTip: "Duration {val}",
      sessAvgDurTip: "Session avg duration {val}",
      usageSessTip: "Session total {val} tokens",
      usageTurnTip: "Turn live tokens",
      stepsBoth: "{stepsText} · {reqsText}",
      stepsBothTitle: "{stepsText}, {reqsText}",
      stepsSingle: "{count} turn",
      stepsPlural: "{count} turns",
      reqsSingle: "{count} model call",
      reqsPlural: "{count} model calls",
      reqsShortSingle: "{count} call",
      reqsShortPlural: "{count} calls",
      stepsOnlyTitle: "{count} user turn(s) in this conversation",
      reqsOnlyTitle: "{count} model call(s) in this conversation",
      optDefaultMode: "Use the default lightweight model",
      optLoading: "Polishing · Click to stop",
      optSuccess: "Prompt polished",
      optError: "Polish failed, click to retry",
      optIdle: "Polish Prompt",
      optAriaWithModel: "{title} ({model})",
      optStopped: "Stopped prompt polish",
      optEmptyInput: "Enter a prompt to polish first",
      optEmptyResult: "No valid polished prompt returned",
      optInputCleared: "Input cleared, skipped write-back",
      optInputChanged: "Input changed, kept current text",
      optCopiedFallback: "Could not auto-fill input; polished prompt copied",
      optWriteFailed: "Could not auto-fill input, please retry",
      optAlreadyClear: "Prompt is already clear",
      optDone: "Prompt polished",
      optFailed: "Prompt polish failed",
      optTimeout: "Prompt polish timed out (60s); check Studio connection and retry",
      errHudUnmounted: "HUD unmounted",
      errBridgeNotReady: "Studio Bridge not ready",
      errBridgeTimeout: "Studio backend request timed out",
      errParseReply: "Failed to parse backend response: {err}",
      errRequestFailed: "Studio request failed"
    }
  };

  function tHud(key, vars) {
    var dict = HUD_I18N[state.language] || HUD_I18N["zh-CN"];
    var tpl = Object.prototype.hasOwnProperty.call(dict, key) ? dict[key] : HUD_I18N["zh-CN"][key];
    if (tpl === undefined) {
      return String(key || "");
    }
    var out = String(tpl);
    if (vars && typeof vars === "object") {
      Object.keys(vars).forEach(function (k) {
        out = out.split("{" + k + "}").join(vars[k] === undefined || vars[k] === null ? "" : String(vars[k]));
      });
    }
    return out;
  }

  function applySingleI18nBinding(binding) {
    if (!binding || !binding.node) {
      return;
    }
    var val = tHud(binding.key);
    if (binding.attr) {
      if (binding.attr === "title") {
        if (binding.node.title !== val) {
          binding.node.title = val;
        }
      } else {
        binding.node.setAttribute(binding.attr, val);
      }
      return;
    }
    setTextIfChanged(binding.node, val);
  }

  function bindI18n(node, key, attr) {
    if (!node) {
      return node;
    }
    var binding = { node: node, key: key, attr: attr || "" };
    state.i18nBindings.push(binding);
    applySingleI18nBinding(binding);
    return node;
  }

  function applyLanguageBindings() {
    for (var i = 0; i < state.i18nBindings.length; i += 1) {
      applySingleI18nBinding(state.i18nBindings[i]);
    }
    if (typeof applyCollapseState === "function") {
      applyCollapseState(state.topCollapsed);
    }
    if (typeof syncOptimizeBtnForCurrentConv === "function") {
      syncOptimizeBtnForCurrentConv(state.observedFooter);
    }
  }

  function setHudLanguage(rawLang, shouldRerender) {
    if (!rawLang) {
      return false;
    }
    var next = normalizeHudLang(rawLang);
    try {
      if (typeof window !== "undefined") {
        window.__studioHudLang = next;
      }
    } catch (_) {
      // 忽略全局属性写入异常
    }
    if (next === state.language) {
      return false;
    }
    state.language = next;
    if (state.metrics && typeof state.metrics === "object") {
      state.metrics.language = next;
    }
    applyLanguageBindings();
    if (shouldRerender !== false && state.els) {
      if (state.metrics) {
        scheduleRenderMetrics(state.metrics);
      } else if (typeof resetHUDToEmpty === "function") {
        resetHUDToEmpty(detectConversationId(state.observedFooter));
      }
    }
    return true;
  }

  function nextBridgeReqId() {
    return "hud-" + (++state.reqSeq) + "-" + Date.now();
  }

  function callBridge(action, extraPayload, timeoutMs, customReqId) {
    return new Promise(function (resolve, reject) {
      if (state.unmounted) {
        reject(new Error(tHud("errHudUnmounted")));
        return;
      }
      if (typeof window.__studioBridge !== "function") {
        reject(new Error(tHud("errBridgeNotReady")));
        return;
      }
      var reqId = customReqId || nextBridgeReqId();
      var timer = setTimeout(function () {
        if (state.pending.has(reqId)) {
          state.pending.delete(reqId);
          reject(new Error(tHud("errBridgeTimeout")));
        }
      }, timeoutMs || 15000);

      state.pending.set(reqId, {
        resolve: resolve,
        reject: reject,
        timer: timer
      });

      var body = Object.assign(
        {
          reqId: reqId,
          action: action,
          conversationId: detectConversationId()
        },
        extraPayload || {}
      );
      try {
        window.__studioBridge(JSON.stringify(body));
      } catch (err) {
        clearTimeout(timer);
        state.pending.delete(reqId);
        reject(err);
      }
    });
  }

  window.__studioOnBridgeReply = function (reqId, resultJson) {
    var entry = state.pending.get(reqId);
    if (!entry) {
      return;
    }
    clearTimeout(entry.timer);
    state.pending.delete(reqId);

    var parsed = resultJson;
    if (typeof resultJson === "string") {
      try {
        parsed = resultJson ? JSON.parse(resultJson) : {};
      } catch (err) {
        entry.reject(new Error(tHud("errParseReply", { err: err.message })));
        return;
      }
    }
    if (parsed && (parsed.ok === false || (typeof parsed.error === "string" && parsed.error !== ""))) {
      entry.reject(new Error(parsed.error || tHud("errRequestFailed")));
      return;
    }
    entry.resolve(parsed || {});
  };

  window.__studioOnMetricsUpdate = function (payloadJson) {
    if (state.unmounted) {
      return;
    }
    var parsed = payloadJson;
    if (typeof payloadJson === "string") {
      try {
        parsed = payloadJson ? JSON.parse(payloadJson) : null;
      } catch (_) {
        return;
      }
    }
    // 带 kind 的通知不是指标快照，不能覆盖当前会话的遥测数据。
    if (!parsed || typeof parsed !== "object" || parsed.kind) {
      return;
    }
    var incomingLang = pick(parsed, "language");
    if (parsed.request_refresh === true || parsed.requestRefresh === true) {
      if (incomingLang) {
        setHudLanguage(incomingLang, true);
      }
      requestMetrics(true);
      return;
    }
    if (incomingLang) {
      setHudLanguage(incomingLang, false);
    }
    var targetConv = sanitizeConvId(pick(parsed, "conversation_id", "conversationId") || "");
    var currentConv = detectConversationId();
    if (!targetConv || !currentConv || targetConv !== currentConv) {
      return;
    }
    var incomingTs = numVal(pick(parsed, "updated_at", "updatedAt"), 0);
    if (incomingTs > 0 && state.lastAppliedAt > incomingTs) {
      return;
    }
    state.metricsGen += 1;
    if (incomingTs > 0) {
      state.lastAppliedAt = incomingTs;
    }
    state.metrics = parsed;
    scheduleRenderMetrics(parsed);
  };

