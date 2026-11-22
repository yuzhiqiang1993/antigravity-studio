  function applyAlertStyle(node, status) {
    if (!node || !node.classList) {
      return;
    }
    node.classList.remove("is-live", "is-warn", "is-danger");
    if (status === "streaming") {
      node.classList.add("is-live");
    } else if (
      status === "context_overflow" ||
      status === "quota_exhausted" ||
      status === "rate_limited" ||
      status === "auth_error" ||
      status === "error"
    ) {
      node.classList.add("is-danger");
    } else if (
      status === "retrying" ||
      status === "service_unavailable" ||
      status === "network_error" ||
      status === "canceled"
    ) {
      node.classList.add("is-warn");
    }
  }

  var SOURCE_ORIGIN_LABELS = {
    "网关实时": true,
    "实时同步": true,
    "本地记录": true,
    "本地估算": true,
    "生成中": true,
    "Gateway Live": true,
    "Live Sync": true,
    "Local History": true,
    "Local Estimate": true,
    "Streaming": true
  };

  function isHiddenOriginLabel(label) {
    var s = String(label || "").trim();
    return s === "本地记录" || s === "Local History";
  }

  var TOP_ALERT_KEYS = {
    context_overflow: "alertContextOverflow",
    quota_exhausted: "alertQuotaExhausted",
    rate_limited: "alertRateLimited",
    auth_error: "alertAuthError",
    service_unavailable: "alertServiceUnavailable",
    network_error: "alertNetworkError",
    canceled: "alertCanceled",
    retrying: "alertRetrying",
    error: "alertError"
  };

  function resolveTopAlertLabel(status) {
    var key = TOP_ALERT_KEYS[status];
    return key ? tHud(key) : "";
  }

  var RECOVERABLE_ALERT_STATUSES = {
    rate_limited: true,
    service_unavailable: true,
    network_error: true,
    canceled: true,
    retrying: true
  };

  function isVisibleHostNode(node) {
    if (!node || !node.isConnected) {
      return false;
    }
    try {
      if (typeof node.getBoundingClientRect === "function") {
        var rect = node.getBoundingClientRect();
        if (!rect || rect.width <= 0 || rect.height <= 0) {
          return false;
        }
      }
      if (typeof window.getComputedStyle === "function") {
        var st = window.getComputedStyle(node);
        if (st && (st.display === "none" || st.visibility === "hidden" || (st.opacity !== "" && st.opacity !== undefined && Number(st.opacity) === 0))) {
          return false;
        }
      }
    } catch (_) {
      return false;
    }
    return true;
  }

  function isVividRedColor(cssColor) {
    if (!cssColor || typeof cssColor !== "string") {
      return false;
    }
    var m = cssColor.match(/rgba?\(\s*(\d+(?:\.\d+)?)\s*[,\s]\s*(\d+(?:\.\d+)?)\s*[,\s]\s*(\d+(?:\.\d+)?)/i);
    if (m) {
      var r = Number(m[1]);
      var g = Number(m[2]);
      var b = Number(m[3]);
      return r >= 170 && g <= 105 && b <= 105 && (r - g) >= 70 && (r - b) >= 70;
    }
    var srgb = cssColor.match(/color\(\s*srgb\s+([0-9.]+)\s+([0-9.]+)\s+([0-9.]+)/i);
    if (srgb) {
      var sr = Number(srgb[1]);
      var sg = Number(srgb[2]);
      var sb = Number(srgb[3]);
      return sr >= 0.65 && sg <= 0.42 && sb <= 0.42 && (sr - sg) >= 0.25 && (sr - sb) >= 0.25;
    }
    var oklch = cssColor.match(/oklch\(\s*([0-9.]+%?)\s+([0-9.]+)\s+([0-9.]+)/i);
    if (oklch) {
      var chroma = Number(oklch[2]);
      var hue = Number(oklch[3]);
      return chroma >= 0.14 && ((hue >= 10 && hue <= 42) || hue >= 345);
    }
    return false;
  }

  var NON_STOP_HOST_BTN_RE = /(?:^|[\s_-])(?:selector|model|permission|permissions|context|attach|attachment|upload|record|voice|mic|microphone|send|submit|quota|plan|credit|credits|menu|dropdown|copy|delete|remove|trash|close|dismiss|clear|warning|error|alert)(?:$|[\s_-])/i;

  function isRedStopFallbackCandidate(btn, testId, tooltipId, aria, title) {
    if (!btn) {
      return false;
    }
    var hasPopup = (btn.getAttribute("aria-haspopup") || "").trim().toLowerCase();
    if (hasPopup && hasPopup !== "false") {
      return false;
    }
    if (btn.getAttribute("aria-expanded") !== null) {
      return false;
    }
    if (
      NON_STOP_HOST_BTN_RE.test(testId) ||
      NON_STOP_HOST_BTN_RE.test(tooltipId) ||
      NON_STOP_HOST_BTN_RE.test(aria) ||
      NON_STOP_HOST_BTN_RE.test(title)
    ) {
      return false;
    }
    if (String(btn.textContent || "").trim() !== "") {
      return false;
    }
    if (typeof btn.getBoundingClientRect === "function") {
      var br = btn.getBoundingClientRect();
      if (br && (br.width > 48 || br.height > 48)) {
        return false;
      }
    }
    return true;
  }

  function detectHostComposerRunning(footer) {
    try {
      var scope = footer || findComposerFooter();
      if (!scope) {
        return false;
      }
      var card = findComposerCard(scope) || scope;
      if (!card || typeof card.querySelectorAll !== "function") {
        return false;
      }
      var buttons = card.querySelectorAll('button, [role="button"]');
      for (var i = 0; i < buttons.length; i++) {
        var btn = buttons[i];
        if (!btn || (state.hudEl && state.hudEl.contains(btn)) || (state.topEl && state.topEl.contains(btn))) {
          continue;
        }
        if (btn.disabled) {
          continue;
        }
        var testId = (btn.getAttribute("data-testid") || "").toLowerCase();
        var tooltipId = (btn.getAttribute("data-tooltip-id") || "").toLowerCase();
        var aria = (btn.getAttribute("aria-label") || "").trim();
        var title = (btn.getAttribute("title") || "").trim();
        if (
          testId.indexOf("cancel") >= 0 ||
          testId.indexOf("stop") >= 0 ||
          testId.indexOf("terminate") >= 0 ||
          tooltipId.indexOf("cancel") >= 0 ||
          tooltipId.indexOf("stop") >= 0 ||
          /(?:^|\b)(?:stop|cancel|abort|terminate|interrupt)(?:\b|$)|停止|取消|终止/i.test(aria) ||
          /(?:^|\b)(?:stop|cancel|abort|terminate|interrupt)(?:\b|$)|停止|取消|终止/i.test(title)
        ) {
          if (isVisibleHostNode(btn)) {
            return true;
          }
        }
        if (
          typeof window.getComputedStyle === "function" &&
          isRedStopFallbackCandidate(btn, testId, tooltipId, aria, title) &&
          isVisibleHostNode(btn)
        ) {
          var icons = btn.querySelectorAll("div, span, svg, rect, path");
          for (var j = 0; j < icons.length && j < 16; j++) {
            var ic = icons[j];
            if (!ic || typeof ic.getBoundingClientRect !== "function") {
              continue;
            }
            var r = ic.getBoundingClientRect();
            if (!r || r.width <= 0 || r.height <= 0 || r.width > 24 || r.height > 24) {
              continue;
            }
            var cs = window.getComputedStyle(ic);
            if (
              cs &&
              (isVividRedColor(cs.backgroundColor) ||
                isVividRedColor(cs.color) ||
                isVividRedColor(cs.fill) ||
                isVividRedColor(cs.stroke))
            ) {
              return true;
            }
          }
        }
      }
    } catch (_) {
      // 忽略宿主停止按钮探测异常
    }
    return false;
  }

  function resolveTopStatusDisplay(opts) {
    var status = opts.status || "";
    var srcLabel = isHiddenOriginLabel(opts.srcLabel) ? "" : (opts.srcLabel || "");
    var activeSub = Math.max(0, numVal(opts.activeSubagentCount, 0));
    var hostRunning = Boolean(opts.hostRunning);
    var subLiveText = activeSub === 1 ? tHud("subagentRunning") : tHud("subagentParallel", { count: activeSub });
    if (!opts.hasPerf) {
      if (activeSub > 0) {
        return {
          showChip: true,
          idle: false,
          isSubagentLive: true,
          isHostLive: false,
          topText: subLiveText,
          popBadge: subLiveText,
          title: tHud("subagentLiveTitle", { label: subLiveText }),
          routeFallback: srcLabel || subLiveText
        };
      }
      if (hostRunning) {
        var runText = tHud("running");
        return {
          showChip: true,
          idle: false,
          isSubagentLive: false,
          isHostLive: true,
          topText: runText,
          popBadge: runText,
          title: srcLabel ? tHud("runningFrom", { src: srcLabel }) : tHud("runningFallback"),
          routeFallback: srcLabel || runText
        };
      }
      if (!opts.hasCtx || opts.rootSrcKind === "empty") {
        var emptyLabel = srcLabel || tHud("newChat");
        return { showChip: true, idle: false, isSubagentLive: false, isHostLive: false, topText: emptyLabel, popBadge: emptyLabel, title: "", routeFallback: emptyLabel };
      }
      var idleText = tHud("idle");
      return {
        showChip: true,
        idle: true,
        isSubagentLive: false,
        isHostLive: false,
        topText: idleText,
        popBadge: srcLabel || idleText,
        title: srcLabel ? tHud("idleFrom", { src: srcLabel }) : idleText,
        routeFallback: srcLabel || idleText
      };
    }
    if (status === "streaming") {
      var liveLabel = opts.actionLabel || (srcLabel && !SOURCE_ORIGIN_LABELS[srcLabel] ? srcLabel : tHud("replying"));
      return {
        showChip: true,
        idle: false,
        isSubagentLive: false,
        isHostLive: false,
        topText: liveLabel,
        popBadge: liveLabel,
        title: opts.errHint || (opts.actionTarget ? liveLabel + " · " + opts.actionTarget : tHud("inProgressTitle", { label: liveLabel })),
        routeFallback: liveLabel
      };
    }
    var alertLabel = resolveTopAlertLabel(status);
    if (alertLabel) {
      var baseTitle = opts.errHint || alertLabel;
      if (RECOVERABLE_ALERT_STATUSES[status] && opts.hasCtx) {
        baseTitle += tHud("contextSafeSuffix");
      }
      return {
        showChip: true,
        idle: false,
        isSubagentLive: false,
        isHostLive: false,
        topText: alertLabel,
        popBadge: alertLabel,
        title: baseTitle,
        routeFallback: alertLabel
      };
    }
    if (activeSub > 0) {
      return {
        showChip: true,
        idle: false,
        isSubagentLive: true,
        isHostLive: false,
        topText: subLiveText,
        popBadge: subLiveText,
        title: tHud("subagentLiveTitle", { label: subLiveText }),
        routeFallback: srcLabel || subLiveText
      };
    }
    if (hostRunning) {
      var runLabel = tHud("running");
      return {
        showChip: true,
        idle: false,
        isSubagentLive: false,
        isHostLive: true,
        topText: runLabel,
        popBadge: runLabel,
        title: srcLabel ? tHud("runningFrom", { src: srcLabel }) : tHud("runningFallback"),
        routeFallback: srcLabel || runLabel
      };
    }
    var idleFallback = tHud("idle");
    return {
      showChip: true,
      idle: true,
      isSubagentLive: false,
      isHostLive: false,
      topText: idleFallback,
      popBadge: srcLabel || idleFallback,
      title: opts.errHint || (srcLabel ? tHud("idleFrom", { src: srcLabel }) : idleFallback),
      routeFallback: srcLabel || idleFallback
    };
  }
