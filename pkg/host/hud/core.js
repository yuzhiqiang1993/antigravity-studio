  var HUD_ATTR = "data-studio-hud";
  var HUD_TOP_ATTR = "data-studio-hud-top";
  var STYLE_ID = "agy-studio-hud-style";
  var COLLAPSE_STORAGE_KEY = "agy_studio_hud_top_collapsed";
  var COMPACT_BREAKPOINT = 380;
  var NARROW_BREAKPOINT = 520;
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

  var state = {
    unmounted: false,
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
      if (/vscode-light|theme-light|\blight\b/i.test(cls) && !/dark/i.test(cls)) {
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

  function syncTheme() {
    var theme = detectTheme();
    if (state.hudEl && state.hudEl.getAttribute("data-theme") !== theme) {
      state.hudEl.setAttribute("data-theme", theme);
    }
    if (state.topEl && state.topEl.getAttribute("data-theme") !== theme) {
      state.topEl.setAttribute("data-theme", theme);
    }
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
      var mins = Math.floor(v / 60000);
      var secs = Math.round((v % 60000) / 1000);
      return mins + "m " + secs + "s";
    }
    if (v >= 1000) {
      return (v / 1000).toFixed(2) + " s";
    }
    return Math.round(v) + " ms";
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

  function extractReactFiberConversationId(footer) {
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
              var foundProps = extractIdFromPropsObj(elNode[key]);
              if (foundProps) {
                return foundProps;
              }
            } else if (key.indexOf("__reactFiber$") === 0 || key.indexOf("__reactInternalInstance$") === 0) {
              var fiber = elNode[key];
              for (var hops = 0; fiber && hops < 24; hops++) {
                var fromMemo = extractIdFromPropsObj(fiber.memoizedProps);
                if (fromMemo) {
                  return fromMemo;
                }
                var fromPend = extractIdFromPropsObj(fiber.pendingProps);
                if (fromPend) {
                  return fromPend;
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
    return "";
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

      // P1: 从当前 Composer 局部 DOM 节点沿 React Fiber / Props 向上提取真实的 cascadeId
      var fiberConv = extractReactFiberConversationId(localFooter);
      if (fiberConv) {
        return fiberConv;
      }

      // P2: 严格以当前 Footer 的祖先视图查找会话属性，严禁全局抓取侧边栏或隐藏页签
      var explicitBlankContainer = false;
      if (localFooter && typeof localFooter.closest === "function") {
        var container = localFooter.closest('[data-testid="conversation-view"], [data-testid="subagent-tab-conversation"], [data-testid="side-question-tab-conversation"]');
        if (container) {
          var rawContainerId = container.getAttribute("data-cascade-id") || container.getAttribute("data-conversation-id") || container.getAttribute("data-session-id") || "";
          if (isPlaceholderConvId(rawContainerId)) {
            explicitBlankContainer = rawContainerId.trim() !== "";
          } else {
            var cleanContainerId = sanitizeConvId(rawContainerId);
            if (cleanContainerId) {
              return cleanContainerId;
            }
          }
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

  function nextBridgeReqId() {
    return "hud-" + (++state.reqSeq) + "-" + Date.now();
  }

  function callBridge(action, extraPayload, timeoutMs, customReqId) {
    return new Promise(function (resolve, reject) {
      if (state.unmounted) {
        reject(new Error("HUD 已卸载"));
        return;
      }
      if (typeof window.__studioBridge !== "function") {
        reject(new Error("Studio Bridge 未就绪"));
        return;
      }
      var reqId = customReqId || nextBridgeReqId();
      var timer = setTimeout(function () {
        if (state.pending.has(reqId)) {
          state.pending.delete(reqId);
          reject(new Error("请求 Studio 后端超时"));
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
        entry.reject(new Error("解析后端响应失败: " + err.message));
        return;
      }
    }
    if (parsed && (parsed.ok === false || (typeof parsed.error === "string" && parsed.error !== ""))) {
      entry.reject(new Error(parsed.error || "Studio 请求处理失败"));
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
    if (!parsed || typeof parsed !== "object") {
      return;
    }
    if (parsed.request_refresh === true || parsed.requestRefresh === true) {
      requestMetrics(true);
      return;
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

