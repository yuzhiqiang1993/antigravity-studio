  function closeOptimizeLogs() {
    var logs = state.optimizeLogs;
    logs.gen += 1;
    var pending = state.pending.get(logs.reqId);
    if (pending) {
      clearTimeout(pending.timer);
      state.pending.delete(logs.reqId);
      pending.reject(new Error("closed"));
    }
    logs.reqId = "";
    logs.convId = "";
    logs.items = [];
    logs.messageKey = "";
    logs.persistenceEnabled = true;
    if (state.els && state.els.optHistoryWrap) {
      state.els.optHistoryWrap.classList.remove("is-open");
      state.els.optHistoryBtn.setAttribute("aria-expanded", "false");
      renderOptimizeLogs();
    }
  }

  function optimizeLogStatus(item) {
    var code = Number(item.status_code);
    var source = String(item.error_source || "").toUpperCase();
    if (code === 499 || /(?:CANCELED|CANCELLED)$/.test(source)) return "optCallCanceled";
    if (code === 408 || code === 504 || /(?:TIMEOUT|DEADLINE_EXCEEDED)$/.test(source)) return "optCallTimeout";
    if (item.error_message || item.error_source) return "optCallFailed";
    if (code >= 200 && code < 400) return "optCallSuccess";
    if (code === 0 || (code >= 100 && code < 200)) return "optCallRunning";
    return "optCallFailed";
  }

  function renderOptimizeLogs() {
    var els = state.els;
    if (!els || !els.optHistoryList) return;
    var logs = state.optimizeLogs;
    var list = els.optHistoryList;
    while (list.firstChild) list.removeChild(list.firstChild);
    setTextIfChanged(els.optHistoryNotice, logs.persistenceEnabled === false ? tHud("optHistoryDisabled") : "");
    setClassFlag(els.optHistoryNotice, "is-hidden", logs.persistenceEnabled !== false);
    list.setAttribute("aria-busy", logs.messageKey === "optHistoryLoading" ? "true" : "false");
    if (logs.messageKey) {
      list.appendChild(el("div", "agy-studio-hud-history-message", tHud(logs.messageKey)));
    }
    logs.items.forEach(function (item) {
      var row = el("div", "agy-studio-hud-history-row");
      row.setAttribute("role", "listitem");
      var statusKey = optimizeLogStatus(item);
      row.appendChild(el("div", "agy-studio-hud-history-status " + (statusKey === "optCallSuccess" ? "is-success" : ""), tHud(statusKey)));
      // Only model and numeric metrics are rendered; errors and account/payload fields may contain secrets.
      row.appendChild(el("div", "agy-studio-hud-history-model", String(item.model_id || "—")));
      var timestamp = Number(item.timestamp);
      var date = new Date(timestamp);
      var time = timestamp > 0 && Number.isFinite(date.getTime()) ? date.toLocaleString(state.language) : "—";
      var duration = typeof item.duration_ms === "number" && Number.isFinite(item.duration_ms) && item.duration_ms >= 0
        ? (item.duration_ms / 1000).toFixed(2) + " s" : "—";
      row.appendChild(el("div", "agy-studio-hud-history-meta", time + " · " + duration));
      var tokens = [];
      [["input_tokens", "optHistoryInput"], ["output_tokens", "optHistoryOutput"], ["total_tokens", "optHistoryTotal"]].forEach(function (field) {
        var value = item[field[0]];
        if (typeof value === "number" && Number.isFinite(value) && value >= 0) {
          tokens.push(tHud(field[1]) + " " + value);
        }
      });
      if (tokens.length) row.appendChild(el("div", "agy-studio-hud-history-meta", tHud("optHistoryTokens") + " · " + tokens.join(" · ")));
      list.appendChild(row);
    });
  }

  function loadOptimizeLogs() {
    var logs = state.optimizeLogs;
    var convId = logs.convId;
    // Reopening or refreshing invalidates any earlier request, even within the same conversation.
    var gen = ++logs.gen;
    var pending = state.pending.get(logs.reqId);
    if (pending) {
      clearTimeout(pending.timer);
      state.pending.delete(logs.reqId);
      pending.reject(new Error("superseded"));
    }
    logs.reqId = "";
    logs.items = [];
    logs.messageKey = convId ? "optHistoryLoading" : "optHistoryNoConversation";
    renderOptimizeLogs();
    if (!convId) return;
    var reqId = nextBridgeReqId();
    logs.reqId = reqId;
    var isCurrent = function () {
      if (state.unmounted || logs.gen !== gen) return false;
      if (detectConversationId() !== convId) {
        closeOptimizeLogs();
        return false;
      }
      return Boolean(state.els && state.els.optHistoryWrap.classList.contains("is-open"));
    };
    callBridge("get_optimize_logs", { conversationId: convId }, 15000, reqId)
      .then(function (res) {
        if (!isCurrent()) return;
        logs.reqId = "";
        logs.persistenceEnabled = res.persistence_enabled !== false;
        logs.items = Array.isArray(res.items) ? res.items.filter(function (item) { return item && typeof item === "object"; }).slice(0, 20) : [];
        logs.messageKey = logs.items.length ? "" : "optHistoryEmpty";
        renderOptimizeLogs();
      })
      .catch(function () {
        if (!isCurrent()) return;
        logs.reqId = "";
        logs.messageKey = "optHistoryError";
        renderOptimizeLogs();
      });
  }

  function toggleOptimizeLogs() {
    if (state.unmounted || !state.els) return;
    var els = state.els;
    if (els.optHistoryWrap.classList.contains("is-open")) {
      closeOptimizeLogs();
      return;
    }
    closeAllHudPopovers();
    state.optimizeLogs.convId = detectConversationId();
    els.optHistoryWrap.classList.add("is-open");
    els.optHistoryBtn.setAttribute("aria-expanded", "true");
    adjustPopoverAlign(els.optHistoryWrap, els.optHistoryPop, 340);
    loadOptimizeLogs();
  }

  function refreshOpenOptimizeLogs(convId) {
    if (!state.unmounted && convId && state.els && state.els.optHistoryWrap.classList.contains("is-open") &&
        state.optimizeLogs.convId === convId && detectConversationId() === convId) {
      loadOptimizeLogs();
    }
  }

  function currentOptimizeModelLabel() {
    var m = String(state.optimizeModelName || (state.metrics ? pick(state.metrics, "optimize_model", "optimizeModel") : "") || "").trim();
    return m || tHud("optDefaultModel");
  }

  function syncOptimizeTooltip(mode) {
    if (!state.els || !state.els.optBtn) {
      return;
    }
    var btn = state.els.optBtn;
    var labels = {
      loading: { title: tHud("optLoading"), model: "" },
      success: { title: tHud("optSuccess"), model: "" },
      error: { title: tHud("optError"), model: "" },
      idle: { title: tHud("optIdle"), model: currentOptimizeModelLabel() }
    };
    var cfg = labels[mode] || labels.idle;
    btn.setAttribute("aria-label", cfg.model ? tHud("optAriaWithModel", { title: cfg.title, model: cfg.model }) : cfg.title);
    if (state.els.optTipTitle) {
      setTextIfChanged(state.els.optTipTitle, cfg.title);
    }
    var hasModel = Boolean(cfg.model);
    if (state.els.optTipSep) {
      setClassFlag(state.els.optTipSep, "is-hidden", !hasModel);
    }
    if (state.els.optTipModel) {
      setTextIfChanged(state.els.optTipModel, cfg.model);
      setClassFlag(state.els.optTipModel, "is-hidden", !hasModel);
    }
  }

  function getOptimizeScopeKey(convIdOrFooter) {
    var rawConv = typeof convIdOrFooter === "string"
      ? convIdOrFooter
      : detectConversationId(convIdOrFooter);
    var clean = sanitizeConvId(rawConv || "");
    if (clean) {
      return "conv:" + clean;
    }
    var href = (typeof window !== "undefined" && window.location && window.location.href) ? window.location.href : "";
    return "draft:" + String(href);
  }

  function getOptimizeSession(scopeKey, createIfMissing) {
    if (!scopeKey) {
      return null;
    }
    var entry = state.optimizeByConv.get(scopeKey) || null;
    if (!entry && createIfMissing) {
      entry = {
        key: scopeKey,
        optimizing: false,
        gen: 0,
        activeReqId: "",
        mode: "idle",
        resetTimer: null
      };
      state.optimizeByConv.set(scopeKey, entry);
    }
    return entry;
  }

  function isOptimizeSessionActive(scopeKey) {
    var entry = scopeKey ? state.optimizeByConv.get(scopeKey) : null;
    return Boolean(entry && entry.optimizing);
  }

  function syncOptimizeButtonVisibility(footer) {
    if (state.unmounted || !state.els || !state.els.optBtn) {
      return;
    }
    var targetFooter = footer || state.observedFooter;
    var inputEl = findComposerInput(targetFooter);
    var isCurrentOptimizing = state.optimizeByConv.size > 0
      ? isOptimizeSessionActive(getOptimizeScopeKey(targetFooter))
      : false;
    var hasValue = Boolean(isCurrentOptimizing || hasComposerInputText(inputEl));
    setClassFlag(state.els.optBtn, "is-hidden", !hasValue);
  }

  function onComposerInputEvent(ev) {
    if (state.unmounted) {
      return;
    }
    state.lastUserActiveAt = Date.now();
    if (ev && (ev.type === "paste" || ev.type === "cut")) {
      setTimeout(function () {
        syncOptimizeButtonVisibility(state.observedFooter);
      }, 0);
      return;
    }
    syncOptimizeButtonVisibility(state.observedFooter);
  }

  function applyOptimizeBtnDOMState(mode, footer) {
    if (!state.els || !state.els.optBtn) {
      return;
    }
    var btn = state.els.optBtn;
    btn.classList.remove("is-loading", "is-success", "is-error");
    btn.removeAttribute("aria-disabled");
    if (mode === "loading") {
      btn.setAttribute("aria-busy", "true");
      btn.classList.add("is-loading");
      setOptimizeIconMode(state.els.sparkSvg, "loading");
      syncOptimizeTooltip("loading");
    } else if (mode === "success") {
      btn.removeAttribute("aria-busy");
      btn.classList.add("is-success");
      setOptimizeIconMode(state.els.sparkSvg, "success");
      syncOptimizeTooltip("success");
    } else if (mode === "error") {
      btn.removeAttribute("aria-busy");
      btn.classList.add("is-error");
      setOptimizeIconMode(state.els.sparkSvg, "idle");
      syncOptimizeTooltip("error");
    } else {
      btn.removeAttribute("aria-busy");
      setOptimizeIconMode(state.els.sparkSvg, "idle");
      syncOptimizeTooltip("idle");
    }
    syncOptimizeButtonVisibility(footer || state.observedFooter);
  }

  function syncOptimizeBtnForCurrentConv(footer) {
    if (state.unmounted || !state.els || !state.els.optBtn) {
      return;
    }
    var targetFooter = footer || state.observedFooter;
    var entry = state.optimizeByConv.size > 0
      ? state.optimizeByConv.get(getOptimizeScopeKey(targetFooter))
      : null;
    var mode = entry ? (entry.optimizing ? "loading" : (entry.mode || "idle")) : "idle";
    applyOptimizeBtnDOMState(mode, targetFooter);
  }

  function setOptimizeSessionState(scopeKey, mode) {
    var entry = getOptimizeSession(scopeKey, mode !== "idle");
    if (entry) {
      if (entry.resetTimer) {
        clearTimeout(entry.resetTimer);
        entry.resetTimer = null;
      }
      entry.mode = mode;
    }
    if (getOptimizeScopeKey(state.observedFooter) === scopeKey) {
      applyOptimizeBtnDOMState(mode, state.observedFooter);
    }
  }

  function scheduleOptimizeBtnReset(scopeKey, expectedGen, delayMs) {
    var entry = getOptimizeSession(scopeKey, false);
    if (!entry) {
      return;
    }
    if (entry.resetTimer) {
      clearTimeout(entry.resetTimer);
    }
    entry.resetTimer = setTimeout(function () {
      entry.resetTimer = null;
      if (!state.unmounted && !entry.optimizing && entry.gen === expectedGen) {
        setOptimizeSessionState(scopeKey, "idle");
      }
    }, delayMs);
  }

  function formatChipsForClipboard(text, chips) {
    var out = String(text || "");
    if (!chips || chips.length === 0) {
      return out;
    }
    for (var i = 0; i < chips.length; i++) {
      var re = new RegExp("\\[\\[CHIP_" + i + "(?::[^\\]\\r\\n]*)?\\]\\]", "g");
      out = out.replace(re, chips[i].label || "");
    }
    return out;
  }

  function cancelOptimizeRequest(scopeKey, convId) {
    var entry = getOptimizeSession(scopeKey, false);
    if (!entry || !entry.optimizing) {
      return;
    }
    entry.gen += 1;
    var reqId = entry.activeReqId;
    entry.activeReqId = "";
    entry.optimizing = false;

    if (reqId && state.pending.has(reqId)) {
      var pendingEntry = state.pending.get(reqId);
      state.pending.delete(reqId);
      if (pendingEntry && pendingEntry.timer) {
        clearTimeout(pendingEntry.timer);
      }
    }
    if (reqId && typeof window.__studioBridge === "function") {
      try {
        window.__studioBridge(JSON.stringify({
          reqId: nextBridgeReqId(),
          action: "cancel_optimize",
          conversationId: convId || detectConversationId(),
          targetReqId: reqId
        }));
      } catch (_) {
        // 忽略停止信号发送异常
      }
    }
    setOptimizeSessionState(scopeKey, "idle");
    refreshOpenOptimizeLogs(convId);
    if (getOptimizeScopeKey(state.observedFooter) === scopeKey) {
      showToast(tHud("optStopped"), 1800);
    }
  }

  function handleOptimizeClick() {
    if (state.unmounted) {
      return;
    }
    var originConvId = detectConversationId();
    var originKey = getOptimizeScopeKey(originConvId);
    var currentEntry = getOptimizeSession(originKey, false);
    if (currentEntry && currentEntry.optimizing) {
      cancelOptimizeRequest(originKey, originConvId);
      return;
    }
    var inputEl = findComposerInput();
    var serialized = serializeInputWithChips(inputEl);
    var rawText = serialized.text;
    var originChips = serialized.chips;
    if (!rawText) {
      syncOptimizeButtonVisibility(state.observedFooter);
      showToast(tHud("optEmptyInput"), 2200);
      return;
    }

    var originNormalized = normalizeComparableInput(rawText);
    var entry = getOptimizeSession(originKey, true);
    if (entry.resetTimer) {
      clearTimeout(entry.resetTimer);
      entry.resetTimer = null;
    }
    var myGen = ++entry.gen;
    var reqId = nextBridgeReqId();
    entry.activeReqId = reqId;
    entry.optimizing = true;
    setOptimizeSessionState(originKey, "loading");

    // The backend has 60 s including retries. Allow the final CDP reply time to arrive.
    callBridge("optimize_prompt", { text: rawText, conversationId: originConvId }, 70000, reqId)
      .then(function (res) {
        if (state.unmounted || myGen !== entry.gen) {
          return;
        }
        var optimized = pick(res, "optimized_text", "optimizedText", "optimized_prompt", "optimizedPrompt", "text", "result");
        if (typeof optimized !== "string" || !optimized.trim()) {
          throw new Error(tHud("optEmptyResult"));
        }
        var optimizedText = optimized.trim();

        if (getOptimizeScopeKey(state.observedFooter) !== originKey) {
          entry.optimizing = false;
          entry.activeReqId = "";
          entry.mode = "idle";
          return;
        }

        var targetInput = (inputEl && inputEl.isConnected ? inputEl : null) || findComposerInput();
        var liveSerialized = serializeInputWithChips(targetInput);
        var liveText = liveSerialized.text;
        if (!liveText) {
          setOptimizeSessionState(originKey, "idle");
          showToast(tHud("optInputCleared"), 2000);
          return;
        }
        if (normalizeComparableInput(liveText) !== originNormalized) {
          setOptimizeSessionState(originKey, "idle");
          showToast(tHud("optInputChanged"), 2200);
          return;
        }

        var finishSuccess = function (written) {
          if (state.unmounted || myGen !== entry.gen) {
            return;
          }
          if (getOptimizeScopeKey(state.observedFooter) !== originKey) {
            entry.optimizing = false;
            entry.activeReqId = "";
            entry.mode = "idle";
            return;
          }
          if (!written) {
            return copyTextToClipboard(formatChipsForClipboard(optimizedText, originChips)).then(function (copied) {
              if (state.unmounted || myGen !== entry.gen) {
                return;
              }
              if (getOptimizeScopeKey(state.observedFooter) !== originKey) {
                entry.optimizing = false;
                entry.activeReqId = "";
                entry.mode = "idle";
                return;
              }
              setOptimizeSessionState(originKey, "error");
              showToast(copied ? tHud("optCopiedFallback") : tHud("optWriteFailed"), 3200);
              scheduleOptimizeBtnReset(originKey, myGen, 2000);
            });
          }
          syncOptimizeButtonVisibility(state.observedFooter);
          setOptimizeSessionState(originKey, "success");
          var usedModel = pick(res, "model_id", "modelId", "model") || "";
          var durMs = pick(res, "duration_ms", "durationMs");
          var msg = normalizeComparableInput(optimizedText) === originNormalized ? tHud("optAlreadyClear") : tHud("optDone");
          if (usedModel) {
            msg += " · " + usedModel;
          }
          if (durMs) {
            msg += " (" + formatDurationMs(durMs) + ")";
          }
          showToast(msg, 2400);
          scheduleOptimizeBtnReset(originKey, myGen, 1600);
        };

        if (normalizeComparableInput(optimizedText) === originNormalized) {
          placeCaretAtEnd(targetInput);
          return finishSuccess(true);
        }

        var writeResult = writeBackInputText(targetInput, optimizedText, originChips, liveSerialized.lexicalSnapshot);
        if (writeResult && typeof writeResult.then === "function") {
          return writeResult.then(finishSuccess);
        }
        return finishSuccess(Boolean(writeResult));
      })
      .catch(function (err) {
        if (state.unmounted || myGen !== entry.gen) {
          return;
        }
        if (getOptimizeScopeKey(state.observedFooter) !== originKey) {
          entry.optimizing = false;
          entry.activeReqId = "";
          entry.mode = "idle";
          return;
        }
        setOptimizeSessionState(originKey, "error");
        var errMsg = (err && err.message) || tHud("optFailed");
        if (errMsg === "请求 Studio 后端超时" || errMsg === HUD_I18N["zh-CN"].errBridgeTimeout || errMsg === HUD_I18N["en-US"].errBridgeTimeout) {
          errMsg = tHud("optTimeout");
        }
        showToast(errMsg, 3200);
        scheduleOptimizeBtnReset(originKey, myGen, 2000);
      })
      .finally(function () {
        if (myGen === entry.gen) {
          entry.optimizing = false;
          entry.activeReqId = "";
          if (entry.mode === "loading") {
            entry.mode = "idle";
          }
          refreshOpenOptimizeLogs(originConvId);
        }
        syncOptimizeButtonVisibility(state.observedFooter);
      });
  }

